package dsp

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

// Exercise both independent peaks and a shared period. Require a clear
// attack improvement over the unprimed Cmaj7, F and E7. Measure sustained
// notes separately after one second of warmup.
func TestToneDownAcquisition(t *testing.T) {
	for _, tc := range []struct {
		name            string
		notes           []int
		shift, stagger  int
		attack, sustain float64
	}{
		{"Cmaj7", []int{48, 52, 55, 59, 64}, -2, 0, 6, 4},
		{"F", []int{41, 48, 53, 57, 60, 65}, -2, 480, 18, 5.8},
		{"E7", []int{40, 47, 50, 56, 59, 64}, -2, 480, 17, 5},
		{"E7-together", []int{40, 47, 50, 56, 59, 64}, -2, 0, 10, 3.6},
		{"D7", []int{50, 57, 60, 66}, -1, 480, 10, 3},
		{"E", []int{40, 47, 52, 56, 59, 64}, -2, 480, 17, 5.2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := voicingSignal(tc.notes, 144000, tc.stagger)
			s := (Pitch{tc.shift, 1}).prepare()
			if !s.process(x) {
				t.Fatal("nonfinite")
			}
			attack := voicingResidual(x[:12000], tc.notes, tc.shift)
			next := voicingResidual(x[12000:24000], tc.notes, tc.shift)
			sustain := voicingResidual(x[48000:], tc.notes, tc.shift)
			t.Logf("residual %.3f / %.3f / %.3f%%", attack, next, sustain)
			if !(attack <= tc.attack && next <= 4 && sustain <= tc.sustain) {
				t.Error("unstable chord")
			}
		})
	}
}

// These tones have the same apparent frequency after decimation by 16.
// Only the upper one should earn a second voice, and only after settling.
func TestToneDownFoldedPeak(t *testing.T) {
	const low = 225 * peakSpacing
	const high = peakRate - low
	for _, hz := range []float64{low, high} {
		s := (Pitch{-2, 1}).prepare()
		for i := range s.history {
			v := .1 * math.Sin(2*math.Pi*32*peakSpacing*float64(i)/48000)
			v += .05 * math.Sin(2*math.Pi*hz*float64(i)/48000)
			s.history[i] = float32(v)
		}
		s.onset.frames = peakWindow
		s.trackPeaks(0, false)
		c := &s.onset.chord
		if c.count != 2 || c.matchPeak(low) < 0 || c.matchPeak(high) >= 0 {
			t.Fatal("unexpected initial peaks", hz)
		}
		c.age = peakWindow
		for range 2 {
			s.onset.frames = peakWindow
			s.trackPeaks(0, false)
		}
		want := 2
		if hz == high {
			want++
		}
		if c.count != want || c.matchPeak(hz) < 0 || c.release != 0 {
			t.Fatal("incorrect or duplicate upper partial", hz, c.count)
		}
	}
}

// Known phases at the old read head distinguish the folded difference
// spectrum from the conjugated sum used to initialize low notes.
func TestToneDownUpperPhase(t *testing.T) {
	s := (Pitch{-2, 1}).prepare()
	s.old = 437.25
	c := &s.onset.chord
	const first = chordPartials - 3
	c.count = first
	tones := []struct {
		bin   int
		phase float64
	}{{174, .3}, {201, -1.2}, {235, 2.1}}
	for j, tone := range tones {
		c.bins[j].hz = float64(tone.bin) * peakSpacing
		omega := 2 * math.Pi * (peakRate - c.bins[j].hz) / 48000
		for i := range s.history {
			s.history[(-i)&pitchMask] += float32(.1 * math.Cos(tone.phase-omega*float64(i)))
		}
	}
	c.start(s.drift)
	c.age = peakWindow
	s.onset.frames = peakWindow
	s.trackPeaks(0, false)
	if c.count != chordPartials || !c.primedUpper {
		t.Fatal("expected three upper partials at capacity")
	}
	for i, tone := range tones {
		hz := peakRate - float64(tone.bin)*peakSpacing
		omega := 2 * math.Pi * hz / 48000
		// Response of the two groups of eight, including the difference.
		gain := math.Pow(math.Sin(4*omega), 2) / (8 * math.Sin(omega/2))
		want := complex(.1*gain, 0) * rotation(tone.phase-omega*s.old)
		got := c.voices[first+i].value
		if !(peakPower(got-want) < 1e-12) {
			t.Errorf("%.1f Hz got %v want %v", hz, got, want)
		}
	}
}

