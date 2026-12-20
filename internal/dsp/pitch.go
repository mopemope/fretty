package dsp

import (
	"errors"
	"math"
)

// Pitch belongs to the loaded rig. A zero Mix or zero Semitones is transparent.
type Pitch struct {
	Semitones int     `json:"semitones"`
	Mix       float32 `json:"mix"`
}

func (p Pitch) Validate() error {
	if p.Semitones < -24 || p.Semitones > 24 || !finite(p.Mix) || p.Mix < 0 || p.Mix > 1 {
		return errors.New("Set pitch semitones between -24 and 24 and mix between 0 and 1")
	}
	return nil
}

const (
	pitchHistory = 8192
	pitchMask    = pitchHistory - 1
	pitchTaps    = 32
	pitchSearch  = 1152
	// At -2, each hop adds at most 168 samples. Even with one last
	// overlap, both heads stay within 256+1750+2*168 samples.
	downMaxTravel = 1750
	downRest      = 2400 // 50 ms, longer than both heads plus filter support
)

// Two overlapping grains advance at the requested rate. Each grain lasts
// 2*hop samples. Only their starting positions depend on the waveform.
type shifter struct {
	history                  *[pitchHistory]float32
	down                     bool
	quiet                    int
	kernel                   [256][pitchTaps]float32
	pos, age, hop            int
	mix                      float32
	drift, start, old, fresh float64
}

func (p Pitch) prepare() *shifter {
	if p.Semitones == 0 || p.Mix == 0 {
		return nil
	}
	ratio := math.Exp2(float64(p.Semitones) / 12)
	s := &shifter{history: new([pitchHistory]float32), down: p.Semitones == -1 || p.Semitones == -2, mix: p.Mix, drift: 1 - ratio}
	// Bound delay travel to 3072 samples. Allow a longer crossfade near unity.
	s.hop = min(1536, int(1536/math.Abs(s.drift)))
	travel := float64(s.hop) * s.drift
	s.start = 256 + max(0, -2*travel)
	s.old, s.fresh = s.start+travel, s.start

	if s.down {
		s.old = s.start
	}

	// Precompute windowed sinc interpolation with a lower cutoff for upward shifts.
	cutoff := min(1., .85/ratio)
	for i := range s.kernel {
		var sum float64
		for j := range s.kernel[i] {
			x := float64(j-pitchTaps/2+1) - float64(i)/256
			v := cutoff
			if x != 0 {
				v = math.Sin(math.Pi*cutoff*x) / (math.Pi * x)
			}
			v *= .5 + .5*math.Cos(2*math.Pi*x/pitchTaps)
			s.kernel[i][j] = float32(v)
			sum += v
		}
		for j := range s.kernel[i] {
			s.kernel[i][j] /= float32(sum)
		}
	}
	return s
}

func (s *shifter) read(delay float64) float32 {
	phase := int(delay*256 + .5)
	base := s.pos - (phase >> 8) + pitchTaps/2 - 1
	var y float64
	for j, k := range s.kernel[phase&255] {
		y += float64(k) * float64(s.history[(base-j)&pitchMask])
	}
	return float32(y)
}

