package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestClickLevels(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	for _, db := range []int{-18, 0, MaxGainDB} {
		for _, countIn := range []bool{false, true} {
			m.SetMetronome(0)
			if countIn {
				m.SetRhythmGains(-30, db)
				m.SetDrums(240, Rock8, true)
			} else {
				m.SetRhythmGains(db, -30)
				m.SetMetronome(240)
			}
			for i, base := range []float64{.032, .020, .020, .020} {
				var beat [12000]float32
				m.Process(beat[:], nil)
				want := base * math.Pow(10, float64(db)/20)
				if countIn {
					want *= drumLevel * kickLevel / clickPeak
				} else {
					want *= 6
				}
				if math.Abs(float64(beat[0])-want) > 1e-7 || beat[0] >= 1 {
					t.Fatalf("gain %d, count-in %t, beat %d: got %g, want %g", db, countIn, i+1, beat[0], want)
				}
			}
		}
	}
}

func TestClickClock(t *testing.T) {
	for _, bpm := range []int{40, 120, 137, 240} {
		var m Mono
		m.SetMuted(false)
		m.SetMetronome(bpm)
		var block [512]float32
		beats := 9
		if bpm == 137 {
			beats = 1024
		}
		next, beat := 0, 0
		for start := 0; beat < beats; start += len(block) {
			m.Process(block[:], nil)
			for i, x := range block {
				pos := start + i
				if pos == next {
					want := clicks[1][0]
					if beat%4 == 0 {
						want = clicks[0][0]
					}
					if x != want || m.ClickBeat() != beat%4+1 {
						t.Fatalf("%d BPM beat %d at %d: %g, displayed %d/4", bpm, beat, pos, x, m.ClickBeat())
					}
					beat++
					next = int((int64(beat)*beatUnits + int64(bpm) - 1) / int64(bpm))
				} else if x == clicks[0][0] || x == clicks[1][0] {
					t.Fatal("extra beat", pos)
				}
			}
		}
	}
}

func TestClickSplitAndTempo(t *testing.T) {
	render := func(size int) []float32 {
		var m Mono
		m.SetMuted(false)
		dst := make([]float32, 50000)
		for _, part := range []struct{ bpm, start, end int }{{120, 0, 12000}, {240, 12000, len(dst)}} {
			m.SetMetronome(part.bpm)
			for i := part.start; i < part.end; i += size {
				m.Process(dst[i:min(i+size, part.end)], nil)
			}
		}
		return dst
	}
	ref := render(512)
	for _, n := range []int{1, 17, 256, 511} {
		if !slices.Equal(ref, render(n)) {
			t.Fatal(n)
		}
	}
	for i, v := range ref {
		var want float32
		for beat, start := range []int{0, 18000, 30000, 42000} {
			if j := i - start; j >= 0 && j < len(clicks[0]) {
				want = clicks[min(1, beat)][j]
			}
		}
		if v != want {
			t.Fatal(i, v, want)
		}
	}
}

func TestClickMix(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	var out [256]float32
	for _, db := range []int{-20, 0, 12} {
		m.SetGains(12, db)
		m.SetMetronome(0)
		m.SetMetronome(120)
		m.Process(out[:], nil)
		if out[0] != clicks[0][0] {
			t.Fatal("guitar gain changed click", db, out[0])
		}
	}
	m.SetGains(0, 0)
	m.SetMetronome(0)
	m.SetMetronome(120)
	in := []float32{.99, 1, -1, 1.1, -1.1}
	m.Process(out[:], in)
	if out[0] >= 1 || out[0] <= .99 || !slices.Equal(out[1:5], in[1:]) {
		t.Fatal(out[:5])
	}
	m.SetMetronome(0)
	in = tone(256)
	m.Process(out[:], in)
	if !slices.Equal(out[:], in) {
		t.Fatal("off changed guitar")
	}
}
func clickLoop() func() {
	var m Mono
	m.SetMuted(false)
	m.SetMetronome(137)
	var out [256]float32
	in := tone(256)
	return func() { m.Process(out[:], in) }
}
func TestClickAllocation(t *testing.T) {
	if n := testing.AllocsPerRun(1000, clickLoop()); n != 0 {
		t.Fatal(n)
	}
}
func BenchmarkClick(b *testing.B) {
	run := clickLoop()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}

func TestClickGain(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	m.SetRhythmGains(-20, 0)
	m.SetMetronome(120)
	var out [clickSamples]float32
	m.Process(out[:80], nil)
	m.SetGainTarget(0, -20)
	m.SetRhythmGains(20, 0) // Clamped, and deferred until beat two.
	m.Process(out[80:], nil)
	for i, v := range clicks[0] {
		if out[i] != v*.1 {
			t.Fatal("split burst", i, out[i])
		}
	}
	for range 24000/len(out) - 1 {
		m.Process(out[:], nil)
	}
	var guitar [clickSamples]float32
	guitar[0] = .5
	m.Process(out[:], guitar[:])
	if want := float32(.05) + clicks[1][0]*coefficients[MaxGainDB-MinGainDB]; math.Abs(float64(out[0]-want)) > 1e-6 {
		t.Fatal("independent mix", out[0], want)
	}
	m.SetRhythmGains(-100, 0)
	m.SetMetronome(0)
	m.SetMetronome(120)
	m.Process(out[:], nil)
	if out[0] != clicks[0][0]*coefficients[0] {
		t.Fatal("minimum", out[0])
	}
}

