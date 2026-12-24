package dsp

import (
	"embed"
	"math"
)

//go:embed drums/*.wav
var drumFiles embed.FS

type drumKit struct{ kick, snare, hat []float32 }

// Peak levels of each hit before the rhythm gain.
const (
	kickLevel   = .043
	snareLevel  = .036
	hatLevel    = .012
	offbeatHats = .65
)

// Decode and voice the immutable kit once, outside audio processing.
// The raw kick sits below 120 Hz and the snare in 120-600 Hz, where small
// speakers are weak and the guitar is dense. Trim those ranges, lift the
// beater and the snare crack, and soft clip so the hits carry more body for
// the same peak.
var rockKit = drumKit{
	kick: voiceDrum(drumSample("kick", 24000), 4.8, 2,
		Band{Kind: "low_cut", Hz: 50},
		Band{Kind: "bell", Hz: 380, DB: -4, Q: 1},
		Band{Kind: "bell", Hz: 3500, DB: 13, Q: .9}),
	snare: voiceDrum(drumSample("snare", 24000), 5.2, 2,
		Band{Kind: "low_cut", Hz: 90},
		Band{Kind: "bell", Hz: 450, DB: -5, Q: 1},
		Band{Kind: "bell", Hz: 2500, DB: 8, Q: .9},
		Band{Kind: "high_shelf", Hz: 6000, DB: 4}),
	hat: voiceDrum(drumSample("hat", 6000), .75, .75, Band{Kind: "low_cut", Hz: 300}),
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

func (v *drumVoice) next() float32 {
	if len(v.samples) == 0 {
		return 0
	}
	x := v.samples[0] * v.gain
	v.samples = v.samples[1:]
	return x
}

// DrumPattern values are persisted in click.json.
type DrumPattern uint8

const (
	Rock8 DrumPattern = iota
	Heavy
	Rock16
	Shuffle
	PatternCount
)

type rockPattern struct {
	counting bool
	pattern  DrumPattern
	next     int // next subdivision in beatUnits
	// At 240 BPM the shortest kick and hat intervals are 125 and 62.5 ms.
	// Keep their full 460 and 120 ms tails even on consecutive hits.
	kicks     [4]drumVoice
	hats      [2]drumVoice
	kick, hat int
	snare     drumVoice
}

func (r *rockPattern) strike(beat int, gain float32, kit *drumKit) {
	down := r.next == 0
	if r.counting {
		wave := 1
		if beat == 0 {
			wave = 0
		}
		r.hats[0] = drumVoice{countInClicks[wave][:], gain}
		r.next = beatUnits
		return
	}
	if down && beat%2 == 1 {
		r.snare = drumVoice{kit.snare, gain * snareLevel}
	} else if down || r.pattern == Heavy && beat%2 == 0 {
		r.kicks[r.kick] = drumVoice{kit.kick, gain * kickLevel}
		r.kick = (r.kick + 1) % len(r.kicks)
	}
	level := gain * hatLevel
	if !down {
		level *= offbeatHats
	}
	r.hats[r.hat] = drumVoice{kit.hat, level}
	r.hat = 1 - r.hat
	switch r.pattern {
	case Rock16:
		r.next += beatUnits / 4
	case Shuffle:
		if down {
			r.next = 2 * beatUnits / 3
		} else {
			r.next = beatUnits
		}
	default:
		r.next += beatUnits / 2
	}
}

// Latch the pattern on quarter notes so edits cannot double-trigger a hit.
// Carry fractional phase across tempo changes, including during the count-in.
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
				r.pattern = pattern
			}
			r.strike(m.beat, gain, kit)
		}
		m.phase += bpm
		hit := r.snare.next()
		for j := range r.kicks {
			hit += r.kicks[j].next()
		}
		for j := range r.hats {
			hit += r.hats[j].next()
		}
		dst[i] = m.addClick(x, hit)
		if right != nil {
			right[i] = m.addClick(right[i], hit)
		}
	}
}
