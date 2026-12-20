package dsp

import (
	"math"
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
					want = hatLevel
					switch step % 4 {
					case 0:
						want += kickLevel
					case 2:
						want += snareLevel
					default:
						want *= offbeatHats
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
	if left != right || left[8999] != kickLevel || left[9000] != float32(hatLevel)*.5*offbeatHats {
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
		if !slices.Equal(hits, want) || (out[12000] > kickLevel) != (pattern == Heavy) {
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
	if out[3000] != float32(hatLevel)+float32(hatLevel)*offbeatHats {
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

// The voiced kick and snare must carry more of their energy above 1.5 kHz
// and more body for the same peak than the raw recordings.
func TestDrumVoicing(t *testing.T) {
	presence := func(x []float32) float64 {
		var b bank
		if err := b.add(Band{Kind: "low_cut", Hz: 1500, Q: math.Sqrt(.5), Enabled: true}); err != nil {
			t.Fatal(err)
		}
		var high, all float64
		for _, v := range x {
			h := b.tick(float64(v))
			high += h * h
			all += float64(v) * float64(v)
		}
		return 10 * math.Log10(high/all)
	}
	// RMS of the first 50 ms relative to the peak.
	body := func(x []float32) float64 {
		var sum, peak float64
		for i, v := range x {
			peak = max(peak, math.Abs(float64(v)))
			if i < 2400 {
				sum += float64(v) * float64(v)
			}
		}
		return 10*math.Log10(sum/2400) - 20*math.Log10(peak)
	}
	for _, tc := range []struct {
		name          string
		raw, voiced   []float32
		lift, minBody float64
	}{
		{"kick", drumSample("kick", 24000), rockKit.kick, 12, 1.5},
		{"snare", drumSample("snare", 24000), rockKit.snare, 6, 3},
		{"hat", drumSample("hat", 6000), rockKit.hat, 0, 1},
	} {
		lift := presence(tc.voiced) - presence(tc.raw)
		gain := body(tc.voiced) - body(tc.raw)
		t.Logf("%s: presence %+.1f dB, body %+.1f dB", tc.name, lift, gain)
		peak := slices.Max(tc.voiced)
		if -slices.Min(tc.voiced) > peak {
			peak = -slices.Min(tc.voiced)
		}
		if len(tc.voiced) != len(tc.raw) || peak != 1 || tc.voiced[len(tc.voiced)-1] != 0 || lift < tc.lift || gain < tc.minBody {
			t.Fatalf("%s: length %d/%d, peak %g, presence %+.1f dB, body %+.1f dB", tc.name, len(tc.voiced), len(tc.raw), peak, lift, gain)
		}
	}
}

// Heavy kicks can overlap more strongly below the fastest tempo.
// Include the peak regions found by sweeping 40–240 BPM at maximum gain.
func TestDrumOverlapHeadroom(t *testing.T) {
	for pattern := Rock8; pattern < PatternCount; pattern++ {
		for _, bpm := range []int{186, 187, 205, 212, 224, MaxBPM} {
			var m Mono
			m.SetMuted(false)
			m.SetRhythmGains(0, MaxGainDB)
			m.SetDrums(bpm, pattern, false)
			var block [256]float32
			var peak float64
			for pos := 0; pos < 5*beatUnits/bpm; pos += len(block) {
				if !m.Process(block[:], nil) {
					t.Fatal("processing failed")
				}
				for _, x := range block {
					peak = max(peak, math.Abs(float64(x)))
				}
			}
			// Leave at least 1 dB of sample headroom on the solo kit.
			if !(peak > 0 && peak < math.Pow(10, -1.0/20)) {
				t.Fatalf("pattern %d at %d BPM: peak %g", pattern, bpm, peak)
			}
		}
	}
}