// Keep the pre-regression sustain limits for chords whose upper partials
// can fold into the low-frequency analysis. Each limit is rounded up to
// the next hundredth of a percentage point.
func TestToneDownUpperPartials(t *testing.T) {
	for _, tc := range []struct {
		name           string
		notes          []int
		shift, stagger int
		limit          float64
	}{
		{"C", []int{48, 52, 55, 60, 64}, -2, 0, 3.23},
		{"G", []int{43, 47, 50, 55, 59, 67}, -2, 0, 2.67},
		{"Em", []int{40, 47, 52, 55, 59, 64}, -2, 480, 2.57},
		{"Cmaj7", []int{48, 52, 55, 59, 64}, -2, 480, 2.93},
		{"B7", []int{47, 51, 57, 59, 66}, -1, 480, 2.94},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := voicingSignal(tc.notes, 144000, tc.stagger)
			if !(Pitch{tc.shift, 1}).prepare().process(x) {
				t.Fatal("nonfinite")
			}
			rest := voicingResidual(x[48000:], tc.notes, tc.shift)
			t.Logf("1–3 s residual %.4f%%", rest)
			if !(rest <= tc.limit) {
				t.Errorf("sustain exceeds %.2f%%", tc.limit)
			}
		})
	}
}

// Replay strums from the varied phase sweep. Each seed starts at the
// first string of that case, independent of test order. Some increases
// were under 0.01 percentage point, so check each interval separately.
func TestToneDownLateBass(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		notes                 []int
		spacing               int // milliseconds, positive for high to low
		hi, lo                uint64
		attack, next, sustain float64
	}{
		{"Gmaj7-18", []int{43, 47, 50, 55, 59, 66}, 18, 0x0bc7dd09f19dd488, 0x98f7160a05e066e9, 23.6, 1.9, 2.7},
		{"Gmaj7-18-normal-window", []int{43, 47, 50, 55, 59, 66}, 18, 0xd3d0d20d9a34e654, 0xcf2857e4e7734c2f, 34.5, 1.458, 1.465},
		{"Gmaj7-19", []int{43, 47, 50, 55, 59, 66}, 19, 0xf6b67b5a58d211a0, 0x940eb433f0f82f3b, 26.47, 1, 1.73},
		{"Gmaj7-20", []int{43, 47, 50, 55, 59, 66}, 20, 0xcb34c997a7f34c17, 0xee1038e0b166f5d1, 25.27, 1.5, 2.1},
		{"Dm7-20", []int{50, 57, 60, 65}, 20, 0xfe22f6cbbe39ca0d, 0xf733a1c640fa74ab, 14.90, .948, .818},
		{"C7-18", []int{48, 55, 58, 64, 67}, 18, 0xdd4fae0f3aa795c7, 0x4c2f8d8c69c176bd, 12.81, 4.4, 7.2},
		{"C7-19", []int{48, 55, 58, 64, 67}, 19, 0x59c5080f78be1446, 0xde0361ad31ee6494, 24.30, 3.21, 2.68},
		{"C7-20", []int{48, 55, 58, 64, 67}, 20, 0xa412acec1f8890b2, 0xfc69a5ea7b5a4328, 24.9, 1.947, 4.3},
		{"Aadd9-13", []int{45, 52, 57, 61, 59, 64}, -13, 0xb46d590666b5a0df, 0x915a4213715bad6b, 21.5, 5.7, 3.45},
		{"Bm7-16", []int{47, 54, 57, 62, 66}, 16, 0x5f3ab58f2b366e95, 0x0d747267285c35c5, 17.2, 2.2, 2.6},
		{"Esus4-20", []int{40, 47, 52, 57, 59, 64}, 20, 0x1e3f020b7bbbbb41, 0xb96cc2b9069bfe7b, 23.45, 1.475, 1.819},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := strumSignal(tc.notes, tc.spacing*48, rand.NewPCG(tc.hi, tc.lo), strumEnvelope{})
			whole := slices.Clone(x)
			if !(Pitch{-2, 1}).prepare().process(whole) {
				t.Fatal("nonfinite")
			}
			s := (Pitch{-2, 1}).prepare()
			for block := range slices.Chunk(x, 37) {
				if !s.process(block) {
					t.Fatal("nonfinite")
				}
			}
			if !slices.Equal(x, whole) {
				t.Fatal("strum changed with block size")
			}
			attack := voicingResidual(x[:12000], tc.notes, -2)
			next := voicingResidual(x[12000:24000], tc.notes, -2)
			sustain := voicingResidual(x[24000:], tc.notes, -2)
			t.Logf("residual %.4f / %.4f / %.4f%%", attack, next, sustain)
			if !(attack <= tc.attack && next <= tc.next && sustain <= tc.sustain) {
				t.Errorf("limits %.4f / %.4f / %.4f%%", tc.attack, tc.next, tc.sustain)
			}
		})
	}
}

