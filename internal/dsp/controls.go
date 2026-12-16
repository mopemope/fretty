package dsp

import (
	"math"
	"sync/atomic"
)

const (
	MinGainDB = -60
	MaxGainDB = 12
)

// Controls is the part of Mono shared with the UI. Its zero value is
// muted at unity gain. Do not copy after first use.
type Controls struct {
	peaks      atomic.Uint64
	generation atomic.Uint64
	enabled    atomic.Bool
	bypass     atomic.Bool
	gains      atomic.Pointer[gains]
}

type gains struct{ input, output float32 }

// SetMuted may run concurrently with Process. Each block uses one setting.
func (c *Controls) SetMuted(muted bool) { c.enabled.Store(!muted) }

// SetGains converts dB off the audio thread and publishes both gains together.
func (c *Controls) SetGains(inputDB, outputDB int) {
	linear := func(db int) float32 {
		return float32(math.Pow(10, float64(max(MinGainDB, min(MaxGainDB, db)))/20))
	}
	c.gains.Store(&gains{linear(inputDB), linear(outputDB)})
}

// SetBypass selects the dry signal without changing either gain or mute.
func (c *Controls) SetBypass(on bool) { c.bypass.Store(on) }

// Bypassed reports the requested switch position.
func (c *Controls) Bypassed() bool { return c.bypass.Load() }

// ToggleTuner changes the dry override independently of manual bypass.
// Odd generations are active. Every transition invalidates old readings.
func (c *Controls) ToggleTuner() uint64 { return c.generation.Add(1) }

func (c *Controls) Generation() uint64 { return c.generation.Load() }
