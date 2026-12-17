package recording

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func create(t *testing.T) *WAV {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	w, e := New()
	if e != nil {
		t.Fatal(e)
	}
	return w
}

func TestStereoWAV(t *testing.T) {
	w := create(t)
	var raw []byte
	for _, x := range []float32{-1, 1, .5, -.25, 0, 2, -2, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		raw = binary.NativeEndian.AppendUint32(raw, math.Float32bits(x))
	}
	for _, part := range [][]byte{raw[:8], raw[8:]} {
		if err := w.WriteBlock(part); err != nil {
			t.Fatal(err)
		}
	}
	path, err := w.Finish(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := hex.DecodeString("524946463800000057415645666d7420100000000100020080bb000000ee02000400100064617461140000000080ff7f004000e00000ff7f0080000000000000")
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%v %s %x", err, path, got)
	}
	if filepath.Dir(path) != filepath.Join(os.Getenv("XDG_DATA_HOME"), "fretty", "recordings") {
		t.Fatal(path)
	}
	for name, mode := range map[string]os.FileMode{path: 0600, filepath.Dir(path): 0700} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatal(name, info, err)
		}
	}
}

func TestLimit(t *testing.T) {
	w := create(t)
	w.frames = MaxFrames - 3
	if e := w.WriteBlock(make([]byte, 17*8)); e != nil {
		t.Fatal(e)
	}
	if e := w.WriteBlock(make([]byte, 8)); e != nil {
		t.Fatal(e)
	}
	info, e := w.dir.Stat(w.temp)
	if e != nil || info.Size() != 44+3*4 || w.frames != 28800000 {
		t.Fatal(e, info, w.frames)
	}
	w.Finish(errors.New("test"), nil)
}

type failedFile struct {
	file
	step string
}

func (f failedFile) Write(b []byte) (int, error) {
	switch f.step {
	case "short":
		return len(b) - 1, nil
	case "data":
		return 0, io.ErrClosedPipe
	}
	return f.file.Write(b)
}

func (f failedFile) WriteAt(b []byte, off int64) (int, error) {
	if f.step == "header" {
		return 0, nil
	}
	return f.file.WriteAt(b, off)
}

func (f failedFile) Sync() error {
	if f.step == "sync" {
		return io.ErrClosedPipe
	}
	return f.file.Sync()
}

func (f failedFile) Close() error {
	err := f.file.Close()
	if f.step == "close" {
		return io.ErrClosedPipe
	}
	return err
}

func TestFailure(t *testing.T) {
	for _, step := range []string{"empty", "partial", "short", "data", "header", "sync", "close", "cancel", "collision", "symlink"} {
		t.Run(step, func(t *testing.T) {
			w := create(t)
			dir := w.dir.Name()
			w.f = failedFile{w.f, step}
			if step == "partial" {
				w.WriteBlock([]byte{1})
			} else if step != "empty" {
				w.WriteBlock(make([]byte, 8))
			}
			target := filepath.Join(dir, w.name)
			count := 0
			switch step {
			case "collision":
				if e := os.WriteFile(target, []byte("keep"), 0600); e != nil {
					t.Fatal(e)
				}
				count = 1
			case "symlink":
				if e := os.Symlink("keep", target); e != nil {
					t.Fatal(e)
				}
				count = 1
			}
			path, e := w.Finish(nil, func() error {
				if step == "cancel" {
					return io.ErrClosedPipe
				}
				return nil
			})
			if e == nil || path != "" {
				t.Fatal(path, e)
			}
			entries, e := os.ReadDir(dir)
			if e != nil || len(entries) != count {
				t.Fatal(e, entries)
			}
			if step == "collision" {
				b, _ := os.ReadFile(target)
				if string(b) != "keep" {
					t.Fatal(b)
				}
			}
			if step == "symlink" {
				b, _ := os.Readlink(target)
				if b != "keep" {
					t.Fatal(b)
				}
			}
		})
	}
}

