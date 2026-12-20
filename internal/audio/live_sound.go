package audio

import (
	"math"

	"github.com/mopemope/fretty.go/internal/config"
)

// Only immutable settings cross from the live route to its budget probes.
type liveSound struct {
	reference *float64
	percent   int
}

func (r *route) configure(a config.Audio) float64 {
	return r.setSound(liveSound{a.AutoNAMDBu, a.RoomPercent})
}

func (r *route) setSound(s liveSound) float64 {
	r.sound = s
	if s.percent > 0 {
		r.room = newRoom(s.percent)
	}
	return r.active.Load().ApplyAutoNAM(s.reference)
}

// Four unequal delays feed an orthogonal Hadamard matrix. The first
// reflection arrives after 15 ms at 48 kHz. Only the wet bus is filtered.
type stereoRoom struct {
	lines     [4]roomLine
	mix       float32
	dryFrames int
	low       [2]float32
}

type roomLine struct {
	data        []float32
	pos, filled int
	damp, gain  float32
}

func newRoom(percent int) *stereoRoom {
	r := &stereoRoom{mix: float32(percent) / 100}
	for i, n := range []int{727, 911, 1151, 1429} {
		r.lines[i] = roomLine{data: make([]float32, n), gain: float32(.5 * math.Pow(.001, float64(n)/(.6*48000)))}
	}
	return r
}

// Invalidate the history without clearing delay buffers in the callback.
func (r *stereoRoom) reset() {
	r.low = [2]float32{}
	for i := range r.lines {
		l := &r.lines[i]
		l.filled, l.damp = 0, 0
	}
}

// Follow the 5 ms guitar bypass fade instead of truncating the tail.
func (r *stereoRoom) process(left, right []float32, dry bool) bool {
	const fade = 240
	for i, l := range left {
		if dry && r.dryFrames == fade {
			r.reset()
			return true
		}
		if dry {
			r.dryFrames++
		} else if r.dryFrames > 0 {
			r.dryFrames--
		}
		mix := r.mix * float32(fade-r.dryFrames) / fade
		h := right[i]
		// One-pole 150 Hz low cut on send and 6 kHz damping in the feedback loop.
		r.low[0] += .01945 * (l - r.low[0])
		r.low[1] += .01945 * (h - r.low[1])
		for j, v := range r.low {
			if v < 1e-18 && v > -1e-18 {
				r.low[j] = 0
			}
		}
		var v [4]float32
		for j := range r.lines {
			d := &r.lines[j]
			if d.filled == len(d.data) {
				d.damp += .544 * (d.data[d.pos] - d.damp)
				if d.damp < 1e-18 && d.damp > -1e-18 {
					d.damp = 0
				}
				v[j] = d.damp
			} else {
				d.filled++
			}
		}
		a, b, c, d := v[0]+v[1], v[0]-v[1], v[2]+v[3], v[2]-v[3]
		fb := [4]float32{a + c, b + d, a - c, b - d}
		x, y := l-r.low[0], h-r.low[1]
		send := [4]float32{x, y, -y, x}
		for j := range r.lines {
			line := &r.lines[j]
			z := .5*send[j] + line.gain*fb[j]
			if !(z >= -math.MaxFloat32 && z <= math.MaxFloat32) {
				return false
			}
			if z < 1e-18 && z > -1e-18 {
				z = 0
			}
			line.data[line.pos] = z
			line.pos++
			if line.pos == len(line.data) {
				line.pos = 0
			}
		}
		left[i] = (1-mix)*l + mix*.5*(a+d)
		right[i] = (1-mix)*h + mix*.5*(b+c)
		if !(left[i] >= -math.MaxFloat32 && left[i] <= math.MaxFloat32 && right[i] >= -math.MaxFloat32 && right[i] <= math.MaxFloat32) {
			return false
		}
	}
	return true
}
