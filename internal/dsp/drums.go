package dsp

import "embed"

//go:embed drums/*.wav
var drumFiles embed.FS

type drumKit struct{ kick, snare, hat []float32 }

// Decode once, outside audio processing. At 240 BPM each sample finishes
// before the same instrument is struck again, so three voices suffice.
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

type rockPattern struct {
	step             int
	started          bool
	kick, snare, hat drumVoice
}

// Advance in eighth notes. Carry the fractional remainder across tempo
// changes and let each hit decay at its recorded pitch and original gain.
func (m *metronome) mixRock(dst, right []float32, bpm int, gain float32, kit *drumKit) {
	r := &m.rock
	for i, x := range dst {
		if !r.started || m.phase >= beatUnits/2 {
			if r.started {
				m.phase -= beatUnits / 2
				r.step = (r.step + 1) % 8
			}
			r.started = true
			m.beat = r.step / 2
			hatLevel := gain * .009
			switch r.step % 4 {
			case 0:
				r.kick = drumVoice{kit.kick, gain * .032}
			case 2:
				r.snare = drumVoice{kit.snare, gain * .027}
			default:
				hatLevel *= .65
			}
			r.hat = drumVoice{kit.hat, hatLevel}
		}
		m.phase += bpm

		hit := r.kick.next() + r.snare.next() + r.hat.next()
		dst[i] = addClick(x, hit)
		if right != nil {
			right[i] = addClick(right[i], hit)
		}
	}
}
