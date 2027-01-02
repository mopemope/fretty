package dsp

import "math"

// Drive is a mono soft clipper ahead of the delay and Rig stages.
type Drive struct {
	TightHz int  `json:"tight_hz,omitzero"`
	Enabled bool `json:"enabled"`
	GainDB  int  `json:"gain_db"`
	ToneHz  int  `json:"tone_hz"`
	LevelDB int  `json:"level_db"`
	Mix     int  `json:"mix_percent"`
}

type driveParams struct {
	gain, pole, level, mix float64
	tight                  biquad
}

func (d Drive) active() Drive {
	if !d.Enabled || d.Mix == 0 {
		return Drive{}
	}
	return d
}

// A scene can follow another before the callback renders either one.
// Track the kind of pending level change in the low bits. The control
// thread increments the revision after publication so an older block
// cannot acknowledge a newer edit, even one of the same kind.
const (
	gainEdit  uint64 = 1
	driveEdit uint64 = 2
	levelMask        = gainEdit | driveEdit
)

func (c *Controls) markLevelEdit(kind uint64) {
	prev := c.levelEdit.Load()
	c.levelEdit.Store((prev &^ levelMask) + 4 | kind | (prev & levelMask))
}

func (m *Mono) ackLevelEdit(p *plan) {
	fx := &m.chain.fx
	if m.inputGain.remaining != 0 || m.outputGain.remaining != 0 || m.rigGain.remaining != 0 ||
		fx.compMix.left != 0 || fx.makeup.left != 0 || fx.drive.remaining != 0 {
		return
	}
	// A queued third Drive setting may still be waiting for the next
	// sample after the previous fade ended exactly at a block boundary.
	want := p.drive
	if !p.FX.Drive.Enabled || want.mix == 0 {
		want = driveParams{}
	}
	if !m.chain.dryFX && fx.drive.current.params != want {
		return
	}
	for i := range m.chain.stages {
		s := &m.chain.stages[i]
		r := &s.ramp
		if s.active && (r.in.remaining != 0 || r.out.remaining != 0 || r.drive.remaining != 0 || r.wetTrim.remaining != 0) {
			return
		}
	}
	m.levelEdit.CompareAndSwap(m.levelTicket, m.levelTicket&^levelMask)
}

func (d Drive) compile() driveParams {
	p := driveParams{gain: linear(float64(d.GainDB)), pole: math.Exp(-2 * math.Pi * float64(d.ToneHz) / 48000), level: linear(float64(d.LevelDB)), mix: float64(d.Mix) / 100}
	if d.TightHz != 0 {
		var f filters
		// FX.Validate has checked the cutoff.
		_ = f.add(Band{Enabled: true, Kind: "low_cut", Hz: float64(d.TightHz), Q: math.Sqrt(.5)})
		p.tight = f.sections[0]
	}
	return p
}

func saturate(v float64) float64 { return v / math.Sqrt(1+v*v) }

// Transfer plots the clipping curve, excluding frequency-dependent filters.
func (d Drive) Transfer(x float64) float64 {
	p := d.compile()
	return x + p.mix*(p.level*saturate(x*p.gain)-x)
}

type driveVoice struct {
	params   driveParams
	filtered float64
	z        [2]float64
}

func (v *driveVoice) sample(x float64) float64 {
	p := &v.params
	if p.mix == 0 {
		return x
	}
	return v.blend(x, saturate(v.pre(x)*p.gain)*p.level)
}

// Carry the high-pass history across edits. For a settled DC input
// the two states are -b0*x and b0*x, even when the cutoff changes.
func (v *driveVoice) follow(old *driveVoice) bool {
	if old.params.tight.b0 == 0 || v.params.tight.b0 == 0 {
		return false
	}
	k := v.params.tight.b0 / old.params.tight.b0
	v.z = [2]float64{k * old.z[0], k * old.z[1]}
	return true
}

func (v *driveVoice) pre(x float64) float64 {
	p := &v.params.tight
	if p.b0 == 0 {
		return x
	}
	if x == 0 && math.Abs(v.z[0]) < 1e-30 && math.Abs(v.z[1]) < 1e-30 {
		v.z = [2]float64{}
		return 0
	}
	y := p.b0*x + v.z[0]
	v.z[0], v.z[1] = p.b1*x-p.a1*y+v.z[1], p.b2*x-p.a2*y
	return y
}

func (v *driveVoice) blend(x, wet float64) float64 {
	p := &v.params
	v.filtered = wet + p.pole*(v.filtered-wet)
	if math.Abs(v.filtered) < 1e-20 {
		v.filtered = 0
	}
	return (1-p.mix)*x + p.mix*v.filtered
}

type driveState struct {
	current, next driveVoice
	remaining     int
}

// Crossfade complete outputs. Interpolating the gain and trim coefficients
// independently can create a loud burst between two level-matched sounds.
func (s *driveState) process(x []float32, p driveParams, enabled, live bool) {
	if !enabled || p.mix == 0 {
		p = driveParams{}
	}
	if !live {
		*s = driveState{current: driveVoice{params: p}}
	} else if s.remaining > 0 && p == s.current.params {
		// Reverse in place from the current blend, including an early OFF.
		s.current, s.next = s.next, s.current
		s.remaining = fadeSamples - s.remaining
	}
	for i, v := range x {
		if s.remaining == 0 {
			if s.current.params != p {
				s.next = driveVoice{params: p}
				s.next.follow(&s.current)
				s.remaining = fadeSamples
			} else {
				if p.mix == 0 {
					return
				}
				for j := i; j < len(x); j++ {
					x[j] = float32(s.current.sample(float64(x[j])))
				}
				return
			}
		}
		a, b := s.current.sample(float64(v)), s.next.sample(float64(v))
		s.remaining--
		x[i] = float32(b + (a-b)*float64(s.remaining)/fadeSamples)
		if s.remaining == 0 {
			s.current = s.next
		}
	}
}
