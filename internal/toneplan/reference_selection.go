package toneplan

import (
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/privatedata"
	"github.com/mopemope/fretty/internal/recording"
)

const selectedFile = "selected.json"

var (
	refNone    = errors.New("reference_not_selected")
	refChanged = errors.New("reference_changed")
	refExpired = errors.New("reference_expired")
)

type referenceSelection struct {
	ID     string
	Path   string
	Digest [32]byte
	Until  int64
}

func referenceError(err error) Result {
	code := refChanged.Error()
	if err == refNone || err == refExpired {
		code = err.Error()
	}
	return Result{Version: 1, Code: code, Hints: []string{"Check the local WAV selection and request tone_reference again. Never submit a path to MCP."}}
}

func referenceRoot(create bool) (*os.Root, error) {
	path, err := privatedata.Path("reference")
	if err != nil {
		return nil, refChanged
	}
	root, err := privatedata.Open(path, create)
	if !create && errors.Is(err, os.ErrNotExist) {
		return nil, refNone
	}
	if err != nil {
		return nil, refChanged
	}
	return root, nil
}

// SelectReference is only reachable from the local CLI. A bad replacement
// leaves the previous choice intact. No audio is copied into the data home.
func SelectReference(path string) error {
	// Abs cleans ".." first, which can point at a different WAV when the
	// preceding component is a symlink. Check the original spelling too.
	abs, err := filepath.Abs(path)
	if err != nil || !dsp.DirectAssetPath(path) || !dsp.DirectAssetPath(abs) {
		return refChanged
	}
	_, digest, err := dsp.ReadReferenceWithDigest(abs)
	if err != nil {
		return err
	}
	rec := referenceSelection{rand.Text(), abs, digest, time.Now().Add(30 * time.Minute).Unix()}
	root, err := referenceRoot(true)
	if err != nil {
		return err
	}
	defer root.Close()
	return writeSelection(root, rec)
}

func writeSelection(root *os.Root, rec any) error {
	data, err := json.Marshal(rec)
	if err != nil || len(data) > MaxJSON {
		return refChanged
	}
	tmp := ".pending-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return refChanged
	}
	defer root.Remove(tmp)
	_, err = f.Write(data)
	if errors.Join(err, f.Sync(), f.Close()) != nil || root.Rename(tmp, selectedFile) != nil {
		return refChanged
	}
	return nil
}

func ClearReference() error {
	root, err := referenceRoot(false)
	if err == refNone {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(selectedFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return refChanged
	}
	return nil
}

func selectedReference(id string) (*referenceSelection, [][]float32, error) {
	root, err := referenceRoot(false)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	var sel referenceSelection
	st, err := readSelection(root, &sel)
	if err != nil {
		return nil, nil, err
	}
	if !recording.ValidSelectionID(sel.ID) || id != "" && id != sel.ID || !filepath.IsAbs(sel.Path) {
		return nil, nil, refChanged
	}
	if left := sel.Until - time.Now().Unix(); left <= 0 || left > 1800 {
		return nil, nil, refExpired
	}
	if !dsp.DirectAssetPath(sel.Path) {
		return nil, nil, refChanged
	}
	planes, digest, err := dsp.ReadReferenceWithDigest(sel.Path)
	if err != nil || digest != sel.Digest {
		return nil, nil, refChanged
	}
	if current, err := root.Lstat(selectedFile); err != nil || !os.SameFile(st, current) {
		return nil, nil, refChanged
	}
	if time.Now().Unix() >= sel.Until {
		return nil, nil, refExpired
	}
	return &sel, planes, nil
}

func ReferenceStatus(data []byte) Result {
	if Decode(data, &struct{}{}) != nil {
		return Failure(Invalid)
	}
	sel, planes, err := selectedReference("")
	if err != nil {
		return referenceError(err)
	}
	info := ReferenceInfo{ID: sel.ID, Channels: len(planes), Seconds: float64(len(planes[0])) / recording.Rate}
	return Result{Version: 1, Code: "ok", Count: 1, Reference: &info, selection: sel}
}

// CheckReference drops in-flight measurements if the local selection has
// changed, expired or been revoked while the worker was fitting candidates.
func (r Result) CheckReference() Result {
	if r.selection == nil {
		return r
	}
	current, _, err := selectedReference(r.selection.ID)
	if err != nil || *current != *r.selection {
		return referenceError(err)
	}
	return r
}

func readSelection(root *os.Root, v any) (os.FileInfo, error) {
	st, err := root.Lstat(selectedFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, refNone
	}
	if err != nil || !st.Mode().IsRegular() || !private(st) || st.Sys().(*syscall.Stat_t).Nlink != 1 || st.Size() > MaxJSON {
		return nil, refChanged
	}
	f, err := root.OpenFile(selectedFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, refChanged
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(st, opened) {
		return nil, refChanged
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxJSON+1))
	if err != nil || Decode(data, v) != nil {
		return nil, refChanged
	}
	return st, nil
}
