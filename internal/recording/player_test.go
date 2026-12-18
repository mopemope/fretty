package recording

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTakeStereo(t *testing.T) {
	raw := []byte{0, 64, 0, 128, 0, 32, 0, 0}
	p := &Player{total: 16}
	p.fill(bytes.NewReader(raw))
	var out [24]byte
	p.Render(out[:])
	if out != [24]byte{} || !p.Start() {
		t.Fatal("muted startup")
	}
	for i := range out {
		out[i] = 1
	}
	p.Render(out[:])
	for i, want := range []float32{.06294627, -.12589254, .031473135, 0, 0, 0} {
		got := math.Float32frombits(binary.NativeEndian.Uint32(out[4*i:]))
		if math.Abs(float64(got-want)) > 1e-7 {
			t.Fatalf("%d: %v", i, got)
		}
	}
	if !p.Done() || p.Start() {
		t.Fatal("restarted")
	}
	p.Render(out[:])
	if out != [24]byte{} {
		t.Fatal("tail")
	}
	if n := testing.AllocsPerRun(1000, func() { p.read.Store(0); p.state.Store(playing); p.Render(out[:]) }); n != 0 {
		t.Fatal(n)
	}
}

func TestInvalidTake(t *testing.T) {
	path := filepath.Join(t.TempDir(), "take")
	reject := func(path string) {
		t.Helper()
		if p, err := OpenPlayer(path); err == nil {
			p.Close()
			t.Fatal("accepted invalid recording")
		}
	}
	reject(filepath.Dir(path))
	for _, size := range []int{0, 3, 4*MaxFrames + 4} {
		h := header(size)
		if err := os.WriteFile(path, h[:], 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, int64(44+size)); err != nil {
			t.Fatal(err)
		}
		reject(path)
	}
	for _, offset := range []int{0, 4, 20, 22, 24, 28, 32, 34, 36, 40} {
		h := header(4)
		h[offset] ^= 1
		if err := os.WriteFile(path, append(h[:], 0, 0, 0, 0), 0600); err != nil {
			t.Fatal(err)
		}
		reject(path)
	}
}

func TestTakeFailClosed(t *testing.T) {
	p := &Player{total: 16}
	if p.fill(bytes.NewReader([]byte{1})) == nil || !p.Done() {
		t.Fatal("short read")
	}
	p = &Player{total: 16}
	p.state.Store(playing)
	out := [8]byte{1}
	p.Render(out[:])
	if p.state.Load() != starved || out != [8]byte{} {
		t.Fatal("underrun")
	}
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	p = &Player{total: 8192, worker: make(chan error, 1)}
	go func() { p.worker <- p.fill(r) }()
	if _, err := w.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	p.Stop()
	if _, err := w.Write(bytes.Repeat([]byte{127}, 4095)); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil || p.Start() {
		t.Fatal("late restart", err)
	}
	p.Render(out[:])
	if out != [8]byte{} {
		t.Fatal("stale output")
	}
}
