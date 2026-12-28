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
	path, err := w.Finish(nil, nil, nil)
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
	info, e := w.inode.Stat()
	if e != nil || info.Size() != 44+3*4 || w.frames != 28800000 {
		t.Fatal(e, info, w.frames)
	}
	w.Finish(errors.New("test"), nil, nil)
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
			path, e := w.Finish(nil, func(string) error {
				if step == "cancel" {
					return io.ErrClosedPipe
				}
				return nil
			}, nil)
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
	w.Finish(nil, nil, nil)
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

func TestPublicationBoundary(t *testing.T) {
	for _, mode := range []string{"moved", "permission"} {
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
			path, err := w.Finish(nil, nil, nil)
			if path != "" || err == nil {
				t.Fatalf("published %q (%v)", path, err)
			}
			entries, e := os.ReadDir(dir)
			if e != nil || len(entries) != 0 {
				t.Fatal(e, entries)
			}
		})
	}
}

// Even a file created under the former temporary name at the last moment
// must never supply the WAV contents or be removed during cleanup.
func TestPublicationUsesPinnedFile(t *testing.T) {
	for _, mode := range []string{"publish", "cancel", "collision", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			w := create(t)
			if err := w.WriteBlock(make([]byte, 8)); err != nil {
				t.Fatal(err)
			}
			dir := w.dir.Name()
			old := filepath.Join(dir, "."+w.name+".tmp")
			target := filepath.Join(dir, w.name)
			path, err := w.Finish(nil, func(candidate string) error {
				entries, e := os.ReadDir(dir)
				if e != nil || len(entries) != 0 || candidate != target {
					t.Fatal(entries, e, candidate)
				}
				if e = os.WriteFile(old, []byte("keep"), 0600); e != nil {
					t.Fatal(e)
				}
				switch mode {
				case "cancel":
					return io.ErrClosedPipe
				case "collision":
					return os.WriteFile(target, []byte("other"), 0600)
				case "symlink":
					return os.Symlink(old, target)
				}
				return nil
			}, nil)
			if data, e := os.ReadFile(old); e != nil || string(data) != "keep" {
				t.Fatal(e, string(data))
			}
			if mode == "publish" {
				data, e := os.ReadFile(path)
				if e != nil || err != nil || path != target || len(data) != 48 || string(data[:4]) != "RIFF" {
					t.Fatal(e, err, path, data)
				}
				return
			}
			if path != "" || err == nil {
				t.Fatal(path, err)
			}
			switch mode {
			case "cancel":
				if _, e := os.Lstat(target); !errors.Is(e, os.ErrNotExist) {
					t.Fatal(e)
				}
			case "collision":
				if data, e := os.ReadFile(target); e != nil || string(data) != "other" {
					t.Fatal(e, string(data))
				}
			case "symlink":
				if dst, e := os.Readlink(target); e != nil || dst != old {
					t.Fatal(e, dst)
				}
			}
		})
	}
}

func TestRecentSkipsInvalidTakesBeforeLimiting(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fretty", "recordings")
	t.Setenv("XDG_DATA_HOME", filepath.Dir(filepath.Dir(dir)))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		h := header(4)
		if err := os.WriteFile(path, append(h[:], 0, 0, 0, 0), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	newest := write("20260102T000000Z-abcdef012345.wav", 0600)
	older := write("20260101T000000Z-abcdef012345.wav", 0600)
	write("renamed.wav", 0600)
	if err := os.Chmod(write("20260103T000000Z-abcdef012345.wav", 0600), 0644); err != nil {
		t.Fatal(err)
	}
	broken := write("20260104T000000Z-abcdef012345.wav", 0600)
	if err := os.Truncate(broken, 44); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(newest, filepath.Join(dir, "20260105T000000Z-abcdef012345.wav")); err != nil {
		t.Fatal(err)
	}
	linked := write("20260106T000000Z-abcdef012345.wav", 0600)
	if err := os.Link(linked, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	got, err := Recent(1)
	if err != nil || len(got) != 1 || got[0].Path != newest || got[0].Frames != 1 {
		t.Fatal(got, err)
	}
	got, err = Recent(10)
	if err != nil || len(got) != 2 || got[1].Path != older {
		t.Fatal(got, err)
	}
	// Listing from a folder that contains the takes, such as $HOME, still
	// works. Only writing there is refused.
	t.Chdir(filepath.Dir(dir))
	if got, err := Recent(10); err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if _, err := New(); err == nil {
		t.Fatal("recorded inside the working directory")
	}
}
