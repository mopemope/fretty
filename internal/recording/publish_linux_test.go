package recording

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAnonymousPublication(t *testing.T) {
	for _, mode := range []string{"native", "legacy", "collision", "cancel", "unsupported", "denied", "no-proc", "late-failure"} {
		t.Run(mode, func(t *testing.T) {
			base := t.TempDir()
			t.Setenv("XDG_DATA_HOME", base)
			dir := filepath.Join(base, "fretty", "recordings")
			var anon, source *os.File
			open := func(root *os.Root) (*os.File, error) {
				if mode == "unsupported" {
					return nil, syscall.EOPNOTSUPP
				}
				f, e := anonymous(root)
				anon = f
				return f, e
			}
			probes, attempts := 0, 0
			link := func(src linkSource, d *os.File, name string, check func() error) error {
				source = src.fd
				if name == "." {
					probes++
					if mode == "denied" {
						return syscall.EPERM
					}
					if mode != "native" && src.flags == atEmptyPath {
						// Simulate the old kernel's permission check only. The procfs
						// lookup and actual link are real and use the process's own FD.
						return os.NewSyscallError("linkat", syscall.ENOENT)
					}
					if mode == "no-proc" {
						return syscall.ENOENT
					}
				} else {
					attempts++
					if mode == "late-failure" {
						return syscall.EOPNOTSUPP
					}
				}
				return linkFile(src, d, name, check)
			}
			w, e := newWAV(nil, open, link)
			defer func() {
				for _, f := range []*os.File{anon, source} {
					if f != nil {
						if _, err := f.Stat(); !errors.Is(err, os.ErrClosed) {
							t.Error("open descriptor", err)
						}
					}
				}
			}()
			if mode == "unsupported" || mode == "denied" || mode == "no-proc" {
				want := map[string]syscall.Errno{"unsupported": syscall.EOPNOTSUPP, "denied": syscall.EPERM, "no-proc": syscall.ENOENT}[mode]
				if !errors.Is(e, want) || w != nil || attempts != 0 || probes != map[string]int{"unsupported": 0, "denied": 1, "no-proc": 2}[mode] {
					t.Fatal(w, e, attempts, probes)
				}
				if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
					t.Fatal(files, err)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			t.Logf("euid=%d flags=%#x", os.Geteuid(), w.source.flags)
			if mode != "native" && w.source.flags != atSymlinkFollow {
				t.Fatal(w.source.flags)
			}
			if err := w.WriteBlock(make([]byte, 8)); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(dir, w.name)
			if mode == "collision" {
				if err := os.Symlink("keep", target); err != nil {
					t.Fatal(err)
				}
			}
			path, err := w.Finish(nil, nil, func() error {
				if mode == "cancel" {
					return syscall.ECANCELED
				}
				return nil
			})
			if attempts != 1 {
				t.Fatal(attempts)
			}
			switch mode {
			case "collision":
				dst, e := os.Readlink(target)
				if !errors.Is(err, os.ErrExist) || path != "" || e != nil || dst != "keep" {
					t.Fatal(err, e, path, dst)
				}
			case "cancel", "late-failure":
				want := syscall.ECANCELED
				if mode == "late-failure" {
					want = syscall.EOPNOTSUPP
				}
				files, e := os.ReadDir(dir)
				if !errors.Is(err, want) || path != "" || e != nil || len(files) != 0 {
					t.Fatal(err, e, path, files)
				}
			default:
				data, e := os.ReadFile(path)
				if err != nil || e != nil || len(data) != 48 || path != target {
					t.Fatal(err, e, path)
				}
			}
		})
	}
}
