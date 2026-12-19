package library

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"

	"github.com/mopemope/fretty.go/internal/config"
)

// Lock the directory, not the inode that rename replaces. Concurrent Amp
// writers must check the loaded version and publish in one critical section.
func replaceRig(dir, temp, target, hash string) error {
	folder, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer folder.Close()
	if err := unix.Flock(int(folder.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return errors.New("Could not lock Rig folder · retry")
	}
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("Not a regular Rig file")
	}
	original, err := config.LoadRig(target)
	if err != nil || original.RigHash != hash {
		return errors.New("Rig changed on disk · use Save As")
	}
	return os.Rename(temp, target)
}
