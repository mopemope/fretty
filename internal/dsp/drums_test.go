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
			m.mixRock(buf[:], nil, bpm, 1, &kit, Rock8)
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
	m.mixRock(left[:6000], right[:6000], 120, 1, &kit, Rock8)
	m.mixRock(left[6000:], right[6000:], 240, .5, &kit, Rock8)
	if left != right || left[8999] != .032 || left[9000] != float32(.009)*.5*.65 {
		t.Fatal(left[8999:], right[8999:])
	}
}

func TestDrumPatterns(t *testing.T) {
	kit := drumKit{kick: []float32{1}, snare: []float32{1}, hat: []float32{1}}
	for pattern, want := range map[DrumPattern][]int{
		Rock8:   {0, 12000, 24000, 36000, 48000, 60000, 72000, 84000},
		Heavy:   {0, 12000, 24000, 36000, 48000, 60000, 72000, 84000},
		Rock16:  {0, 6000, 12000, 18000, 24000, 30000, 36000, 42000, 48000, 54000, 60000, 66000, 72000, 78000, 84000, 90000},
		Shuffle: {0, 16000, 24000, 40000, 48000, 64000, 72000, 88000},
	} {
		var m metronome
		out := make([]float32, 96000)
		m.mixRock(out, nil, 120, 1, &kit, pattern)
		var hits []int
		for i, x := range out {
			if x != 0 {
				hits = append(hits, i)
			}
		}
		if !slices.Equal(hits, want) || (out[12000] > .03) != (pattern == Heavy) {
			t.Fatal(pattern, hits, out[12000])
		}
	}
}

func TestDrumCountIn(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	m.SetDrums(120, Shuffle, true)
	var block [24000]float32
	for beat := 1; beat <= 4; beat++ {
		m.Process(block[:], nil)
		if !m.CountingIn() || m.ClickBeat() != beat || block[0] == 0 || block[16000] != 0 {
			t.Fatal(beat)
		}
	}
	m.Process(block[:], nil)
	if m.CountingIn() || m.ClickBeat() != 1 || block[16000] == 0 {
		t.Fatal("missing shuffle")
	}
	m.SetDrums(120, Rock16, true)
	m.Process(block[:], nil)
	if m.CountingIn() || m.ClickBeat() != 2 || block[6000] == 0 {
		t.Fatal("pattern change restarted clock")
	}
}

func TestFastHatTails(t *testing.T) {
	var m metronome
	hat := make([]float32, 5760)
	hat[0], hat[3000] = 1, 1
	kit := drumKit{hat: hat}
	var out [3001]float32
	m.mixRock(out[:], nil, 240, 1, &kit, Rock16)
	if out[3000] != float32(.009)+float32(.009)*.65 {
		t.Fatal(out[3000])
	}
}

func TestPatternChangeBetweenBeats(t *testing.T) {
	// Switching from shuffle halfway through a beat must keep its late hat.
	// The first sixteenth should arrive one quarter beat into beat two.
	kit := drumKit{hat: []float32{1}}
	var m metronome
	var out [36000]float32
	m.mixRock(out[:12000], nil, 120, 1, &kit, Shuffle)
	m.mixRock(out[12000:], nil, 120, 1, &kit, Rock16)
	var hits []int
	for i, x := range out {
		if x != 0 {
			hits = append(hits, i)
		}
	}
	if !slices.Equal(hits, []int{0, 16000, 24000, 30000}) {
		t.Fatal(hits)
	}
}
