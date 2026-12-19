package dsp

import (
	"slices"
	"testing"
)

func TestRockClock(t *testing.T) {
	for _, bpm := range []int{40, 137, 240} {
		var m metronome
		kit := drumKit{kick: []float32{1}, snare: []float32{1}, hat: []float32{1}}
		var buf [257]float32
		step := 0
		for start := 0; step < 32; start += len(buf) {
			clear(buf[:])
			m.mixRock(buf[:], nil, bpm, 1, &kit)
			for i, x := range buf {
				want := float32(0)
				if start+i == (step*(beatUnits/2)+bpm-1)/bpm {
					want = .009
					switch step % 4 {
					case 0:
						want += .032
					case 2:
						want += .027
					default:
						want *= .65
					}
					step++
				}
				if x != want {
					t.Fatalf("%d BPM sample %d: %g want %g", bpm, start+i, x, want)
				}
			}
		}
	}
}

func TestRockTails(t *testing.T) {
	render := func(split int) []float32 {
		var m Mono
		m.SetMuted(false)
		out := make([]float32, 70000)
		for _, part := range []struct{ start, end, bpm int }{{0, 10000, 137}, {10000, len(out), 240}} {
			m.SetRockDrums(part.bpm)
			for i := part.start; i < part.end; i += split {
				m.Process(out[i:min(i+split, part.end)], nil)
			}
		}
		m.SetMuted(true)
		var block [256]float32
		m.Process(block[:], nil)
		if block != [256]float32{} {
			t.Fatal("tail leaked through mute")
		}
		m.SetMuted(false)
		m.SetRockDrums(137)
		m.Process(block[:], nil)
		if !slices.Equal(block[:], out[:256]) || m.ClickBeat() != 1 {
			t.Fatal("restart")
		}
		if n := testing.AllocsPerRun(200, func() { m.Process(block[:], nil) }); n != 0 {
			t.Fatal(n)
		}
		return out
	}
	ref := render(512)
	for _, n := range []int{1, 17, 255} {
		if !slices.Equal(ref, render(n)) {
			t.Fatal("split", n)
		}
	}
}

// At 120 BPM, 6000 frames cover half an eighth. At 240 BPM the
// remaining half takes 3000 frames. A gain edit must leave the kick tail alone.
func TestRockTempoAndGain(t *testing.T) {
	var m metronome
	kick := make([]float32, 10000)
	kick[8999] = 1
	kit := drumKit{kick: kick, hat: []float32{1}}
	var left, right [9001]float32
	m.mixRock(left[:6000], right[:6000], 120, 1, &kit)
	m.mixRock(left[6000:], right[6000:], 240, .5, &kit)
	if left != right || left[8999] != .032 || left[9000] != float32(.009)*.5*.65 {
		t.Fatal(left[8999:], right[8999:])
	}
}
