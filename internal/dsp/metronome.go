package dsp

import "math"

const (
	beatUnits    = 48000 * 60
	clickSamples = 960  // 20 ms at 48 kHz
	clickPeak    = .032 // Downbeat peak of clickWaves(1)
	drumLevel    = 4    // +12 dB for the kit and its count-in
)

// Boost the standalone click by 15.6 dB. Keep the lead-in matched to the
// drum kit at the selected drum level: its downbeat peaks with the kick.
var clicks = clickWaves(6)
var countInClicks = clickWaves(kickLevel / clickPeak)

// A cosine burst with a decaying envelope. Index zero is the downbeat.
func clickWaves(level float64) [2][clickSamples]float32 {
	var waves [2][clickSamples]float32
	for k, hz := range []float64{1800, 1200} {
		for i := range waves[k] {
			decay := 1 - float64(i)/float64(len(waves[k]))
			waves[k][i] = float32(level * (clickPeak - .012*float64(k)) * decay * decay * math.Cos(2*math.Pi*hz*float64(i)/48000))
		}
	}
	return waves
}

type metronome struct {
	rock             rockPattern
	limited          bool
	session          uint32
	level            float32
	phase, beat, pos int
}

// Carry fractional beat overshoot across blocks and tempo changes.
// Latch gain per beat so a block boundary cannot split a burst.
func (m *metronome) mix(dst, right []float32, play uint32, gain float32) {
	session := play / newBeat
	if session != m.session {
		*m = metronome{session: session}
		m.rock.counting = play&countIn != 0
	}
	bpm := int(play & tempoMask)
	if play&rockMode != 0 {
		m.mixRock(dst, right, bpm, gain*drumLevel, &rockKit, DrumPattern((play&patternMask)/patternUnit))
		return
	}
	// Most blocks are entirely between clicks. Advance only the clock.
	if m.pos == len(clicks[0]) && len(dst) <= (beatUnits-m.phase)/bpm {
		m.phase += len(dst) * bpm
		return
	}
	for i, x := range dst {
		if m.phase >= beatUnits {
			m.phase -= beatUnits
			m.beat = (m.beat + 1) % 4
			m.pos = 0
		}
		m.phase += bpm
		if m.pos == 0 {
			m.level = gain
		}
		if m.pos >= len(clicks[0]) {
			continue
		}
		wave := 1
		if m.beat == 0 {
			wave = 0
		}
		click := clicks[wave][m.pos] * m.level
		m.pos++
		dst[i] = m.addClick(x, click)
		if right != nil {
			right[i] = m.addClick(right[i], click)
		}
	}
}

// Preserve guitar clipping and never create a new full-scale peak.
func (m *metronome) addClick(x, click float32) float32 {
	const ceiling float32 = 1 - 1.0/(1<<24)
	if x < -ceiling || x > ceiling {
		return x
	}
	sum := x + click
	if sum > ceiling || sum < -ceiling {
		m.limited = true
	}
	return max(-ceiling, min(ceiling, sum))
}
