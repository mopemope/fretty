package recording

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

type Take struct {
	Path   string
	Frames int
	info   os.FileInfo // snapshot from the list shown to the user
}

var takeName = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{12}(\.di)?\.wav$`)

// Recent lists private takes by UTC filename, reading only their headers.
// Listing writes nothing, so it works from any working directory.
func Recent(limit int) ([]Take, error) {
	return recent(limit, 4096)
}

func recent(limit, maxEntries int) ([]Take, error) {
	path, err := recordingsDir()
	if err != nil {
		return nil, err
	}
	root, err := privateDir(path, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	names, err := dir.Readdirnames(maxEntries + 2)
	if err != nil && err != io.EOF {
		return nil, err
	}
	// The private DI selection must not consume a recording slot.
	if i := slices.Index(names, selectionFile); i >= 0 {
		names = slices.Delete(names, i, i+1)
	}
	if len(names) > maxEntries {
		return nil, errors.New("Recording directory exceeds 4096 entries")
	}
	slices.Sort(names)
	var takes []Take
	for _, name := range slices.Backward(names) {
		if len(takes) >= limit {
			break
		}
		di := strings.HasSuffix(name, ".di.wav")
		if !takeName.MatchString(name) {
			continue
		}
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || owner(info) != uint32(os.Geteuid()) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
			continue
		}
		f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		n, err := recordingBytes(f, info, di)
		f.Close()
		if err == nil {
			takes = append(takes, Take{Path: filepath.Join(path, name), Frames: n / 4, info: info})
		}
	}
	return takes, nil
}
