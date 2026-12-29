package recording

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestExportStereo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "render.wav")
	audio := [2][]float32{{1.25, .25}, {-.5, -1.5}}
	cancel := errors.New("changed")
	if err := ExportStereo(path, audio, func() error { return cancel }); !errors.Is(err, cancel) {
		t.Fatal(err)
	}
	for _, bad := range [][2][]float32{{}, {{1}, {1, 2}}, {{1}, {float32(math.NaN())}}} {
		if ExportStereo(path, bad, nil) == nil {
			t.Fatal(bad)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if err := ExportStereo(path, audio, nil); err != nil {
		t.Fatal(err)
	}
	stat, err := os.Stat(path)
	if err != nil || stat.Mode().Perm() != 0600 {
		t.Fatal(stat, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 74 || string(data[38:42]) != "fact" || binary.LittleEndian.Uint32(data[46:]) != 2 {
		t.Fatal(data, err)
	}
	for i, x := range []float32{1.25, -.5, .25, -1.5} {
		if binary.LittleEndian.Uint32(data[58+i*4:]) != math.Float32bits(x) {
			t.Fatal(i)
		}
	}
	late := filepath.Join(dir, "late.wav")
	if err := ExportStereo(late, audio, func() error { return os.WriteFile(late, []byte("old"), 0600) }); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if err := ExportStereo(late, audio, nil); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(late); err != nil || string(got) != "old" {
		t.Fatal(got, err)
	}
}
