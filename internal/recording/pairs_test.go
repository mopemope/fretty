package recording

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordingPairs(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir, err := recordingsDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, n int, di bool) {
		h := header(n * 4)
		suffix := ".wav"
		v := uint32(0xe0004000)
		if di {
			h = diHeader(n * 4)
			suffix = ".di.wav"
			v = math.Float32bits(.125)
		}
		data := make([]byte, 44+n*4)
		copy(data, h[:])
		binary.LittleEndian.PutUint32(data[44:], v)
		if err := os.WriteFile(filepath.Join(dir, "20261224T123456Z-00000000000"+name+suffix), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("1", 8, true)
	write("1", 8, false)
	write("2", 9, true)
	write("2", 8, false)
	write("3", 8, true)
	write("4", 8, false)
	v, err := Pairs()
	if err != nil || len(v) != 4 || v[0].DI.Frames != 0 || v[1].Mix.Frames != 0 || v[2].Aligned() || !v[3].Aligned() {
		t.Fatal(v, err)
	}
	for _, p := range v[:3] {
		if _, _, err := p.ReadMix(); err == nil {
			t.Fatal("unpaired Mix")
		}
	}
	if _, _, err := v[2].ReadDI(); err != nil {
		t.Fatal(err)
	}
	p := v[3]
	mix, h, err := p.ReadMix()
	if err != nil || mix[0][0] != .5 || mix[1][0] != -.25 || !p.Unchanged(false, h) {
		t.Fatal(mix, err)
	}
	dry, h, err := p.ReadDI()
	if err != nil || dry[0] != .125 || !p.Unchanged(true, h) {
		t.Fatal(dry, err)
	}
	if err := os.Chmod(p.DI.Path, 0644); err != nil {
		t.Fatal(err)
	}
	if p.Unchanged(true, h) {
		t.Fatal("accepted non-private DI")
	}
	if _, _, err := SelectedDI(""); err != DINone {
		t.Fatal("analysis selected a shared DI", err)
	}
	// Replacing a take while the picker is open must require a rescan,
	// even if the replacement has the same length and modification time.
	info, err := os.Stat(p.Mix.Path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := filepath.Join(dir, "replacement")
	hdr := header(8 * 4)
	if err := os.WriteFile(replacement, append(hdr[:], make([]byte, 8*4)...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(replacement, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, p.Mix.Path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.ReadMix(); err != DIChanged {
		t.Fatal("loaded replacement Mix", err)
	}
}
