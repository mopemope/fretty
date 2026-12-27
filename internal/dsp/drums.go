package dsp

import (
	"embed"
	"math"
)

//go:embed drums/*.wav
var drumFiles embed.FS

// DrumKit values are persisted in click.json. Zero preserves the original mix.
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
	kick, snare, hat []float32
	ghostSnare       []float32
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
	snare := drumSample("snare", 24000)
	hat := drumSample("hat", 6000)

	// Keep the original rock voicing.
	// The raw kick sits below 120 Hz and the snare in 120-600 Hz, where small
	// speakers are weak and the guitar is dense. Trim those ranges, lift the
	// beater and the snare crack, and soft clip so the hits carry more body for
	// the same peak.
	rock := drumKit{
		kick: voiceDrum(kick, 4.8, 2,
			Band{Kind: "low_cut", Hz: 50},
			Band{Kind: "bell", Hz: 380, DB: -4, Q: 1},
			Band{Kind: "bell", Hz: 3500, DB: 13, Q: .9}),
		snare: voiceDrum(snare, 5.2, 2,
			Band{Kind: "low_cut", Hz: 90},
			Band{Kind: "bell", Hz: 450, DB: -5, Q: 1},
			Band{Kind: "bell", Hz: 2500, DB: 8, Q: .9},
			Band{Kind: "high_shelf", Hz: 6000, DB: 4}),
		hat: voiceDrum(hat, .75, .75, Band{Kind: "low_cut", Hz: 300}),
	}

	kits := [KitCount]drumKit{
		KitRock: rock,
		KitDry: {
			kick:  tunedHit(kick, 1, 155, 3.5, Band{Kind: "bell", Hz: 3200, DB: 9}),
			snare: tunedHit(snare, 2, 125, 3, Band{Kind: "low_cut", Hz: 160}, Band{Kind: "bell", Hz: 3000, DB: 6}),
			hat:   tunedHit(hat, 1, 55, 1, Band{Kind: "low_cut", Hz: 1000})},
		KitWarm: {
			kick:  tunedHit(kick, -1, 340, 3, Band{Kind: "bell", Hz: 140, DB: 4}),
			snare: tunedHit(snare, -1, 270, 3.5, Band{Kind: "high_shelf", Hz: 3800, DB: -6}),
			hat:   tunedHit(hat, -2, 100, .8, Band{Kind: "high_shelf", Hz: 6500, DB: -6})},
		KitDeep: {
			kick:  tunedHit(kick, -4, 500, 3.2, Band{Kind: "low_cut", Hz: 36}, Band{Kind: "bell", Hz: 2400, DB: 8}),
			snare: tunedHit(snare, -4, 500, 4, Band{Kind: "bell", Hz: 330, DB: -4}, Band{Kind: "bell", Hz: 1800, DB: 7}),
			hat:   tunedHit(hat, -3, 120, 1, Band{Kind: "low_cut", Hz: 500})},
		KitBright: {
			kick:  tunedHit(kick, 2, 320, 4, Band{Kind: "low_cut", Hz: 70}, Band{Kind: "bell", Hz: 4000, DB: 14}),
			snare: tunedHit(snare, 3, 375, 4.5, Band{Kind: "low_cut", Hz: 160}, Band{Kind: "high_shelf", Hz: 4000, DB: 9}),
			hat:   tunedHit(hat, 2, 105, 1, Band{Kind: "high_shelf", Hz: 8000, DB: 5})},
	}
	// Give the quieter snare strokes a shorter ring and less stick noise.
	for i := range kits {
		kit := &kits[i]
		kit.id = DrumKit(i)
		kit.ghostSnare = voiceDrum(kit.snare[:min(4800, len(kit.snare))], 1, 1, Band{Kind: "high_shelf", Hz: 2400, DB: -8})
	}
	return kits
}

func tunedHit(src []float32, semitones, ms int, drive float64, bands ...Band) []float32 {
	ratio := math.Exp2(float64(semitones) / 12)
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
	return voiceDrum(out, drive, min(drive, 1.5), bands...)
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
// normalize the peak to one. Fade the last 20 ms again, because the filters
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
		y[i] = math.Tanh((drive + t*(tailDrive-drive)) * v)
	}
	normalize()
	fade := min(len(y), clickSamples)
	for i := range fade {
		y[len(y)-1-i] *= float64(i) / float64(fade)
	}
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
	counting bool
	pattern  DrumPattern
	kit      *drumKit
	next     int // next subdivision in beatUnits
	step     int // last rendered subdivision within the beat
	// At 240 BPM a sixteenth lasts 62.5 ms. At most eight hits per
	// drum (500 ms) and two hats (120 ms) can be ringing together.
	voices [8 + 8 + 2]drumVoice
	active int
}

func (r *rockPattern) hit(mark byte, samples []float32, gain float32) {
	if len(samples) == 0 {
		return
	}
	switch mark {
	case 'X':
	case 'x':
		gain *= lightHit
	case 'g':
		gain *= .3
	default:
		return
	}
	r.voices[r.active] = drumVoice{samples, gain}
	r.active++
}

func (r *rockPattern) strike(beat int, gain float32) {
	if r.counting {
		r.hit('X', countInClicks[min(beat, 1)][:], gain)
		r.next = beatUnits
		return
	}
	gain *= r.pattern.trim()
	grid := r.pattern.Grid()
	steps := grid.StepsPerBeat()
	interval := beatUnits / steps
	r.step = r.next / interval
	i := beat*steps + r.step
	snare := r.kit.snare
	if grid.Snare[i] == 'g' {
		snare = r.kit.ghostSnare
	}
	r.hit(grid.Snare[i], snare, gain*snareLevel)
	r.hit(grid.Kick[i], r.kit.kick, gain*kickLevel)
	r.hit(grid.Hat[i], r.kit.hat, gain*hatLevel)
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
