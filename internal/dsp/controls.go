package dsp

import (
	"fmt"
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
	factor          int
	request         string
	driveDelay      int
	oversampleDelay int // immutable after preparation
	effects         atomic.Pointer[plan]
	learn           atomic.Pointer[GateLearn]
	corrections     [8]Correction
	peaks           atomic.Uint64
	reductionPeak   atomic.Uint64
	generation      atomic.Uint64
	delayBPM        atomic.Uint32
	playback        atomic.Uint32
	clickBeat       atomic.Uint64 // rendered bar above the session, kit, pattern, step and beat
	rhythmGains     atomic.Uint32
	bypass          atomic.Bool
	gains           atomic.Uint32
	resumeGains     atomic.Uint32
	resumePlan      atomic.Pointer[plan]
	levelEdit       atomic.Uint64
	backend         string // immutable after model preparation
}

func (c *Controls) OversampleFactor() int  { return max(1, c.factor) }
func (c *Controls) QualityRequest() string { return c.request }

// SetQualityRequest is called on private playback instances before publication.
func (c *Controls) SetQualityRequest(mode string) { c.request = mode }

func (c *Controls) QualityLabel() string {
	factor := c.OversampleFactor()
	if c.request == "auto" {
		return fmt.Sprintf("Auto→%dx", factor)
	}
	if c.request != "" && factor == 1 {
		return c.request + "x→1x"
	}
	return fmt.Sprintf("%dx", factor)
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
		// Invalidate history in the same operation that closes the gate.
		// A later unmute cannot erase the pending reset.
		c.playback.And(^(audible | tempoMask | historyOK))
	} else {
		c.learn.Store(nil)
		// Pin the settings at unmute. Live edits may arrive before the
		// next callback, including a replacement A/B or scene plan.
		if c.Muted() {
			c.levelEdit.And(^levelMask)
			p := c.effects.Load()
			c.resumeGains.Store(c.gainControl(p).Load())
			c.resumePlan.Store(p)
		}
		c.playback.Or(audible)
	}
}

// Playback packs BPM (zero means off), audible, drums, four pattern bits,
// three kit bits, count-in, history validity and a session number at block boundaries.
// Increment the upper bits on start so even a rapid off/on resets the beat.
const (
	tempoMask   uint32 = 255
	audible     uint32 = 256
	rockMode    uint32 = 512
	patternUnit uint32 = 1024
	patternMask uint32 = 15 * patternUnit
	kitUnit     uint32 = 16 * patternUnit
	kitMask     uint32 = 7 * kitUnit
	countIn     uint32 = 8 * kitUnit
	historyOK   uint32 = 2 * countIn
	newBeat     uint32 = 2 * historyOK
	MinBPM             = 40
	MaxBPM             = 240
)

// SetMetronome runs on the control side. Zero stops the click.
func (c *Controls) SetMetronome(bpm int) { c.setRhythm(bpm, 0) }

// SetRockDrums selects the eighth-note rock pattern at the shared tempo.
func (c *Controls) SetRockDrums(bpm int) { c.SetDrums(bpm, Rock8, false) }

// SetDrums keeps the beat clock across pattern changes. The count-in
// setting is sampled only at the start of a new drum session.
func (c *Controls) SetDrums(bpm int, pattern DrumPattern, count bool) {
	c.SetDrumKit(bpm, pattern, KitRock, count)
}

// SetDrumKit publishes the pattern and kit together without restarting playback.
func (c *Controls) SetDrumKit(bpm int, pattern DrumPattern, kit DrumKit, count bool) {
	if pattern >= PatternCount || kit >= KitCount {
		return
	}
	mode := rockMode | uint32(pattern)*patternUnit | uint32(kit)*kitUnit
	if count {
		mode |= countIn
	}
	c.setRhythm(bpm, mode)
}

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
		next := old&^(tempoMask|rockMode|patternMask|kitMask|countIn) | uint32(bpm) | mode
		if old&tempoMask == 0 || old&rockMode != mode&rockMode || mode&rockMode == 0 && old&patternMask != mode&patternMask {
			next += newBeat
		}
		if c.playback.CompareAndSwap(old, next) {
			c.SetDelayTempo(bpm)
			return
		}
	}
}

// ProbeRhythm configures a private admission probe from atomic controls
// only. Measure the full pattern even during the quieter count-in.
func (c *Controls) ProbeRhythm(source *Controls) {
	c.SetDelayTempo(source.DelayTempo())
	play := source.playback.Load()
	c.playback.Store(play &^ (audible | countIn | historyOK))
	c.rhythmGains.Store(source.rhythmGains.Load())
}

// SetRhythmGains publishes both levels independently of the guitar.
func (c *Controls) SetRhythmGains(clickDB, drumDB int) {
	c.rhythmGains.Store(gainPair(clickDB, drumDB))
}