func TestClickRestart(t *testing.T) {
	var m Mono
	var out [17]float32
	m.SetMuted(false)
	for _, stop := range []func(){
		func() { m.SetMuted(true); m.SetMuted(false) },
		func() { m.ToggleTuner(); m.ToggleTuner() },
		func() { m.SetMetronome(0) },
	} {
		m.SetMetronome(137)
		m.Process(out[:], nil)
		stop()
		m.Process(out[:], nil)
		if out != [17]float32{} || m.ClickBeat() != 0 {
			t.Fatal("restarted without request", out)
		}
		m.SetMetronome(137)
		m.Process(out[:], nil)
		stop()
		m.SetMetronome(137)
		m.Process(out[:], nil)
		if !slices.Equal(out[:], clicks[0][:17]) {
			t.Fatal("not a downbeat", out)
		}
		m.SetMetronome(0)
	}
}

func TestRhythmHandoffMuteAndProbe(t *testing.T) {
	var live, probe, next Mono
	live.SetMuted(false)
	live.SetDrums(173, Shuffle, true)
	var block [128]float32
	live.Process(block[:], nil)
	probe.ProbeRhythm(&live.Controls)
	probe.SetMuted(false)
	probe.Process(block[:], nil)
	if probe.ClickBeat() != 1 || probe.CountingIn() || !live.CountingIn() || live.click.phase != len(block)*173 {
		t.Fatal("probe should run the full pattern without advancing live history")
	}
	next.SetMuted(false)
	next.SetMuted(true)
	next.ContinueRhythm(&live)
	if !next.Muted() {
		t.Fatal("handoff undid mute")
	}
	next.SetMuted(false)
	next.Process(block[:], nil)
	if next.ClickBeat() != 0 || block != [128]float32{} {
		t.Fatal("rhythm restarted after mute")
	}
	live.SetDrums(173, Shuffle, false)
	live.Process(block[:], nil)
	if allocs := testing.AllocsPerRun(100, func() {
		next.playback.Store(audible)
		next.ContinueRhythm(&live)
	}); allocs != 0 || next.ClickBeat() != live.ClickBeat() {
		t.Fatal(allocs)
	}
}

// Measure a full 120 BPM bar without guitar. Keep the click audible between
// its peak and decay, keep the voiced kit at or above -16.5 dBFS RMS, and leave
// headroom even with the drum level at maximum.
func TestRhythmBarLevels(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pattern DrumPattern
		count   bool
		minRMS  float64
	}{
		{"click", PatternCount, false, .01},
		{"count-in", Rock8, true, .025},
		{"rock", Rock8, false, .15},
		{"heavy", Heavy, false, .15},
		{"sixteenths", Rock16, false, .15},
		{"shuffle", Shuffle, false, .15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m Mono
			m.SetMuted(false)
			m.SetRhythmGains(3, MaxGainDB)
			if tc.pattern == PatternCount {
				m.SetMetronome(120)
			} else {
				m.SetDrums(120, tc.pattern, tc.count)
			}
			var sum, peak float64
			var block [256]float32
			for range 96000 / len(block) {
				m.Process(block[:], nil)
				for _, x := range block {
					sum += float64(x) * float64(x)
					peak = max(peak, math.Abs(float64(x)))
				}
			}
			rms := math.Sqrt(sum / 96000)
			t.Logf("RMS %.2f dBFS, peak %.2f dBFS", 20*math.Log10(rms), 20*math.Log10(peak))
			if !(rms >= tc.minRMS && peak < .8) {
				t.Fatalf("RMS %g, peak %g", rms, peak)
			}
		})
	}
}

func TestRenderedBar(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	m.SetMetronome(240)
	block := make([]float32, 48001)
	m.Process(block, nil)
	if bar, beat := m.ClickPosition(); bar != 2 || beat != 1 {
		t.Fatal(bar, beat)
	}
	m.SetDrums(240, Rock8, true)
	m.Process(block[:1], nil)
	if bar, beat := m.ClickPosition(); bar != 0 || beat != 1 {
		t.Fatal(bar, beat)
	}
	m.Process(block[1:], nil)
	if bar, beat := m.ClickPosition(); bar != 1 || beat != 1 {
		t.Fatal(bar, beat)
	}
	m.SetMetronome(0)
	if bar, beat := m.ClickPosition(); bar != 0 || beat != 0 {
		t.Fatal(bar, beat)
	}
}
