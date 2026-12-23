package dsp

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func cabWave(t *testing.T, id, role string, taps []float32) Block {
	t.Helper()
	data := monoWave(4, len(taps))
	for i, v := range taps {
		binary.LittleEndian.PutUint32(data[44+i*4:], math.Float32bits(v))
	}
	path := filepath.Join(t.TempDir(), id+".wav")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return Block{ID: id, Kind: "ir", File: path, Role: role, Mix: 1}
}

func TestCabReference(t *testing.T) {
	// Same tolerance as TestRoomReference for rounding to float32.
	for _, n := range []int{383, 384, 385, 448, 511, 512, 513, 1024, 2049, 4096} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			taps := make([]float32, n)
			for i := range taps {
				taps[i] = float32(.01 * math.Cos(.121*float64(i)) * math.Exp(-3*float64(i)/float64(n)))
			}
			taps[0], taps[n-1] = .5, -.125
			src := make([]float32, 4*n+512)
			for i := range 3 * n {
				src[i] = float32(.4 * math.Sin(.00023*float64(i*i)))
			}
			src[0] = 1
			want := slices.Clone(src)
			newFIR(taps).process(want)
			run := func(role string, sizes ...int) []float32 {
				t.Helper()
				m, err := (Rig{Blocks: []Block{cabWave(t, "test", role, taps)}}).Prepare()
				if err != nil {
					t.Fatal(err)
				}
				f := m.chain.stages[0].ir
				if (f.tail != nil) != (n >= 384) || f.length != n {
					t.Fatal("unexpected convolution plan", role, n)
				}
				m.SetMuted(false)
				got := slices.Clone(src)
				for i, j := 0, 0; i < len(got); j++ {
					end := min(len(got), i+sizes[j%len(sizes)])
					if !m.Process(got[i:end], got[i:end]) {
						t.Fatal(i)
					}
					i = end
				}
				return got
			}
			got := run("cab", len(src))
			if !slices.Equal(got, run("", 1, 17, 64, 65, 128, 256, 511, 512)) {
				t.Fatal("split mismatch")
			}
			var peak, sq float64
			for i, v := range got {
				d := float64(v) - float64(want[i])
				if !(math.Abs(d) < 1e-6) {
					t.Fatalf("sample %d got %g want %g", i, v, want[i])
				}
				peak = max(peak, math.Abs(d))
				sq += d * d
			}
			t.Logf("max abs %.4g RMSE %.4g", peak, math.Sqrt(sq/float64(len(got))))
		})
	}
}

func TestCabPartitionPriority(t *testing.T) {
	// Only the right channel of the short Cab needs an FFT. It must not
	// displace a longer Cab even when it appears first in the chain.
	delay := make([]float32, 384)
	delay[383] = 1
	short := slices.Clone(delay)
	short[0] = .5
	long := make([]float32, 512)
	long[0], long[511] = 1, .25
	cost := partitionBytes(len(short))
	for _, extra := range []int{0, cost - 1, cost, 2 * cost} {
		c := chain{stages: []stage{
			{merged: true, ir: newFIR(delay), second: &irChannel{ir: newFIR(short)}},
			{merged: true, ir: newFIR(long), second: &irChannel{ir: newFIR(long)}},
		}}
		c.partitionCabs(2*partitionBytes(len(long)) + extra)
		if c.stages[1].ir.tail == nil || c.stages[1].second.ir.tail == nil || c.stages[0].ir.tail != nil {
			t.Fatal("lost long Cab or partitioned a pure delay", extra)
		}
		if (c.stages[0].second.ir.tail != nil) != (extra >= cost) {
			t.Fatal("incorrect single-channel budget", extra)
		}
	}
}

// Place the strongest tap beyond the direct head. A truncated alignment
// probe would either see no signal or choose the weak tap at zero.
func TestCabAlign(t *testing.T) {
	left := cabWave(t, "left", "", []float32{1})
	taps := make([]float32, 4096)
	taps[0], taps[3073] = .01, 1
	right := cabWave(t, "right", "cab", taps)
	left.Branch, right.Branch = "left", "right"
	mix := DefaultMixer()
	mix.AutoAlign = true
	m, err := (Rig{Blocks: []Block{left, right}, Mixer: &mix}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if l, r := m.Alignment(); l != 3073 || r != 0 || m.chain.stages[1].ir.tail == nil {
		t.Fatal(l, r)
	}
}

func TestCabPartitionBudget(t *testing.T) {
	// Two full rooms and one shorter room leave space for just one Cab
	// channel. A mono post-stage needs two, even with a shared WAV.
	left := cabWave(t, "left", "", []float32{1})
	right := cabWave(t, "right", "", []float32{-.5})
	left.Branch, right.Branch = "left", "right"
	taps := make([]float32, 4096)
	taps[0], taps[4095] = 1, .25
	cab := cabWave(t, "cab", "cab", taps)
	cab.Branch = "post"
	hall := cabWave(t, "hall", "room", make([]float32, 96000))
	hall.Branch = "post"
	room := cabWave(t, "room", "reverb", make([]float32, 32000))
	for _, blocks := range [][]Block{{room, left, right, cab, hall}, {room, left, right, hall, cab}} {
		m, err := (Rig{Blocks: blocks}).Prepare()
		if err != nil {
			t.Fatal(err)
		}
		for i, b := range blocks {
			s := m.chain.stages[i]
			if b.ID == "cab" && (s.ir.tail != nil || s.second.ir.tail != nil) {
				t.Fatal("post Cab exceeded budget")
			}
			if b.ID == "hall" && (s.ir.tail == nil || s.second.ir.tail == nil) {
				t.Fatal("lost room partitions")
			}
		}
	}
	m, err := (Rig{Blocks: []Block{left, right, cab, hall}}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	s := m.chain.stages[2]
	if s.ir.tail == nil || s.second.ir.tail == nil || s.ir.tail == s.second.ir.tail {
		t.Fatal("independent post histories required")
	}

	// The same budget can accelerate one mono Cab, but not both.
	a, b := cab, cab
	a.Branch, b.Branch, b.ID = "", "", "another"
	m, err = (Rig{Blocks: []Block{a, b, room, left, right, hall}}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if m.chain.stages[0].ir.tail == nil || m.chain.stages[1].ir.tail != nil {
		t.Fatal("expected exactly one partitioned mono Cab")
	}
}

func TestCabWaitStereo(t *testing.T) {
	left := []float32{.001, 1, 0, 0}
	right := []float32{0, .0001, 0, -.25}
	for _, pair := range [][][]float32{{left, right}, {right, left}} {
		if got := cabWait(pair); got != 3 {
			t.Fatal("later channel", got)
		}
	}
	if got := cabWait([][]float32{{0, 0, 0}}); got != 0 {
		t.Fatal("silent", got)
	}
}
