package dsp

import "embed"

//go:embed drums/*.wav
var drumFiles embed.FS

type drumKit struct{ kick, snare, hat []float32 }

// Decode the immutable kit once, outside audio processing.
var rockKit = drumKit{
	kick:  drumSample("kick", 24000),
	snare: drumSample("snare", 24000),
	hat:   drumSample("hat", 6000),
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
		r.snare = drumVoice{kit.snare, gain * .027}
	} else if down || r.pattern == Heavy && beat%2 == 0 {
		r.kicks[r.kick] = drumVoice{kit.kick, gain * .032}
		r.kick = (r.kick + 1) % len(r.kicks)
	}
	level := gain * .009
	if !down {
		level *= .65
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
		dst[i] = addClick(x, hit)
		if right != nil {
			right[i] = addClick(right[i], hit)
		}
	}
}
