package practice

import (
	"math"
	"sync/atomic"
)

// MixStatus describes the last half second of active playback (or final
// partial window). TrackDB is a conservative absolute setting for both
// channels, using independent sample peaks before the track volume ramp.
type MixStatus struct {
	Frames, LimitedFrames int
	TrackDB, FreePercent  int
	LowerGuitar           bool
}

type mixMeter struct {
	frames, limited int
	guitar, track   float32
	word            atomic.Uint64
}

func (m *mixMeter) observe(l, r, a, b float32, limited bool) {
	m.frames++
	if limited {
		m.limited++
	}
	m.guitar = max(m.guitar, l, -l, r, -r)
	m.track = max(m.track, a, -a, b, -b)
	if m.frames == Rate/2 {
		m.publish()
	}
}

const ceiling float32 = 1 - 1.0/(1<<24)

func (m *mixMeter) publish() {
	if m.frames == 0 {
		return
	}
	// Pack four 16-bit fields in a single coherent read. Round spare
	// room down and backing peaks up, allowing for resampler overshoot.
	room := uint64(max(0, float64(ceiling)-float64(m.guitar)) * 65535)
	track := uint64(min(65535, math.Ceil(float64(m.track)*16384)))
	m.word.Store(room<<48 | track<<32 | uint64(m.limited)<<16 | uint64(m.frames))
	m.frames, m.limited, m.guitar, m.track = 0, 0, 0, 0
}

func (m *mixMeter) snapshot() MixStatus {
	w := m.word.Load()
	v := MixStatus{Frames: int(uint16(w)), LimitedFrames: int(uint16(w >> 16))}
	if v.Frames == 0 {
		return v
	}
	room := float64(w>>48) / 65535
	peak := float64(uint16(w>>32)) / 16384
	v.FreePercent = int(math.Round(room * 100))
	switch {
	case room == 0 || peak*.001 > room || uint16(w>>32) == 65535:
		v.LowerGuitar = true
		v.TrackDB = -60
	case room < peak:
		v.TrackDB = int(math.Floor(20 * math.Log10(room/peak)))
	}
	return v
}
