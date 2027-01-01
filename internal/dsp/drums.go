package dsp

import (
	"embed"
	"math"
)

//go:embed drums/*.wav
var drumFiles embed.FS

// DrumKit values are persisted in click.json. Zero selects Rock.
type DrumKit uint8

const (
	KitRock DrumKit = iota
	KitDry
	KitWarm
	KitDeep
	KitBright
	KitCount
)

type drumKit struct {
	id               DrumKit
	kick, snare, hat drumInstrument
}

// Three tunings keep a two- or four-stroke figure from repeating the
// same attack on every downbeat. Each instrument advances independently.
type drumInstrument [3]struct {
	accent, light, ghost []float32
}

// Peak levels of each hit before the rhythm gain.
const (
	kickLevel  = .043
	snareLevel = .036
	hatLevel   = .012
	lightHit   = .65
)

// Retune and damp the same acoustic hits before playback. Each kit keeps
// the original peak targets. Ringing voices retain their own immutable data.
var drumKits = prepareDrumKits()

func prepareDrumKits() [KitCount]drumKit {
	kick := drumSample("kick", 24000)
	snare := rimshot(drumSample("snare", 24000))
	hat := drumSample("hat", 6000)

	// Bring the beater and the stick attack forward over a dense guitar.
	rock := drumKit{
		kick: prepareHits(kick, 0, 460, 4.8, 2,
			Band{Kind: "low_cut", Hz: 50},
			Band{Kind: "bell", Hz: 380, DB: -4, Q: 1},
			Band{Kind: "bell", Hz: 3500, DB: 13, Q: .9}),
		snare: prepareHits(snare, 0, 480, 5.2, 2,
			Band{Kind: "bell", Hz: 3100, DB: 3, Q: 1}),
		hat: prepareHits(hat, 0, 120, .75, .75, Band{Kind: "low_cut", Hz: 300}),
	}

	kits := [KitCount]drumKit{
		KitRock: rock,
		KitDry: {
			kick:  tunedHit(kick, 1, 155, 3, Band{Kind: "low_cut", Hz: 50}, Band{Kind: "bell", Hz: 3200, DB: 9}),
			snare: tunedHit(snare, 2, 125, 3, Band{Kind: "low_cut", Hz: 160}, Band{Kind: "bell", Hz: 3000, DB: 6}),
			hat:   tunedHit(hat, 1, 55, 1, Band{Kind: "low_cut", Hz: 1000})},
		KitWarm: {
			kick:  tunedHit(kick, -1, 340, 3, Band{Kind: "bell", Hz: 140, DB: 4}),
			snare: tunedHit(snare, -1, 270, 3.5, Band{Kind: "high_shelf", Hz: 3800, DB: -6}),
			hat:   tunedHit(hat, -2, 100, .8, Band{Kind: "high_shelf", Hz: 6500, DB: -6})},
		KitDeep: {
			kick:  tunedHit(kick, -4, 500, 3.2, Band{Kind: "low_cut", Hz: 36}, Band{Kind: "bell", Hz: 2400, DB: 8}),
			snare: prepareHits(snare, -4, 500, 4, .65, Band{Kind: "bell", Hz: 330, DB: -4}, Band{Kind: "bell", Hz: 1800, DB: 7}),
			hat:   tunedHit(hat, -3, 120, 1, Band{Kind: "low_cut", Hz: 500})},
		KitBright: {
			kick:  tunedHit(kick, 2, 320, 4, Band{Kind: "low_cut", Hz: 70}, Band{Kind: "bell", Hz: 4000, DB: 14}),
			snare: tunedHit(snare, 3, 375, 4.5, Band{Kind: "low_cut", Hz: 160}, Band{Kind: "high_shelf", Hz: 4000, DB: 4}),
			hat:   tunedHit(hat, 2, 105, 1, Band{Kind: "high_shelf", Hz: 8000, DB: 5})},
	}
	for i := range kits {
		kits[i].id = DrumKit(i)
	}
	return kits
}

// Blend the recorded body and wire rattle with a lower drumhead and
// two short, higher rim resonances. Keep the rim pitch independent of the head.
// Render once at startup so every kit can tune the same source.
func rimshot(src []float32) []float32 {
	var wires bank
	for range 2 {
		if err := wires.add(Band{Kind: "low_cut", Hz: 1600, Q: math.Sqrt(.5), Enabled: true}); err != nil {
			panic(err)
		}
	}
	out := make([]float32, len(src))
	for i, sample := range src {
		t := float64(i) / 48000
		phase := 2 * math.Pi * t
		// The head drops from 265 to 185 Hz as the strike relaxes.
		bend := 2 * math.Pi * 80 * .010 * (1 - math.Exp(-t/.010))
		head := .19 * math.Sin(185*phase+bend) * math.Exp(-t/.078)
		rim := (.124*math.Sin(900*phase) + .06*math.Sin(938*phase)) * math.Exp(-t/.036)
		stick := (.09*math.Sin(2270*phase) + .08*math.Sin(3510*phase)) * math.Exp(-t/.005)
		body := .16 * float64(sample) * math.Exp(-t/.080)
		rattle := .85 * wires.tick(float64(sample)) * math.Exp(-max(0, t-.050)/.155)
		out[i] = float32(head + body + rim + stick + rattle)
	}
	return out
}

