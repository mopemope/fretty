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

// PracticeLeadIn prepares one bar of the existing metronome off the audio thread.
func PracticeLeadIn(bpm, percent int, meter string) []float32 {
	if bpm < MinBPM || bpm > MaxBPM || percent < 50 || percent > 125 {
		return nil
	}
	beat := float64(beatUnits) * 100 / float64(bpm*percent)
	index := gridIndex(meter)
	if index < 0 {
		return nil
	}
	g := grids[index]
	beat /= float64(g.subdivision)
	beats, group := g.beats, g.group
	out := make([]float32, int(math.Round(float64(beats)*beat)))
	for i := range beats {
		copy(out[int(math.Round(float64(i)*beat)):], clicks[min(i%group, 1)][:])
	}
	return out
}

type metronome struct {
	rock             rockPattern
	limited          bool
	session, bar     uint32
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
		if !m.rock.counting {
			m.bar = 1
		}
	}
	bpm := int(play & tempoMask)
	if play&rockMode != 0 {
		m.mixRock(dst, right, bpm, gain*drumLevel, &drumKits[(play&kitMask)/kitUnit], DrumPattern((play&patternMask)/patternUnit))
		return
	}
	grid := grids[(play&patternMask)/patternUnit]
	bpm *= grid.subdivision
	// Most blocks are entirely between clicks. Advance only the clock.
	if m.pos == len(clicks[0]) && len(dst) <= (beatUnits-m.phase)/bpm {
		m.phase += len(dst) * bpm
		return
	}
	for i, x := range dst {
		if m.phase >= beatUnits {
			m.phase -= beatUnits
			m.beat = (m.beat + 1) % grid.beats
			if m.beat == 0 {
				m.bar++
			}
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
		if m.beat%grid.group == 0 {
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