type strumEnvelope struct {
	jitter, attack, spread               int
	decay, decayRange, slope, slopeRange float64
}

var variedStrum = strumEnvelope{72, 36, 181, .3, 1.7, .8, .6}

func strumSignal(notes []int, spacing int, seed *rand.PCG, env strumEnvelope) []float32 {
	rng := rand.New(seed)
	x := make([]float32, 48000)
	for k, note := range notes {
		onset := (len(notes) - 1 - k) * spacing
		if spacing < 0 {
			onset = -k * spacing
		}
		jitter, attack, decay, slope := 30, 96, 0., 1.
		if env.spread != 0 {
			jitter = env.jitter
			attack = env.attack + rng.IntN(env.spread)
			decay = env.decay + env.decayRange*rng.Float64()
			slope = env.slope + env.slopeRange*rng.Float64()
		}
		if onset > 0 {
			onset += rng.IntN(2*jitter+1) - jitter
		}
		amp := .025 + .05*rng.Float64()
		for h := 1; h <= 6; h++ {
			phase := rng.Float64() * math.Pi * 2
			step := 2 * math.Pi * noteHz(note) * float64(h) / 48000
			a := amp / math.Pow(float64(h), slope)
			factor := math.Exp(-decay / 48000)
			for i := range x[onset:] {
				x[onset+i] += float32(min(1., float64(i)/float64(attack)) * a * math.Sin(step*float64(i)+phase))
				a *= factor
			}
		}
	}
	return x
}

// Replay the 20 intervals that regressed in the 1,024-case sweep, plus
// two large attacks. An ID fixes the complete input, including the phase
// of each harmonic. Check the overlapping attack windows independently.
func TestToneDownGmaj7Strums(t *testing.T) {
	for _, tc := range []struct {
		id                          int
		attack, late, next, sustain float64 // zero skips that interval
	}{
		{21, 32, 8, 0, 0},
		{43, 0, 0, 0, 1.9},
		{64, 0, 0, 0, 2.3},
		{135, 0, 0, 0, 1.65},
		{140, 0, 0, 0, 2},
		{171, 0, 0, 0, 1.75},
		{188, 0, 0, 0, 2.6},
		{246, 0, 0, 2, 0},
		{248, 0, 0, 1.5, 0},
		{281, 0, 0, 0, 1.75},
		{375, 0, 0, 0, 1.98},
		{412, 0, 0, 2, 0},
		{469, 28, 7, 1.5, 0},
		{485, 39, 20, 0, 0},
		{517, 0, 0, 0, 2.96},
		{543, 0, 0, 0, 3.03},
		{556, 47, 40, 0, 0},
		{559, 30.3, 10, 2.8, 0},
		{578, 0, 0, 1.5, 0},
		{627, 51, 34, 0, 0},
		{735, 30.5, 7.6, 0, 0},
	} {
		t.Run(strconv.Itoa(tc.id), func(t *testing.T) {
			checkStrum(t, 1024, tc.id, 113, tc.attack, tc.late, tc.next, tc.sustain)
		})
	}
}

