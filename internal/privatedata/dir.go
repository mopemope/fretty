// Package privatedata opens private FretTTY directories under XDG_DATA_HOME.
package privatedata

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

var ErrPath = errors.New("Invalid private data path")

// Path resolves a fixed application subfolder, never a user label.
func Path(folder string) (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	base = strings.TrimRight(base, "/")
	if !filepath.IsAbs(base) || filepath.Clean(base) != base || !utf8.ValidString(base) || strings.IndexFunc(base, unicode.IsControl) >= 0 {
		return "", ErrPath
	}
	return filepath.Join(base, "fretty", folder), nil
}

func owner(info os.FileInfo) uint32 { return info.Sys().(*syscall.Stat_t).Uid }

// Descend through pinned directories. Shared sticky ancestors (e.g. /tmp)
// are allowed only above the user-owned data home.
func Open(path string, create bool) (*os.Root, error) {
	root, err := os.OpenRoot("/")
	if err != nil {
		return nil, err
	}
	defer func() {
		if root != nil {
			root.Close()
		}
	}()
	top, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, name := range parts {
		info, e := root.Lstat(name)
		if create && errors.Is(e, os.ErrNotExist) {
			if e = root.Mkdir(name, 0700); e != nil {
				return nil, e
			}
			info, e = root.Lstat(name)
		}
		if e != nil {
			return nil, e
		}
		mine := owner(info) == uint32(os.Geteuid())
		trusted := mine || owner(info) == owner(top)
		safe := info.Mode().Perm()&0022 == 0
		if !info.IsDir() || !trusted || (!safe && info.Mode()&os.ModeSticky == 0) ||
			(i >= len(parts)-3 && (!mine || !safe)) || (i >= len(parts)-2 && info.Mode().Perm() != 0700) {
			return nil, fmt.Errorf("Check private directory ownership, permissions and links (%q)", name)
		}
		next, e := root.OpenRoot(name)
		if e != nil {
			return nil, e
		}
		root.Close()
		root = next
		actual, e := root.Stat(".")
		if e != nil || !os.SameFile(info, actual) {
			return nil, errors.New("Private directory changed")
		}
		if mine && safe {
			if _, e := root.Lstat(".git"); e == nil || !errors.Is(e, os.ErrNotExist) {
				return nil, errors.New("Choose a private folder outside Git worktrees")
			}
		}
	}
	dir := root
	root = nil
	return dir, nil
}