// Seek a similar waveform at the start of the overlap. Both heads have
// at least 256 samples of lookahead in the ring. Compare a sparse grid,
// then refine near its minimum. Work is bounded independently of input.
func (s *shifter) match() float64 {
	best, loss := 0, math.Inf(1)
	a, b := s.pos-int(s.old+.5), s.pos-int(s.start+.5)
	errorAt := func(k int, ceiling float64) float64 {
		var err float64
		for j := -720; j < 240; j += 8 {
			d := float64(s.history[(a+j)&pitchMask]) - float64(s.history[(b+j-k)&pitchMask])
			err += d * d
			// Remaining squared differences cannot improve this candidate.
			if err >= ceiling {
				break
			}
		}
		return err
	}
	scan := func(lo, hi, step int) {
		for k := lo; k <= hi; k += step {
			err := errorAt(k, loss)
			if err < loss {
				best, loss = k, err
				if loss == 0 {
					return
				}
			}
		}
	}
	if s.down {
		// Keep a continuous read position until we can skip a whole bass period.
		travel := s.old - s.start
		if travel < 590 {
			return s.old
		}
		// Search only forward. Rewinding can replay a pick attack.
		limit := int(travel) - 240
		scan(0, limit, 4)
		scan(max(0, best-3), min(limit, best+3), 1)
		// Wait for a better join on complex chords (up to four A2
		// periods). At the cap always advance by at least 239 samples,
		// faster than either drift, even for uncorrelated material.
		if travel < downMaxTravel {
			var energy float64
			for j := -720; j < 240; j += 8 {
				v := float64(s.history[(a+j)&pitchMask])
				energy += v * v
			}
			if loss > energy*.01 {
				return s.old
			}
		}
		// Parabolic interpolation resolves fractional waveform periods.
		l, r := errorAt(best-1, math.Inf(1)), errorAt(best+1, math.Inf(1))
		var fraction float64
		if curvature := l + r - 2*loss; curvature > 0 {
			fraction = max(-.5, min(.5, .5*(l-r)/curvature))
		}
		return max(s.start, s.old+float64(best-(b-a))+fraction)
	}
	scan(0, pitchSearch, 4)
	scan(max(0, best-3), min(pitchSearch, best+3), 1)
	return s.start + float64(best)
}

func (s *shifter) process(x []float32) bool {
	for i, v := range x {
		if s.down {
			if v < .0001 && v > -.0001 {
				s.quiet = min(downRest, s.quiet+1)
			} else {
				if s.quiet == downRest {
					s.age, s.old, s.fresh = 0, s.start, s.start
				}
				s.quiet = 0
			}
		}
		s.history[s.pos] = v
		if s.age == s.hop {
			s.age = 0
			s.old = s.fresh
			s.fresh = s.match()
		}
		w := float32(s.age) / float32(s.hop)
		w = w * w * (3 - 2*w)
		wet := s.read(s.old)
		if !s.down || s.old != s.fresh {
			wet = wet*(1-w) + s.read(s.fresh)*w
		}
		x[i] = v*(1-s.mix) + wet*s.mix
		if !finite(x[i]) {
			return false
		}
		s.pos = (s.pos + 1) & pitchMask
		s.age++
		s.old += s.drift
		s.fresh += s.drift
	}
	return true
}

// Cross through dry when enabling or disabling. Only one shifter runs at a time.
// A fresh stream (including a gapless candidate) starts fully wet.
func (c *chain) applyPitch(x []float32, next *shifter) bool {
	if c.muted {
		if c.pitch != nil {
			clear(c.pitch.history[:])
			if c.pitch.down {
				c.pitch.old, c.pitch.fresh, c.pitch.age = c.pitch.start, c.pitch.start, 0
			}
		}
		c.pitch, c.pitchStarted = nil, false
		return true
	}
	if !c.pitchStarted {
		c.pitchStarted, c.pitch, c.pitchFade, c.pitchWait = true, next, fadeSamples, 0
	}
	if c.pitch != nil && next != nil && c.pitch != next && c.pitch.down && next.down && c.pitch.mix == 1 && next.mix == 1 {
		// Change speed in place without passing through concert pitch.
		prev := c.pitch
		next.history, next.pos, next.age, next.quiet = prev.history, prev.pos, prev.age, prev.quiet
		next.old, next.fresh = prev.old, prev.fresh
		c.pitch = next
	}
	for len(x) > 0 {
		if c.pitch != next && (c.pitch == nil || c.pitchFade == 0) {
			c.pitch, c.pitchFade, c.pitchWait = next, 0, 512 // allow the initial delay and sinc filter to fill
		}
		if c.pitch == nil {
			return true
		}
		if c.pitch == next && c.pitchFade == fadeSamples {
			return c.pitch.process(x)
		}
		n := len(x)
		if c.pitch != next {
			n = min(n, c.pitchFade)
		}
		dry := c.dry[:n]
		copy(dry, x)
		if !c.pitch.process(x[:n]) {
			return false
		}
		for i, v := range dry {
			switch {
			case c.pitch != next:
				c.pitchFade--
			case c.pitchWait > 0:
				c.pitchWait--
			default:
				c.pitchFade = min(fadeSamples, c.pitchFade+1)
			}
			w := float32(c.pitchFade) / fadeSamples
			x[i] = v*(1-w) + x[i]*w
		}
		x = x[n:]
	}
	return true
}