func tunedHit(src []float32, semitones, ms int, drive float64, bands ...Band) drumInstrument {
	return prepareHits(src, semitones, ms, drive, min(drive, 1.5), bands...)
}

func prepareHits(src []float32, semitones, ms int, drive, tail float64, bands ...Band) drumInstrument {
	var hits drumInstrument
	for i, cents := range [...]int{0, -12, 9} {
		offset := semitones*100 + cents
		x := resampleDrum(src, offset, ms)
		// Shape softer strikes from the recording before saturation. Reduce
		// stick/beater noise and leave more space between close subdivisions.
		hits[i].accent = voiceDrum(x, drive, tail, bands...)
		light := x[:len(x)*2/3]
		hits[i].light = voiceDrum(light, drive*.7, min(tail, 1.2),
			append(bands, Band{Kind: "high_shelf", Hz: 3500, DB: -4})...)
		ghost := x[:min(len(x)/3, 4800)]
		hits[i].ghost = voiceDrum(ghost, drive*.4, min(tail, .8),
			append(bands, Band{Kind: "high_shelf", Hz: 2400, DB: -9})...)
	}
	return hits
}

func resampleDrum(src []float32, cents, ms int) []float32 {
	if cents == 0 {
		return src[:min(ms*48, len(src))]
	}
	ratio := math.Exp2(float64(cents) / 1200)
	var kernel [256][pitchTaps]float32
	fillPitchKernel(&kernel, ratio)
	out := make([]float32, min(ms*48, int(float64(len(src))/ratio)))
	for i := range out {
		phase := int(float64(i)*ratio*256 + .5)
		base := (phase >> 8) - pitchTaps/2 + 1
		var sample float64
		for j, k := range &kernel[phase&255] {
			if n := base + j; n >= 0 && n < len(src) {
				sample += float64(src[n]) * float64(k)
			}
		}
		out[i] = float32(sample)
	}
	return out
}

func drumSample(name string, limit int) []float32 {
	data, err := drumFiles.ReadFile("drums/" + name + ".wav")
	if err != nil {
		panic(err)
	}
	channels, err := decodeWave(data, limit)
	if err != nil {
		panic(err)
	}
	return channels[0]
}

// Filter, soft clip with separate attack and tail drive, and
// normalize the peak to one. Fade up to the last 20 ms again, because the filters
// leave a residue after the original fade that would click when the hit ends.
func voiceDrum(samples []float32, drive, tailDrive float64, bands ...Band) []float32 {
	var b bank
	for _, band := range bands {
		band.Enabled = true
		if band.Q == 0 {
			band.Q = math.Sqrt(.5)
		}
		if err := b.add(band); err != nil {
			panic(err)
		}
	}
	y := make([]float64, len(samples))
	for i, x := range samples {
		y[i] = b.tick(float64(x))
	}
	normalize := func() {
		var peak float64
		for _, v := range y {
			peak = max(peak, math.Abs(v))
		}
		for i := range y {
			y[i] /= peak
		}
	}
	normalize()
	// Ease the extra drive out from 75 to 125 ms, before the next
	// possible Heavy kick at 240 BPM. Keep the hat drive constant.
	const start, end = 48000 * 75 / 1000, 48000 * 125 / 1000
	for i, v := range y {
		t := float64(min(end, max(start, i))-start) / (end - start)
		// Blend the clean attack back in so loud hits retain their shape.
		clipped := math.Tanh((drive + t*(tailDrive-drive)) * v)
		y[i] = clipped + .1*(1-t)*(v-clipped)
	}
	fade := min(len(y)/2, clickSamples)
	for i := range fade {
		y[len(y)-1-i] *= float64(i) / float64(fade)
	}
	normalize()
	out := make([]float32, len(y))
	for i, v := range y {
		out[i] = float32(v)
	}
	return out
}

type drumVoice struct {
	samples []float32
	gain    float32
}

// DrumPattern values are persisted in click.json.
type DrumPattern uint8

const (
	Rock8 DrumPattern = iota
	Heavy
	Rock16
	Shuffle
	HalfTime
	Pocket
	Funk16
	FourFloor
	Punk
	Train
	Blues12
	JazzSwing
	PatternCount
)

// DrumGrid is one 4/4 bar in sixteenths or eighth-note triplets.
// Both the sequencer and the display read these same immutable lanes.
// X = accent, x = light, g = ghost, . = rest.
type DrumGrid struct{ Kick, Snare, Hat string }