func TestDestination(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("XDG_DATA_HOME", "")
	w, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if w.dir.Name() != filepath.Join(base, ".local/share/fretty/recordings") {
		t.Fatal(w.dir.Name())
	}
	w.Finish(nil, nil)
	for _, bad := range []string{"relative", base + "/../other", base + "/bad\nname"} {
		t.Setenv("XDG_DATA_HOME", bad)
		if _, err := New(); err == nil {
			t.Fatal(bad)
		}
	}
	t.Setenv("XDG_DATA_HOME", base)
	if _, err := New(base); err == nil {
		t.Fatal("asset directory")
	}
	app := filepath.Join(base, "fretty")
	if e := os.Mkdir(app, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(app, 0755); e != nil {
		t.Fatal(e)
	}
	if _, err := New(); err == nil {
		t.Fatal("public")
	}
	if info, _ := os.Stat(app); info.Mode().Perm() != 0755 {
		t.Fatal(info)
	}
	if e := os.Chmod(app, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(t.TempDir(), filepath.Join(app, "recordings")); e != nil {
		t.Fatal(e)
	}
	if _, err := New(); err == nil {
		t.Fatal("link")
	}
}

func TestTempNameChanged(t *testing.T) {
	w := create(t)
	if err := w.WriteBlock(make([]byte, 8)); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(w.dir.Name(), w.temp)
	if err := os.Rename(name, name+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("another take"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := w.Finish(nil, nil)
	if err == nil || path != "" {
		t.Fatal(path, err)
	}
	if b, e := os.ReadFile(name); e != nil || string(b) != "another take" {
		t.Fatal(e, string(b))
	}
}

func TestPublicationBoundary(t *testing.T) {
	for _, mode := range []string{"moved", "permission", "late-cancel", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			w := create(t)
			if err := w.WriteBlock(make([]byte, 8)); err != nil {
				t.Fatal(err)
			}
			dir := w.dir.Name()
			switch mode {
			case "moved":
				if e := os.Rename(dir, dir+".old"); e != nil {
					t.Fatal(e)
				}
				dir += ".old"
			case "permission":
				if e := os.Chmod(dir, 0755); e != nil {
					t.Fatal(e)
				}
			}
			tmp := filepath.Join(dir, w.temp)
			final := filepath.Join(dir, w.name)
			replaced := false
			path, err := w.Finish(nil, func() error {
				if mode == "late-cancel" {
					if _, e := os.Stat(final); e == nil {
						return io.ErrClosedPipe
					}
				}
				if mode == "replacement" && !replaced {
					replaced = true
					if e := os.Rename(tmp, tmp+".old"); e != nil {
						t.Fatal(e)
					}
					if e := os.WriteFile(tmp, []byte("keep"), 0600); e != nil {
						t.Fatal(e)
					}
				}
				return nil
			})
			if path != "" || err == nil {
				t.Errorf("published %q (%v)", path, err)
			}
			if _, e := os.Lstat(final); !errors.Is(e, os.ErrNotExist) {
				t.Error("unexpected final name", e)
			}
			if mode == "replacement" {
				if b, e := os.ReadFile(tmp); e != nil || string(b) != "keep" {
					t.Error("replacement lost", e)
				}
			} else if _, e := os.Stat(tmp); !errors.Is(e, os.ErrNotExist) {
				t.Error("temporary name left", e)
			}
		})
	}
}

func TestRollbackKeepsReplacement(t *testing.T) {
	w := create(t)
	if err := w.WriteBlock(make([]byte, 8)); err != nil {
		t.Fatal(err)
	}
	final := filepath.Join(w.dir.Name(), w.name)
	path, err := w.Finish(nil, func() error {
		if _, err := os.Stat(final); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err := os.Remove(final); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(final, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		return io.ErrClosedPipe
	})
	data, e := os.ReadFile(final)
	if path != "" || err == nil || e != nil || string(data) != "keep" {
		t.Fatal(path, err, e, string(data))
	}
}