// The 46 increased intervals must beat their pre-fix residuals (rounded
// down to six decimals). Four initially rejected attacks must recover
// at least ten percentage points. Zero leaves a window unchecked.
func TestToneDownStrumRecovery(t *testing.T) {
	for _, tc := range []struct {
		sweep, id             int
		attack, next, sustain float64
	}{
		{1024, 113, 0, 0, 1.193722},
		{1024, 135, 0, 1.329053, 0},
		{1024, 136, 0, 0, 1.613299},
		{1024, 154, 0, 1.438580, 0},
		{1024, 188, 0, 1.181898, 0},
		{1024, 226, 39, 0, 0},
		{1024, 246, 0, 0, 2.866588},
		{1024, 281, 0, 1.031639, 0},
		{1024, 338, 0, 0, 1.945285},
		{1024, 444, 0, 0, 1.633982},
		{1024, 450, 0, 0.791308, 0},
		{1024, 517, 0, 1.629899, 0},
		{1024, 593, 0, 0, 2.803464},
		{1024, 619, 0, 0, 2.577175},
		{1024, 693, 47, 0, 0},
		{1024, 705, 0, 1.453320, 0},
		{1024, 730, 0, 0, 2.421564},
		{1024, 735, 0, 0, 6.193099},
		// The 2,048-input sweep uses a different seed and envelope.
		{2048, 21, 0, 1.421531, 0},
		{2048, 57, 0, 1.730034, 3.250522},
		{2048, 101, 0, 0.748983, 0},
		{2048, 168, 0, 0.848170, 0},
		{2048, 204, 0, 1.002469, 0},
		{2048, 225, 0, 3.369060, 0},
		{2048, 235, 0, 2.484347, 0},
		{2048, 247, 0, 0, 2.375400},
		{2048, 261, 0, 2.171963, 0},
		{2048, 300, 44, 0, 0},
		{2048, 317, 0, 0, 2.945848},
		{2048, 363, 0, 0, 2.110624},
		{2048, 478, 0, 1.178502, 0},
		{2048, 509, 0, 1.218691, 0},
		{2048, 543, 0, 2.152453, 0},
		{2048, 590, 0, 1.108005, 0},
		{2048, 601, 0, 0, 2.407816},
		{2048, 602, 0, 0, 2.963505},
		{2048, 670, 0, 1.620239, 0},
		{2048, 811, 0, 0.817372, 0},
		{2048, 827, 0, 1.236505, 0},
		{2048, 866, 0, 0, 1.746417},
		{2048, 892, 0, 1.858921, 0},
		{2048, 893, 0, 0, 1.770495},
		{2048, 975, 0, 1.531118, 0},
		{2048, 1090, 0, 0, 3.534316},
		{2048, 1124, 0, 0, 2.825372},
		{2048, 1439, 45, 0, 0},
		{2048, 1443, 0, 0, 4.830473},
		{2048, 1530, 0, 2.149584, 0},
		{2048, 1575, 0, 0, 5.638843},
	} {
		t.Run(strconv.Itoa(tc.sweep)+"/"+strconv.Itoa(tc.id), func(t *testing.T) {
			checkStrum(t, tc.sweep, tc.id, 79, tc.attack, 0, tc.next, tc.sustain)
		})
	}
}

