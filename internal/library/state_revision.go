package library

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// The zero revision denotes a missing file. Hash the exact bytes read,
// including the trailing newline, without changing the file format.
type stateRevision [sha256.Size]byte

// ErrStateChanged means a newer edit or deletion prevented publication.
var ErrStateChanged = errors.New("State changed on disk · restart before editing")

func readState(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("Invalid state file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("State file too large")
	}
	return data, nil
}

// Lock the directory because writeState replaces the file by rename.
func withStateLock(path string, update func() error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	folder, err := openScanDir(dir)
	if err != nil {
		return err
	}
	defer folder.Close()
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	return update()
}

func (base *stateRevision) save(path string, data []byte, limit int64) error {
	data = append(data, '\n')
	if int64(len(data)) > limit {
		return errors.New("State file too large")
	}
	return base.replace(path, data, limit)
}

// A nil replacement deletes the file. Advance the revision only on success.
func (base *stateRevision) replace(path string, data []byte, limit int64) error {
	return withStateLock(path, func() error {
		current, err := readState(path, limit)
		if err != nil {
			return err
		}
		var revision stateRevision
		if current != nil {
			revision = sha256.Sum256(current)
		}
		if revision != *base {
			return ErrStateChanged
		}
		if data == nil {
			if current != nil {
				if err := os.Remove(path); err != nil {
					return err
				}
			}
			*base = stateRevision{}
			return nil
		}
		if err := writeStateBytes(path, data); err != nil {
			return err
		}
		*base = sha256.Sum256(data)
		return nil
	})
}
