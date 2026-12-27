package dsp

import (
	"fmt"
	"math"
	"slices"
)

const (
	MinEQHz, MaxEQHz   = 20, 20000
	MinBandQ, MaxBandQ = .2, 10
	MaxEQGainDB        = 15
)

type Band struct {
	Kind    string  `json:"kind"`
	Hz      float64 `json:"hz"`
	DB      float64 `json:"db"`
	Q       float64 `json:"q"`
	Enabled bool    `json:"enabled"`
}

type EQ struct {
	Position string  `json:"position"`
	Bands    [6]Band `json:"bands"`
}

func DefaultEQ() EQ {
	e := EQ{Position: "post"}
	for i, k := range []string{"low_cut", "low_shelf", "bell", "bell", "high_shelf", "high_cut"} {
		e.Bands[i] = Band{Kind: k, Hz: [6]float64{70, 150, 425, 1000, 1800, 8000}[i], Q: math.Sqrt(.5)}
	}
	return e
}

type biquad struct{ b0, b1, b2, a1, a2 float64 }

// Six editable bands plus two fixed-frequency amp bands.
const maxEQSections = len(EQ{}.Bands) + 2

type filters struct {
	count    int
	sections [maxEQSections]biquad
	// Only the first active section sees the raw bank input.
	low Band
}

// Normalized RBJ biquads. Only called when building a control snapshot.
func (f *filters) add(b Band) error {
	if !(b.Hz >= MinEQHz && b.Hz <= MaxEQHz && b.Q >= MinBandQ && b.Q <= MaxBandQ && b.DB >= -MaxEQGainDB && b.DB <= MaxEQGainDB) {
		return fmt.Errorf("Invalid EQ frequency, Q or gain")
	}
	w := 2 * math.Pi * b.Hz / 48000
	c, alpha, a := math.Cos(w), math.Sin(w)/(2*b.Q), math.Pow(10, b.DB/40)
	var p biquad
	a0 := 1 + alpha
	switch b.Kind {
	case "low_cut":
		p = biquad{(1 + c) / 2, -1 - c, (1 + c) / 2, -2 * c, 1 - alpha}
	case "high_cut":
		p = biquad{(1 - c) / 2, 1 - c, (1 - c) / 2, -2 * c, 1 - alpha}
	case "bell":
		a0 = 1 + alpha/a
		p = biquad{1 + alpha*a, -2 * c, 1 - alpha*a, -2 * c, 1 - alpha/a}
	case "low_shelf", "high_shelf":
		sign := 1.
		if b.Kind == "high_shelf" {
			sign = -1
		}
		u, v, z := a+1, a-1, 2*math.Sqrt(a)*alpha
		a0 = u + sign*v*c + z
		p = biquad{a * (u - sign*v*c + z), 2 * a * (sign*v - u*c), a * (u - sign*v*c - z), -2 * (sign*v + u*c), u + sign*v*c - z}
	default:
		return fmt.Errorf("Unknown EQ type %q", b.Kind)
	}
	if !b.Enabled || b.DB == 0 && b.Kind != "low_cut" && b.Kind != "high_cut" {
		return nil
	}
	if f.count == 0 && b.Hz <= 200 {
		f.low = b
	}
	if b.Q > 1.5 {
		f.low = Band{}
	}
	f.sections[f.count] = biquad{p.b0 / a0, p.b1 / a0, p.b2 / a0, p.a1 / a0, p.a2 / a0}
	f.count++
	return nil
}

type bank struct {
	filters
	z      [maxEQSections][2]float64
	silent bool
}

func (b *bank) tick(v float64) float64 {
	if b.silent && v == 0 {
		return 0
	}
	silent := true
	for i := 0; i < b.count; i++ {
		p, z := b.sections[i], &b.z[i]
		// Settle each section on exact silence before its feedback can
		// reach subnormal values. Test per sample, independent of block size.
		if v == 0 && math.Abs(z[0]) < 1e-30 && math.Abs(z[1]) < 1e-30 {
			*z = [2]float64{}
			continue
		}
		silent = false
		y := p.b0*v + z[0]
		z[0], z[1] = p.b1*v-p.a1*y+z[1], p.b2*v-p.a2*y
		v = y
	}
	b.silent = silent
	return v
}

// Use input history only for small edits to the first low-frequency
// band. A different cascade, high resonance or gain jump uses the
// ordinary transition with its unchanged prefix intact.
func (f *filters) warmEdit(next *filters) bool {
	a, b := f.low, next.low
	return a.Enabled && b.Enabled && a.Kind == b.Kind && a.DB == b.DB &&
		math.Abs(a.Hz-b.Hz) <= 10 && math.Abs(a.Q-b.Q) <= .1+1e-12 &&
		f.count == next.count && f.sections[0] != next.sections[0] &&
		slices.Equal(f.sections[1:f.count], next.sections[1:next.count])
}

const eqHistory = 480 // 10 ms at 48 kHz

// Finish a transition before accepting the latest target. Never interpolate poles.
type equalizer struct {
	active, next          bank
	remaining             int
	initialized           bool
	history               [eqHistory]float32
	write, valid, catchup int
}

// Keep a settled DC blocker across a short mute on a biased capture.
// Discard both tone banks, including an unfinished edit.
func (e *equalizer) muteMaster(p *plan) {
	next := bank{filters: p.master}
	if p.Master.DC && e.active.count != 0 && e.active.sections[0] == p.master.sections[0] {
		next.z[0] = e.active.z[0]
	}
	*e = equalizer{active: next, initialized: true}
}

func (e *equalizer) startFade(f *filters) {
	if e.active.filters != *f {
		e.next = bank{filters: *f}
		// Only an unchanged prefix has seen the same input. In particular,
		// keep the DC blocker settled across master tone edits.
		for i := 0; i < min(e.active.count, f.count) && e.active.sections[i] == f.sections[i]; i++ {
			e.next.z[i] = e.active.z[i]
		}
		if e.valid == eqHistory && e.active.warmEdit(f) {
			e.catchup = eqHistory
		}
		e.remaining = fadeSamples
	}
}

func (e *equalizer) process(x []float32, f *filters) bool {
	if !e.initialized {
		e.active.filters = *f
		e.initialized = true
	} else if e.remaining == 0 {
		e.startFade(f)
	}
	if e.remaining == 0 && e.active.count == 0 {
		return true
	}
	for i, v := range x {
		y := e.active.tick(float64(v))
		// Replay at most two inputs per frame while the old bank stays
		// audible. At distance one, the second input is this frame.
		if e.catchup > 0 {
			read := (e.write + eqHistory - e.catchup) % eqHistory
			e.next.tick(float64(e.history[read]))
			second := v
			if e.catchup > 1 {
				second = e.history[(read+1)%eqHistory]
			}
			e.next.tick(float64(second))
			e.catchup--
		} else if e.remaining > 0 {
			e.remaining--
			t := float64(e.remaining) / fadeSamples
			y = t*y + (1-t)*e.next.tick(float64(v))
			if e.remaining == 0 {
				e.active = e.next
				// At a block boundary the next call may have a newer target.
				if i+1 < len(x) {
					e.startFade(f)
				}
			}
		}
		if e.active.low.Enabled {
			e.history[e.write] = v
			e.write = (e.write + 1) % eqHistory
			e.valid = min(e.valid+1, eqHistory)
		} else {
			e.valid = 0
		}
		x[i] = float32(y)
		if !finite(x[i]) {
			return false
		}
	}
	return true
}