// ClickBeat returns the last rendered beat (1–6), or zero while stopped
// or waiting for the first audio block of this start.
func (c *Controls) ClickBeat() int {
	_, beat := c.ClickPosition()
	return beat
}

// ClickPosition reports the rendered bar and beat together. Count-in uses bar zero.
func (c *Controls) ClickPosition() (int, int) {
	pos := c.RhythmPosition()
	return pos.Bar, pos.Beat
}

// RhythmPosition identifies the rendered beat (one-based) and drum
// subdivision within it (zero-based). Beat zero means no active playhead.
type RhythmPosition struct {
	Bar, Beat, Step int
	Pattern         DrumPattern
	Kit             DrumKit
}

// RhythmPosition returns a single snapshot, including the pattern and kit
// actually heard while an edit is waiting for the next quarter note.
func (c *Controls) RhythmPosition() RhythmPosition {
	play := c.playback.Load()
	pos := c.clickBeat.Load()
	v := uint32(pos)
	if play&tempoMask == 0 || v/newBeat != play/newBeat {
		return RhythmPosition{}
	}
	return RhythmPosition{
		Bar: int(pos >> 32), Beat: int(v & 7), Step: int(v >> 3 & 3),
		Pattern: DrumPattern((v & patternMask) / patternUnit),
		Kit:     DrumKit((v & kitMask) / kitUnit),
	}
}

// CountingIn reports the audible lead-in, independent of the next start setting.
func (c *Controls) CountingIn() bool {
	pos := c.RhythmPosition()
	return pos.Bar == 0 && pos.Beat != 0
}

// SetGains applies both gains immediately on the next block.
func (c *Controls) SetGains(inputDB, outputDB int) {
	c.learn.Store(nil)
	c.gainControl(c.effects.Load()).Store(gainPair(inputDB, outputDB))
}

// SetGainTarget publishes one pair. Edits made while muted take effect
// immediately even if unmuted before the next audio block.
func (c *Controls) SetGainTarget(inputDB, outputDB int) error {
	p := c.effects.Load()
	pair := c.targetPair(inputDB, outputDB)
	g := c.gainControl(p)
	changed := p != nil && pair&smooth != 0 && pair&^smooth != g.Load()&^smooth
	if changed && c.levelEdit.Load()&driveEdit != 0 {
		return ErrDriveGainLive
	}
	c.learn.Store(nil)
	g.Store(pair)
	if changed {
		c.markLevelEdit(gainEdit)
	}
	return nil
}

// The control thread owns edits. Processing passes the plan it captured
// for the whole block, so it cannot mix new global gains with old amp settings.
func (c *Controls) gainControl(p *plan) *atomic.Uint32 {
	if p != nil && p.pair != nil {
		return p.pair
	}
	return &c.gains
}

func (c *Controls) targetPair(inputDB, outputDB int) uint32 {
	pair := gainPair(inputDB, outputDB)
	if c.playback.Load()&audible != 0 {
		pair |= smooth
	}
	return pair
}

// SetBypass selects the dry signal without changing either gain or mute.
func (c *Controls) SetBypass(on bool) {
	if on {
		c.learn.Store(nil)
	}
	c.bypass.Store(on)
}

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
	pair := c.gainControl(c.effects.Load()).Load()
	return int(int8(pair)), int(int8(pair >> 8))
}

// NAMBackend is empty for a signal path without a NAM.
func (c *Controls) NAMBackend() string { return c.backend }

// Keep the reason alongside the gain in the control snapshot. Zero dB
// can mean a valid match, a missing reference or a rejected boost.
type inputTrim uint8

const (
	trimUnavailable inputTrim = iota
	trimNoModel
	trimNoDevice
	trimExplicit
	trimInvalid
	trimLimit
	trimAuto
)

func initialTrim(ref *float64, explicit bool) inputTrim {
	if explicit {
		return trimExplicit
	}
	if ref == nil {
		return trimNoModel
	}
	return trimNoDevice
}

// InputTrimLabel describes stage 1, independently of the global input knob.
func (c *Controls) InputTrimLabel() string {
	p := c.effects.Load()
	if p == nil || p.trim == trimUnavailable {
		return ""
	}
	b := p.Blocks[0]
	switch {
	case b.Bypass:
		return "Bypassed"
	case b.Mix == 0:
		return "Dry mix"
	case p.trim == trimExplicit:
		return fmt.Sprintf("Calibrated %+.2f dB", c.corrections[0].Input)
	case b.InDB != 0:
		return fmt.Sprintf("Manual %+d dB", b.InDB)
	case p.trim == trimNoModel:
		return "No NAM ref"
	case p.trim == trimNoDevice:
		return "No device ref"
	case p.trim == trimInvalid:
		return "Invalid reference"
	case p.trim == trimLimit:
		return "Over +12 dB limit"
	default:
		return fmt.Sprintf("Auto %+.2f dB", p.autoDB)
	}
}
