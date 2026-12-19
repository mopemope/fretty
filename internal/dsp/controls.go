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
	oversampleDelay int // immutable after preparation
	effects         atomic.Pointer[plan]
	corrections     [8]Correction
	peaks           atomic.Uint64
	generation      atomic.Uint64
	playback        atomic.Uint32
	clickBeat       atomic.Uint32
	clickDB         atomic.Int32
	bypass          atomic.Bool
	gains           atomic.Uint32
}

// Each signed dB value occupies one byte. Zero represents immediate unity.
const smooth = 1 << 16

func gainPair(in, out int) uint32 {
	clamp := func(db int) uint32 { return uint32(uint8(max(MinGainDB, min(MaxGainDB, db)))) }
	return clamp(in) | clamp(out)<<8
}

var coefficients = func() [MaxGainDB - MinGainDB + 1]float32 {
	var table [MaxGainDB - MinGainDB + 1]float32
	for i := range table {
		table[i] = float32(math.Pow(10, float64(i+MinGainDB)/20))
	}
	return table
}()

// SetMuted may run concurrently with Process. Each block uses one setting.
func (c *Controls) SetMuted(muted bool) {
	if muted {
		c.playback.And(^(audible | tempoMask))
	} else {
		c.playback.Or(audible)
	}
}

// The low byte holds BPM (zero means off), followed by unmute and drum mode.
// Increment the upper bits on start so even a rapid off/on resets the beat.
const (
	tempoMask uint32 = 255
	audible   uint32 = 256
	rockMode  uint32 = 512
	newBeat   uint32 = 1024
	MinBPM           = 40
	MaxBPM           = 240
)

// SetMetronome runs on the control side. Zero stops the click.
func (c *Controls) SetMetronome(bpm int) { c.setRhythm(bpm, 0) }

// SetRockDrums selects the eighth-note rock pattern at the shared tempo.
func (c *Controls) SetRockDrums(bpm int) { c.setRhythm(bpm, rockMode) }

func (c *Controls) setRhythm(bpm int, mode uint32) {
	if bpm < MinBPM || bpm > MaxBPM {
		c.playback.And(^tempoMask)
		return
	}
	for {
		old := c.playback.Load()
		if old&audible == 0 || c.Generation()%2 != 0 {
			return
		}
		next := old&^(tempoMask|rockMode) | uint32(bpm) | mode
		if old&tempoMask == 0 || old&rockMode != mode {
			next += newBeat
		}
		if c.playback.CompareAndSwap(old, next) {
			return
		}
	}
}

// SetClickGain sets the gain of the next click burst independently of the guitar.
func (c *Controls) SetClickGain(db int) {
	c.clickDB.Store(int32(max(MinGainDB, min(MaxGainDB, db))))
}

// ClickBeat returns the last rendered beat (1–4), or zero while stopped
// or waiting for the first audio block of this start.
func (c *Controls) ClickBeat() int {
	play := c.playback.Load()
	beat := c.clickBeat.Load()
	if play&tempoMask == 0 || beat/newBeat != play/newBeat {
		return 0
	}
	return int(beat & tempoMask)
}

// SetGains applies both gains immediately on the next block.
func (c *Controls) SetGains(inputDB, outputDB int) {
	c.gains.Store(gainPair(inputDB, outputDB))
}

// SetGainTarget publishes one pair. Edits made while muted take effect
// immediately even if unmuted before the next audio block.
func (c *Controls) SetGainTarget(inputDB, outputDB int) {
	pair := gainPair(inputDB, outputDB)
	if c.playback.Load()&audible != 0 {
		pair |= smooth
	}
	c.gains.Store(pair)
}

// SetBypass selects the dry signal without changing either gain or mute.
func (c *Controls) SetBypass(on bool) { c.bypass.Store(on) }

// Bypassed reports the requested switch position.
func (c *Controls) Bypassed() bool { return c.bypass.Load() }

// ToggleTuner changes the dry override independently of manual bypass.
// Odd generations are active. Every transition invalidates old readings.
func (c *Controls) ToggleTuner() uint64 { c.SetMetronome(0); return c.generation.Add(1) }

func (c *Controls) Generation() uint64 { return c.generation.Load() }

// Muted reports the current safety gate, including changes during inference.
func (c *Controls) Muted() bool { return c.playback.Load()&audible == 0 }

// ContinueTuner advances past readings from the previous Rig. Only call
// before publishing a fresh processor with the tuner off.
func (c *Controls) ContinueTuner(previous uint64) {
	c.generation.Store((previous &^ 1) + 2)
}

// GainTargets snapshots both requested gains independently of ramp progress.
func (c *Controls) GainTargets() (inputDB, outputDB int) {
	pair := c.gains.Load()
	return int(int8(pair)), int(int8(pair >> 8))
}
