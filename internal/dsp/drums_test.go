package dsp

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func testDrum(samples ...float32) drumInstrument {
	var drum drumInstrument
	for i := range drum {
		drum[i].accent, drum[i].light, drum[i].ghost = samples, samples, samples
	}
	return drum
}

func TestRockClock(t *testing.T) {
	for _, bpm := range []int{40, 137, 240} {
		var m metronome
		kit := drumKit{kick: testDrum(1), snare: testDrum(1), hat: testDrum(1)}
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
						want *= lightHit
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
	kit := drumKit{kick: testDrum(kick...), hat: testDrum(1)}
	var left, right [9001]float32
	m.mixRock(left[:6000], right[:6000], 120, 1, &kit, Rock8)
	m.mixRock(left[6000:], right[6000:], 240, .5, &kit, Rock8)
	if left != right || left[8999] != kickLevel || left[9000] != float32(hatLevel)*.5*lightHit {
		t.Fatal(left[8999:], right[8999:])
	}
}

func TestDrumPatterns(t *testing.T) {
	kit := drumKit{kick: testDrum(1), snare: testDrum(1), hat: testDrum(1)}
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
	kit := drumKit{hat: testDrum(hat...)}
	var out [3001]float32
	m.mixRock(out[:], nil, 240, 1, &kit, Rock16)
	if out[3000] != float32(hatLevel)+float32(hatLevel)*lightHit {
		t.Fatal(out[3000])
	}
}

func TestPatternChangeBetweenBeats(t *testing.T) {
	// Switching from shuffle halfway through a beat must keep its late hat.
	// The first sixteenth should arrive one quarter beat into beat two.
	kit := drumKit{hat: testDrum(1)}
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
// and more body for the same peak than the reference hits.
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
		{"kick", drumSample("kick", 24000), drumKits[KitRock].kick[0].accent, 12, 1.5},
		{"snare", drumSample("snare", 24000), drumKits[KitRock].snare[0].accent, 6, 3},
		{"hat", drumSample("hat", 6000), drumKits[KitRock].hat[0].accent, 0, 1},
	} {
		refPresence, refBody := presence(tc.raw), body(tc.raw)
		if tc.name == "snare" {
			// Compare against the original Big Rusty measurements so
			// changing the recording doesn't move the output targets.
			refPresence, refBody = -10.66, -6.99
		}
		lift := presence(tc.voiced) - refPresence
		gain := body(tc.voiced) - refBody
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
	for kit := range KitCount {
		for pattern := range PatternCount {
			for _, bpm := range []int{120, 186, 187, 199, 201, 202, 205, 209, 210, 212, 220, 224, 225, 229, 236, 237, MaxBPM} {
				var m Mono
				m.SetMuted(false)
				m.SetRhythmGains(0, MaxGainDB)
				m.SetDrumKit(bpm, pattern, kit, false)
				var block [256]float32
				var peak float64
				// Three bars cycle the tunings. Include the next downbeat
				// to catch tails that overlap the first variation again.
				frames := 13 * beatUnits / bpm
				for pos := 0; pos < frames; pos += len(block) {
					if !m.Process(block[:], nil) {
						t.Fatal("processing failed")
					}
					for _, x := range block {
						peak = max(peak, math.Abs(float64(x)))
					}
				}
				if got := m.RhythmPosition(); got.Pattern != pattern || got.Kit != kit || got.Bar != 4 {
					t.Fatalf("kit %d pattern %d at %d BPM: %+v", kit, pattern, bpm, got)
				}
				// Leave at least 1 dB of sample headroom on the solo kit.
				if !(peak > 0 && peak < math.Pow(10, -1.0/20)) {
					t.Fatalf("kit %d pattern %d at %d BPM: peak %g", kit, pattern, bpm, peak)
				}
			}
		}
	}
}

// A kick just before the latch can ring into a simultaneous kick and
// snare from a different grid, even when both patterns pass in isolation.
func TestDrumChangeHeadroom(t *testing.T) {
	for _, tc := range []struct {
		from, to       DrumPattern
		oldKit, newKit DrumKit
		bpm, beats     int
	}{
		{HardRock, FourFloor, KitRock, KitWarm, 240, 5},
		{Gallop, FourFloor, KitDeep, KitRock, 237, 7},
		{HalfShuffle, FourFloor, KitDeep, KitRock, 236, 7},
		{Punk, OneDrop, KitWarm, KitWarm, 202, 6},
	} {
		var m metronome
		gain := drumLevel * coefficients[MaxGainDB-MinGainDB]
		before := make([]float32, (tc.beats*beatUnits+tc.bpm-1)/tc.bpm)
		m.mixRock(before, nil, tc.bpm, gain, &drumKits[tc.oldKit], tc.from)
		after := make([]float32, beatUnits/tc.bpm)
		m.mixRock(after, nil, tc.bpm, gain, &drumKits[tc.newKit], tc.to)
		peak := max(slices.Max(after), -slices.Min(after))
		if m.limited || !(peak > 0 && float64(peak) < math.Pow(10, -1.0/20)) {
			t.Errorf("%+v: peak %g, limited %v", tc, peak, m.limited)
		}
	}
}

func TestDrumGrid(t *testing.T) {
	// Use individual impulses to check the clock, rests and dynamics independently.
	for _, tc := range []struct {
		pattern DrumPattern
		kit     drumKit
		level   float32
		hits    map[int]float32
	}{
		{HalfTime, drumKit{snare: testDrum(1)}, snareLevel, map[int]float32{48000: 1}},
		{HardRock, drumKit{kick: testDrum(1)}, kickLevel, map[int]float32{0: 1, 18000: .65, 36000: 1, 48000: 1, 60000: 1, 84000: .65}},
		{Gallop, drumKit{kick: testDrum(1)}, kickLevel, map[int]float32{0: 1, 12000: .65, 18000: .65, 36000: .65, 48000: 1, 60000: .65, 66000: .65, 84000: .65}},
		{OneDrop, drumKit{kick: testDrum(1)}, kickLevel, map[int]float32{48000: 1}},
		{OneDrop, drumKit{snare: testDrum(1)}, snareLevel, map[int]float32{48000: .65}},
		{HalfShuffle, drumKit{snare: testDrum(1)}, snareLevel, map[int]float32{8000: .3, 32000: .3, 48000: 1, 80000: .3}},
		{Funk16, drumKit{snare: testDrum(1)}, snareLevel, map[int]float32{18000: .3, 24000: 1, 42000: .3, 60000: .3, 72000: 1}},
		{Blues12, drumKit{hat: testDrum(1)}, hatLevel, map[int]float32{0: 1, 8000: .3, 16000: .65, 24000: 1, 32000: .3, 40000: .65, 48000: 1, 56000: .3, 64000: .65, 72000: 1, 80000: .3, 88000: .65}},
	} {
		var m metronome
		out := make([]float32, 96000)
		m.mixRock(out, nil, 120, 1, &tc.kit, tc.pattern)
		for i, sample := range out {
			if want := tc.hits[i] * (tc.pattern.trim() * tc.level); sample != want {
				t.Fatalf("pattern %d frame %d: %g want %g", tc.pattern, i, sample, want)
			}
		}
	}
	seen := map[DrumGrid]bool{}
	for p := range PatternCount {
		grid := p.Grid()
		n := len(grid.Hat)
		if seen[grid] || n != 12 && n != 16 || len(grid.Snare) != n || len(grid.Kick) != n {
			t.Fatalf("pattern %d: %+v", p, grid)
		}
		for _, mark := range grid.Kick + grid.Snare + grid.Hat {
			if !strings.ContainsRune(".Xxg", mark) {
				t.Fatalf("pattern %d: unknown stroke %q", p, mark)
			}
		}
		seen[grid] = true
	}
}

// The triplet hat plays X g x and returns to its first variation.
func TestDrumStrokeSelection(t *testing.T) {
	var hat drumInstrument
	hat[0].accent = []float32{1}
	hat[1].ghost = []float32{.5}
	hat[2].light = []float32{.25}
	var m metronome
	var out [24001]float32
	m.mixRock(out[:], nil, 120, 1, &drumKit{hat: hat}, Blues12)
	level := float32(.85 * hatLevel)
	for i, want := range []float32{level, level * .3 * .5, level * lightHit * .25, level} {
		if got := out[i*8000]; got != want {
			t.Fatalf("triplet stroke %d: got %g want %g", i, got, want)
		}
	}
}

func TestDrumKitChange(t *testing.T) {
	var m, ref Mono
	for _, mono := range []*Mono{&m, &ref} {
		mono.SetMuted(false)
		mono.SetDrums(240, Rock16, false)
	}
	render := func(n int, change bool) {
		t.Helper()
		got, want := make([]float32, n), make([]float32, n)
		m.Process(got, nil)
		ref.Process(want, nil)
		if slices.Equal(got, want) == change {
			t.Fatalf("change %v at %+v", change, m.RhythmPosition())
		}
	}
	render(3000, false)
	m.SetDrumKit(240, Blues12, KitDeep, true)
	render(9000, false)
	if pos := m.RhythmPosition(); pos != (RhythmPosition{Bar: 1, Beat: 1, Step: 3, Pattern: Rock16, Kit: KitRock}) {
		t.Fatal("edit took effect before beat two", pos)
	}
	render(4001, true)
	if pos := m.RhythmPosition(); pos != (RhythmPosition{Bar: 1, Beat: 2, Step: 1, Pattern: Blues12, Kit: KitDeep}) {
		t.Fatal("lost beat or subdivision", pos)
	}
	m.SetMuted(true)
	if pos := m.RhythmPosition(); pos != (RhythmPosition{}) {
		t.Fatal("stale playhead", pos)
	}
}

func TestDrumKitTailsAndSplits(t *testing.T) {
	// The last sixteenth of beat one rings into a new kit on beat two.
	hat := make([]float32, 5760)
	hat[3001] = 1
	for _, db := range []int{0, MaxGainDB} {
		var m metronome
		var out [18001]float32
		gain := drumLevel * coefficients[db-MinGainDB]
		m.mixRock(out[:12000], nil, 240, gain, &drumKit{hat: testDrum(hat...)}, Rock16)
		m.mixRock(out[12000:], nil, 240, gain, &drumKit{hat: testDrum(1)}, Rock8)
		// Only the incoming downbeat above +9 dB needs extra headroom.
		want := drumLevel * coefficients[min(db, 9)-MinGainDB] * hatLevel
		light := gain * hatLevel * lightHit
		if out[12000] != want || out[12001] != light || out[18000] != light {
			t.Fatalf("%d dB: downbeat %g, old tail %g, next hat %g", db, out[12000], out[12001], out[18000])
		}
	}
	render := func(size int) []float32 {
		var mono Mono
		mono.SetMuted(false)
		buf := make([]float32, 220000)
		start := 0
		for _, part := range []struct {
			end, bpm int
			pattern  DrumPattern
			kit      DrumKit
		}{
			{4101, 137, Train, KitRock},
			{20480, 240, Funk16, KitDry},
			{32001, 173, JazzSwing, KitWarm},
			{54170, 195, Heavy, KitDeep},
			{110000, 240, Pocket, KitBright},
			{135000, 240, HardRock, KitRock},
			{160000, 240, Gallop, KitDry},
			{195000, 240, OneDrop, KitWarm},
			{len(buf), 240, HalfShuffle, KitDeep},
		} {
			mono.SetDrumKit(part.bpm, part.pattern, part.kit, false)
			for j := start; j < part.end; j += size {
				mono.Process(buf[j:min(j+size, part.end)], nil)
			}
			start = part.end
		}
		return buf
	}
	if !slices.Equal(render(1), render(257)) {
		t.Fatal("split changed kit or timing")
	}
}

func TestDrumKitSamples(t *testing.T) {
	for id, kit := range drumKits {
		for i, drum := range []*drumInstrument{&kit.kick, &kit.snare, &kit.hat} {
			limit := 24000
			if i == 2 {
				limit = 5760
			}
			for j, hit := range drum {
				if len(hit.ghost) >= len(hit.light) || len(hit.light) >= len(hit.accent) {
					t.Fatalf("kit %d voice %d variation %d: softer hits must decay sooner", id, i, j)
				}
				for k, samples := range [][]float32{hit.accent, hit.light, hit.ghost} {
					if len(samples) == 0 || len(samples) > limit || samples[len(samples)-1] != 0 {
						t.Fatalf("kit %d voice %d variation %d layer %d: length %d or abrupt end", id, i, j, k, len(samples))
					}
					var peak float32
					for _, v := range samples {
						peak = max(peak, v, -v)
					}
					if peak != 1 {
						t.Fatalf("kit %d voice %d variation %d layer %d: peak %g", id, i, j, k, peak)
					}
				}
			}
		}
		for _, prev := range drumKits[:id] {
			if slices.Equal(kit.kick[0].accent, prev.kick[0].accent) ||
				slices.Equal(kit.snare[0].accent, prev.snare[0].accent) ||
				slices.Equal(kit.hat[0].accent, prev.hat[0].accent) {
				t.Fatalf("duplicate voicing in kits %d and %d", id, prev.id)
			}
		}
	}
}

func TestDrumKitAllocation(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	m.SetDrumKit(MaxBPM, Train, KitDeep, false)
	var block [512]float32
	if n := testing.AllocsPerRun(1000, func() { m.Process(block[:], nil) }); n != 0 {
		t.Fatal(n)
	}
}

// At 60 BPM even the longest tail ends before the next eighth. Isolate
// each instrument so a changing hat cannot hide a repeating kick or snare.
func TestDrumRepeatedHits(t *testing.T) {
	for id, kit := range drumKits {
		for _, tc := range []struct {
			kit   drumKit
			start int
		}{
			{drumKit{kick: kit.kick}, 0},
			{drumKit{snare: kit.snare}, 48000},
			{drumKit{hat: kit.hat}, 24000},
		} {
			var m metronome
			out := make([]float32, 4*48000)
			m.mixRock(out, nil, 60, 1, &tc.kit, Rock8)
			a := out[tc.start : tc.start+2400]
			b := out[tc.start+96000 : tc.start+96000+2400]
			if slices.Equal(a, b) {
				t.Errorf("kit %d: identical attacks at %d and %d", id, tc.start, tc.start+96000)
			}
		}
	}
}

// Reserve space for transient detail. Allow less than 5 ms within
// 0.26 dB of peak in the first 50 ms of a kick or snare accent.
func TestDrumAttack(t *testing.T) {
	for id, kit := range drumKits {
		for i, drum := range []*drumInstrument{&kit.kick, &kit.snare} {
			for j, hit := range drum {
				nearPeak := 0
				for _, v := range hit.accent[:2400] {
					if math.Abs(float64(v)) > .97 {
						nearPeak++
					}
				}
				if nearPeak >= 240 {
					t.Errorf("kit %d drum %d variation %d: %d samples near peak", id, i, j, nearPeak)
				}
			}
		}
	}
}

// Keep the snare body below the old rimshot's pitch. Measure the first
// 40 ms in 25 Hz bins and check for a short release.
func TestRockSnare(t *testing.T) {
	energy := func(samples []float32) float64 {
		var sum float64
		for _, v := range samples {
			sum += float64(v) * float64(v)
		}
		return sum
	}
	for i, hit := range drumKits[KitRock].snare {
		attack := hit.accent[:1920]
		total := energy(attack)
		component := func(hz int) float64 {
			var re, im float64
			for j, v := range attack {
				s, c := math.Sincos(2 * math.Pi * float64(hz*j) / 48000)
				re += float64(v) * c
				im += float64(v) * s
			}
			return 2 * (re*re + im*im) / float64(len(attack))
		}
		var body, rim float64
		for hz := 125; hz <= 175; hz += 25 {
			body += component(hz)
		}
		for hz := 800; hz <= 1000; hz += 25 {
			rim = max(rim, component(hz))
		}
		tail := energy(hit.accent[7680:9600]) // 160–200 ms
		t.Logf("variation %d: body %.1f%%, rim %.1f%%, tail %.1f dB", i, 100*body/total, 100*rim/total, 10*math.Log10(tail/total))
		// At least a quarter in the low body band, no dominant rim
		// tone (under 3% per bin), and at least 18 dB of decay.
		if !(total > 0 && body >= .25*total && rim < .03*total && tail <= math.Pow(10, -1.8)*total) {
			t.Errorf("variation %d: weak low body, prominent rim or long decay", i)
		}
	}
}