func replayStrum(sweep, id int) ([]float32, []int) {
	notes := []int{43, 47, 50, 55, 59, 66}
	spacing := []int{864, 960}[id%2]
	var env strumEnvelope
	seed := rand.NewPCG(0xe49a570b5226fa43+uint64(id), 0xa53c921bc4602fdd)
	if sweep == 2048 {
		seed = rand.NewPCG(0x57adfdc26376ca17+uint64(id), 0x89e15b0f37f88e92)
		if id >= 1024 {
			env = strumEnvelope{93, 24, 241, .18, 2.1, .7, .8}
			spacing = []int{636, 792, 888, 984, 912, 1032, 744, 1068}[id%8]
			if id >= 1536 {
				// Only the low-to-high, full-step example is replayed
				// from this sweep's alternate voicings.
				notes = []int{43, 50, 54, 59, 62, 67}
				spacing = -spacing
			}
		}
	} else if id >= 512 {
		env = variedStrum
		spacing = []int{696, 816, 936, 1008}[id%4]
	}
	return strumSignal(notes, spacing, seed, env), notes
}

func checkStrum(t *testing.T, sweep, id, blockSize int, attack, late, next, sustain float64) {
	t.Helper()
	x, notes := replayStrum(sweep, id)
	s := (Pitch{-2, 1}).prepare()
	for block := range slices.Chunk(x, blockSize) {
		if !s.process(block) {
			t.Fatal("nonfinite")
		}
	}
	for _, window := range []struct {
		lo, hi int
		limit  float64
	}{
		{0, 12000, attack}, {6000, 12000, late}, {12000, 24000, next}, {24000, 48000, sustain},
	} {
		if window.limit == 0 {
			continue
		}
		if r := voicingResidual(x[window.lo:window.hi], notes, -2); !(r <= window.limit) {
			t.Errorf("%d–%d ms residual %.8f%% exceeds %.8f%%", window.lo/48, window.hi/48, r, window.limit)
		}
	}
}

func TestToneDownOverlappingPeaks(t *testing.T) {
	const low = 133 * peakSpacing
	const high = peakRate - low
	s := (Pitch{-2, 1}).prepare()
	c := &s.onset.chord
	for _, amp := range []float64{0, .04} {
		for i := range peakWindow {
			tau := 2 * math.Pi * float64(i) / 48000
			s.history[(-i)&pitchMask] = float32(.1*math.Cos(tau*low) + .1*math.Cos(tau*30*peakSpacing) + amp*math.Cos(tau*high))
		}
		p := s.peaks(peakWindow)
		if p.count != 2 {
			t.Fatalf("expected two apparent peaks, got %d", p.count)
		}
		*c = chordBank{count: p.count}
		c.bins[0].hz, c.bins[1].hz = p.hz[0], p.hz[1]
		c.start(s.drift)
		s.addUpperPeaks()
		s.addUpperPeaks()
		if amp == 0 && c.count != 2 {
			t.Fatal("invented an upper partial")
		}
		if amp != 0 && (c.count != 3 || c.matchPeak(low) < 0 || math.Abs(c.bins[2].hz-high) > .1) {
			t.Fatal("did not separate the overlapping partials", c.count, c.bins[2].hz)
		}
	}
}

func TestToneDownBracketedPeak(t *testing.T) {
	c := chordBank{count: 2}
	c.bins[0].hz, c.bins[1].hz = 603, 628
	c.start(.1)
	c.age = peakWindow
	c.bins[1].phase, c.bins[1].energy = .1, .5
	p := chordPeaks{count: 1}
	p.hz[0], p.power[0] = 617, .04
	c.refineStrum(&p)
	if c.bins[1].hz != 628 || c.bins[1].phase != 0 || c.bins[1].energy != 0 {
		t.Fatal("expected a deferred retune with a fresh error estimate")
	}
	c.age += peakGap
	changed := c
	changed.retune(.05)
	changed.jump(0)
	if changed.bins[1].pendingHz != 0 || changed.bins[1].hz != 628 {
		t.Fatal("retune survived interval change")
	}
	c.jump(0)
	if c.bins[1].hz != 619.75 || c.bins[1].pendingHz != 0 || c.lmsStep != c.adaptationStep() {
		t.Fatal("expected one retune after the settling interval")
	}
}