const (
	rockKick = "X.......X......."
	backbeat = "....X.......X..."
	eighths  = "X.x.X.x.X.x.X.x."
)

var drumGrids = [PatternCount]DrumGrid{
	Rock8:     {rockKick, backbeat, eighths},
	Heavy:     {"X.X.....X.X.....", backbeat, eighths},
	Rock16:    {rockKick, backbeat, "XxxxXxxxXxxxXxxx"},
	Shuffle:   {"X.....X.....", "...X.....X..", "X.xX.xX.xX.x"},
	HalfTime:  {"X.....x...X...x.", "........X.......", eighths},
	Pocket:    {"X.....x.X..x....", backbeat, "X.x.X.x.X.x.X.xx"},
	Funk16:    {"X.....X..x....x.", "...gX..g..g.X...", "Xgx.X.xgXgx.X.xg"},
	FourFloor: {"X...x...X...x...", "....x.......x...", "..X...X...X...X."},
	Punk:      {"X...X...X...X...", "..X...X...X...X.", eighths},
	Train:     {rockKick, ".gxgXgxg.gxgXgxg", "X...X...X...X..."},
	Blues12:   {"X....xX.....", "...X.....X..", "XgxXgxXgxXgx"},
	JazzSwing: {"x.....x.....", "...x....gx..", "X..X.xX..X.x"},
}

func (p DrumPattern) Grid() DrumGrid { return drumGrids[p] }

// StepsPerBeat distinguishes straight sixteenths from triplets.
func (g DrumGrid) StepsPerBeat() int { return len(g.Hat) / 4 }

// Compensate for overlapping hits, especially at the fastest tempos.
// Keep the original four patterns and the count-in at their old levels.
func (p DrumPattern) trim() float32 {
	switch p {
	case HalfTime, Pocket, Funk16, Blues12:
		return .85
	case Punk, Train:
		return .78
	default:
		return 1
	}
}

type rockPattern struct {
	counting         bool
	pattern          DrumPattern
	kit              *drumKit
	next             int   // next subdivision in beatUnits
	step             int   // last rendered subdivision within the beat
	kick, snare, hat uint8 // next variation per instrument
	// At 240 BPM a sixteenth lasts 62.5 ms. At most eight hits per
	// drum (500 ms) and two hats (120 ms) can be ringing together.
	voices [8 + 8 + 2]drumVoice
	active int
}

func (r *rockPattern) hit(mark byte, drum *drumInstrument, next *uint8, gain float32) {
	hit := &drum[*next]
	var samples []float32
	switch mark {
	case 'X':
		samples = hit.accent
	case 'x':
		samples = hit.light
		gain *= lightHit
	case 'g':
		samples = hit.ghost
		gain *= .3
	default:
		return
	}
	*next = (*next + 1) % uint8(len(drum))
	if len(samples) > 0 {
		r.startVoice(samples, gain)
	}
}

func (r *rockPattern) startVoice(samples []float32, gain float32) {
	r.voices[r.active] = drumVoice{samples, gain}
	r.active++
}

func (r *rockPattern) strike(beat int, gain float32) {
	if r.counting {
		r.startVoice(countInClicks[min(beat, 1)][:], gain)
		r.next = beatUnits
		return
	}
	gain *= r.pattern.trim()
	grid := r.pattern.Grid()
	steps := grid.StepsPerBeat()
	interval := beatUnits / steps
	r.step = r.next / interval
	i := beat*steps + r.step
	r.hit(grid.Snare[i], &r.kit.snare, &r.snare, gain*snareLevel)
	r.hit(grid.Kick[i], &r.kit.kick, &r.kick, gain*kickLevel)
	r.hit(grid.Hat[i], &r.kit.hat, &r.hat, gain*hatLevel)
	r.next += interval
}

func (r *rockPattern) sample() float32 {
	var sum float32
	for i := 0; i < r.active; {
		v := &r.voices[i]
		sum += v.samples[0] * v.gain
		v.samples = v.samples[1:]
		if len(v.samples) == 0 {
			r.active--
			*v = r.voices[r.active]
		} else {
			i++
		}
	}
	return sum
}

// Latch pattern and kit together on quarter notes. Carry fractional phase
// across tempo changes, including during the count-in.
func (m *metronome) mixRock(dst, right []float32, bpm int, gain float32, kit *drumKit, pattern DrumPattern) {
	r := &m.rock
	for i, x := range dst {
		if m.phase >= r.next {
			if r.next == beatUnits {
				m.phase -= beatUnits
				m.beat = (m.beat + 1) % 4
				if m.beat == 0 {
					m.bar++
					r.counting = false
				}
				r.next = 0
			}
			if r.next == 0 {
				r.pattern, r.kit = pattern, kit
			}
			r.strike(m.beat, gain)
		}
		m.phase += bpm
		hit := r.sample()
		dst[i] = m.addClick(x, hit)
		if right != nil {
			right[i] = m.addClick(right[i], hit)
		}
	}
}
