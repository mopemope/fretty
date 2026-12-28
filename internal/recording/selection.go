package recording

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const selectionFile = ".selected-di.json"

var (
	DINone      = errors.New("di_not_selected")
	DIExpired   = errors.New("di_expired")
	DIChanged   = errors.New("di_changed")
	selectionID = regexp.MustCompile("^[A-Z2-7]{26,64}$")
)

func ValidSelectionID(id string) bool { return selectionID.MatchString(id) }

type selection struct {
	Name, ID string
	Until    int64
	Digest   [32]byte
}

func selectionRoot() (*os.Root, error) {
	dir, err := recordingsDir()
	if err != nil {
		return nil, DIChanged
	}
	root, err := privateDir(dir, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, DINone
	}
	if err != nil {
		return nil, DIChanged
	}
	return root, nil
}

func privateFile(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	st, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, DIChanged
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil, DIChanged
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(st, info) || owner(info) != uint32(os.Geteuid()) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		f.Close()
		return nil, nil, DIChanged
	}
	return f, info, nil
}

func sameTake(a, b os.FileInfo) bool {
	// An in-place edit can preserve the length and restore the original mtime.
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) &&
		a.Sys().(*syscall.Stat_t).Ctim == b.Sys().(*syscall.Stat_t).Ctim
}

// Match an interactive choice to its listing, then read the header and
// samples from the same file. Persisted selections use their digest instead.
func readNative(root *os.Root, name string, di bool, listed os.FileInfo) ([]byte, error) {
	if !takeName.MatchString(name) || strings.HasSuffix(name, ".di.wav") != di {
		return nil, DIChanged
	}
	f, info, err := privateFile(root, name)
	if err != nil {
		return nil, DIChanged
	}
	defer f.Close()
	if listed != nil && !sameTake(listed, info) {
		return nil, DIChanged
	}
	n, err := recordingBytes(f, info, di)
	if err != nil || n > MaxDIFrames*4 {
		return nil, DIChanged
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, DIChanged
	}
	if st, err := root.Lstat(name); err != nil || !sameTake(info, st) {
		return nil, DIChanged
	}
	return raw, nil
}

func SelectDI(path string) error {
	return selectDI(path, nil)
}

// SelectDI requires the take seen in the interactive list to still be current.
func (t Take) SelectDI() error {
	if t.info == nil {
		return DIChanged
	}
	return selectDI(t.Path, t.info)
}

func selectDI(path string, listed os.FileInfo) error {
	dir, err := recordingsDir()
	if err != nil || filepath.Dir(path) != dir {
		return DIChanged
	}
	root, err := selectionRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(path)
	if listed == nil {
		listed, err = root.Lstat(name)
		if err != nil {
			return DIChanged
		}
	}
	raw, err := readNative(root, name, true, listed)
	if err != nil {
		return err
	}
	if _, err := decodeDry(raw); err != nil {
		return err
	}
	s := selection{name, rand.Text(), time.Now().Add(30 * time.Minute).Unix(), sha256.Sum256(raw)}
	return publishSelection(root, s, listed)
}

func publishSelection(root *os.Root, s selection, listed os.FileInfo) error {
	data, err := json.Marshal(s)
	if err != nil {
		return DIChanged
	}
	tmp := ".select-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return DIChanged
	}
	defer root.Remove(tmp)
	_, err = f.Write(data)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return DIChanged
	}
	if st, err := root.Lstat(s.Name); err != nil || !sameTake(listed, st) {
		return DIChanged
	}
	if root.Rename(tmp, selectionFile) != nil {
		return DIChanged
	}
	return nil
}

func ClearDI() error {
	root, err := selectionRoot()
	if err == DINone {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(selectionFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return DIChanged
	}
	return nil
}

// SelectedDI never returns filenames or filesystem errors. An empty
// expected ID is allowed only when starting a new analysis.
func SelectedDI(expected string) (string, []float32, error) {
	root, err := selectionRoot()
	if err != nil {
		return "", nil, err
	}
	defer root.Close()
	f, info, err := privateFile(root, selectionFile)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, DINone
	}
	if err != nil {
		return "", nil, DIChanged
	}
	defer f.Close()
	var s selection
	data, err := io.ReadAll(io.LimitReader(f, 2049))
	if err != nil || len(data) > 2048 || json.Unmarshal(data, &s, json.RejectUnknownMembers(true)) != nil || !selectionID.MatchString(s.ID) || expected != "" && expected != s.ID {
		return "", nil, DIChanged
	}
	if left := s.Until - time.Now().Unix(); left <= 0 || left > 1800 {
		return "", nil, DIExpired
	}
	raw, err := readNative(root, s.Name, true, nil)
	if err != nil || sha256.Sum256(raw) != s.Digest {
		return "", nil, DIChanged
	}
	dry, err := decodeDry(raw)
	if err != nil {
		return "", nil, err
	}
	current, err := root.Lstat(selectionFile)
	if err != nil || !os.SameFile(info, current) {
		return "", nil, DIChanged
	}
	if time.Now().Unix() >= s.Until {
		return "", nil, DIExpired
	}
	return s.ID, dry, nil
}

func decodeDry(raw []byte) ([]float32, error) {
	dry := make([]float32, len(raw)/4)
	for i := range dry {
		bits := binary.LittleEndian.Uint32(raw[i*4:])
		if bits&0x7fffffff > math.Float32bits(math.MaxFloat32) {
			return nil, DIChanged
		}
		dry[i] = math.Float32frombits(bits)
	}
	return dry, nil
}