func TestToneDownProvisionalTracking(t *testing.T) {
	for _, tc := range []struct{ sweep, id, full int }{{1024, 226, 8960}, {2048, 300, 10496}} {
		input, _ := replayStrum(tc.sweep, tc.id)
		x := slices.Clone(input[:tc.full+downHop])
		want := slices.Clone(x)
		if !(Pitch{-2, 1}).prepare().process(want) {
			t.Fatal("nonfinite")
		}
		s := (Pitch{-2, 1}).prepare()
		c := &s.onset.chord
		const first = 21 * downHop
		if !s.process(x[:first+1]) || !c.provisional || c.advance <= 0 {
			t.Fatal("expected temporary correction", tc.id)
		}
		for _, reset := range []func(*chordBank){(*chordBank).stop, func(b *chordBank) { b.retune(.05) }} {
			b := *c
			reset(&b)
			if b.provisional || b.advance != 0 || b.unfold {
				t.Fatal("temporary phase survived reset")
			}
		}
		if !s.process(x[first+1:tc.full]) || !c.provisional {
			t.Fatal("lost temporary correction before full scan", tc.id)
		}
		before, history := *s, *s.history
		allocs := testing.AllocsPerRun(10, func() {
			*s, *s.history = before, history
			copy(x[tc.full:], input[tc.full:])
			if !s.process(x[tc.full:]) {
				t.Fatal("nonfinite")
			}
		})
		if allocs != 0 || c.provisional || c.advance != 0 || !c.unfold || !slices.Equal(x, want) {
			t.Fatal("full scan failed to replace temporary tracking", tc.id, allocs)
		}
	}
}

// A 150 Hz period match and a weak low peak are insufficient on their
// own. Only infer 110 Hz when the octave and fifth agree as well.
func TestToneDownInferredBass(t *testing.T) {
	const skip = 320
	p := chordPeaks{
		count: 5,
		hz:    [chordPartials]float64{92, 165, 220, 300, 450},
		power: [chordPartials]float64{.02, .2, .3, 1, .4},
	}
	c := chordBank{count: p.count}
	for i, hz := range p.hz[:p.count] {
		c.bins[i].hz = hz
	}
	c.voices[0].value = .01 - .02i
	c.start(.1)
	for i := range p.count {
		weak, before := p, c
		if i == 0 {
			weak.power[i] = .5 // never replace an established partial
		} else {
			weak.power[i] = .01
		}
		c.inferBass(&weak, skip)
		if c != before {
			t.Fatalf("changed tracking without evidence at %.1f Hz", p.hz[i])
		}
	}
	c.inferBass(&p, skip)
	if c.inferredBass != 1 || c.bins[0].hz != 110 || c.voices[0].value != .01-.02i ||
		c.count != p.count+1 || c.matchPeak(150) != p.count {
		t.Fatal("incorrect inferred partials")
	}
	c.refineWeak = true
	c.retune(.05)
	if c.inferredBass != 0 || c.refineWeak {
		t.Fatal("provisional match survived interval change")
	}
}

func TestToneDownStrumReacquisition(t *testing.T) {
	s := (Pitch{-2, 1}).prepare()
	c := &s.onset.chord
	// A full scan can still have energy from an earlier strum while
	// the most recent samples are silent. Never seed that old level.
	p := chordPeaks{count: 1}
	p.bin[0], p.hz[0] = 21, 21*peakSpacing
	s.scratch.x[21] = 1
	if fit, _ := s.primePeaks(&p, peakWindow, true); fit != 0 || c.voices[0].value != 0 {
		t.Fatal("rejected phase estimate survived reacquisition")
	}
	c.reprime = true
	c.retune(.05)
	if c.reprime {
		t.Fatal("reacquisition survived interval change with an empty bank")
	}
	c.reprime = true
	s.onset.fade = 1
	if !s.process([]float32{.1}) || c.reprime {
		t.Fatal("reacquisition survived a new pick")
	}
}

// A mute during the hold must still release within a hop of the weak
// input threshold. Crossing the silence threshold must not restart it.
func TestToneDownStrumRelease(t *testing.T) {
	s := (Pitch{-2, 1}).prepare()
	s.onset.level = .1
	c := &s.onset.chord
	*c = chordBank{count: 1, release: 5 * downHop, reprime: true}
	var silence [downHop + downHop/2]float32
	if !s.process(silence[:downHop]) || c.release != downHop/2-1 || c.reprime {
		t.Fatal("expected fade after weak input", c.release)
	}
	if !s.process(silence[downHop:]) || c.count != 0 {
		t.Fatal("strum correction outlived mute")
	}
}

// At -2 the first forced jump occurs 21 hops into these chords. Exercise
// both acquisition paths with the jump exactly on a block boundary.
func TestToneDownFirstJump(t *testing.T) {
	const start = 21 * downHop
	for _, tc := range []struct {
		notes   []int
		stagger int
		shared  bool
	}{
		{[]int{48, 52, 55, 59, 64}, 0, false},
		{[]int{41, 48, 53, 57, 60, 65}, 480, true},
	} {
		dry := voicingSignal(tc.notes, start+downHop, tc.stagger)
		want := slices.Clone(dry)
		if !(Pitch{-2, 1}).prepare().process(want) {
			t.Fatal("nonfinite")
		}
		s := (Pitch{-2, 1}).prepare()
		if !s.process(dry[:start]) || s.onset.chord.count != 0 {
			t.Fatal("expected no tracking before jump", tc.notes)
		}
		before, history := *s, *s.history
		var buf [downHop]float32
		allocs := testing.AllocsPerRun(5, func() {
			*s = before
			*s.history = history
			copy(buf[:], dry[start:])
			if !s.process(buf[:]) {
				t.Fatal("nonfinite")
			}
		})
		if c := &s.onset.chord; c.count == 0 || (c.period != 0) != tc.shared {
			t.Fatal("unexpected tracking mode", tc.notes, c.count, c.period)
		}
		if allocs != 0 || !slices.Equal(buf[:], want[start:]) {
			t.Error("first jump allocated or changed with block size", tc.notes, allocs)
		}
	}
}

// A quiet continuation must not revive the louder start of a chord when
// the first read-head jump initializes the oscillators.
func TestToneDownFadingChord(t *testing.T) {
	peak := func(block []float32) float64 {
		return max(math.Abs(float64(slices.Min(block))), math.Abs(float64(slices.Max(block))))
	}
	for _, tc := range []struct {
		notes   []int
		stagger int
	}{
		{[]int{48, 52, 55, 59, 64}, 0},
		{[]int{41, 48, 53, 57, 60, 65}, 480},
	} {
		for _, end := range []int{3500, 4736, 5150, 5350, 5500} {
			x := voicingSignal(tc.notes, 9000, tc.stagger)
			for i := range x {
				x[i] *= float32(max(.005, min(1., float64(end-i)/100)))
			}
			quiet := peak(x[end:])
			s := (Pitch{-2, 1}).prepare()
			if !s.process(x) {
				t.Fatal("nonfinite")
			}
			// After the 696-sample read-head bound allow 6 dB for
			// interpolation and phase changes on the remaining quiet chord.
			if got := peak(x[end+696:]); got > 2*quiet {
				t.Errorf("%v at %d replayed attack %g over %g", tc.notes, end, got, quiet)
			}
		}
	}
}
