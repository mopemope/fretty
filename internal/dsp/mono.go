// Package dsp processes audio blocks without device I/O.
package dsp

import "math"

// Mono processes one input channel. Its zero value is muted bypass.
// A Mono must not be copied after first use.
type Mono struct {
	Controls
	sessionCab            sessionCab
	sessionNAM            []byte // immutable standalone capture for a stopped restart
	chain                 *chain
	click                 metronome
	inputGain, outputGain gainRamp
	rigGain               gainRamp
	info                  NAMInfo
	autoReference         *float64
	model                 namProcessor
	dry                   [512]float32
	dryMix                int
	dryGain               float32
	failed                bool // owned by the processing thread
	wasAudible            bool
	levelTicket           uint64
	historyReset          bool
}

// SetBypassGainDB trims only the dry side of the NAM crossfade.
// Configure it before starting the processing thread.
func (m *Mono) SetBypassGainDB(db float64) {
	m.dryGain = float32(math.Pow(10, db/20))
}

// ModelName returns the capture name, if supplied in the model metadata.
func (m *Mono) ModelName() string { return m.info.Name }

// HasStereoIR reports the prepared topology, including a bypassed stereo IR.
func (m *Mono) HasStereoIR() bool { return m.chain != nil && m.chain.stereoIR }

// Process borrows caller-owned buffers for one block on the audio thread.
// Buffers may be identical for in-place use, but must not partially overlap.
// Missing and non-finite inputs are replaced with zeros. False indicates
// a latched model fault. Discard the processor after stopping the stream.
func (m *Mono) Process(dst, src []float32) bool {
	ok, _ := m.ProcessBlock(dst, src)
	return ok
}

// ProcessBlock also returns the mute state applied to this block.
func (m *Mono) ProcessBlock(dst, src []float32) (ok, muted bool) {
	return m.ProcessGeneration(dst, src, m.Generation())
}

// ProcessGeneration shares the block’s tuner snapshot with the PRE tap.
func (m *Mono) ProcessGeneration(dst, src []float32, generation uint64) (ok, muted bool) {
	plan, play := m.blockPlan(m.blockPlayback())
	if m.chain == nil {
		return m.process(dst, nil, src, generation, play, plan)
	}
	// Mono-only consumers (including the offline probe) still exercise both
	// channels. Average in float64 to avoid overflowing on two finite peaks.
	for start := 0; ; start += 512 {
		end := min(start+512, len(dst))
		l, r := dst[start:end], m.chain.right.scratch[:end-start]
		ok, muted = m.process(l, r, src[min(start, len(src)):], generation, play, plan)
		if !ok {
			clear(dst)
			return false, muted
		}
		for i := range l {
			l[i] = float32((float64(l[i]) + float64(r[i])) * .5)
		}
		if end == len(dst) {
			return true, muted
		}
	}
}

// ProcessStereoGeneration renders one mono source to disjoint L/R buffers.
// The source may alias left. A fault on either side silences the whole block.
func (m *Mono) ProcessStereoGeneration(left, right, src []float32, generation uint64) (ok, muted bool) {
	return m.BeginPlayback().ProcessStereoGeneration(left, right, src, generation)
}

// Playback pins transport state for one stereo render on the audio thread.
type Playback struct {
	source *Mono
	play   uint32
}

// BeginPlayback must precede the backing snapshot so blockPlan can catch
// a mute that invalidates the selected backing and its delay tempo.
func (m *Mono) BeginPlayback() Playback {
	return Playback{m, m.blockPlayback()}
}

func (b Playback) ProcessStereoGeneration(left, right, src []float32, generation uint64) (ok, muted bool) {
	return b.source.processStereo(left, right, src, generation, b.play)
}

// RhythmBlock holds the playback snapshot for one callback. Mix it once
// after blending the two guitar signals and before publishing POST.
type RhythmBlock struct {
	source *Mono
	play   uint32
}

// ProcessStereoGuitar defers the rhythm until the callback has mixed both Rigs.
func (b Playback) ProcessStereoGuitar(left, right, src []float32, generation uint64) (bool, bool, RhythmBlock) {
	m, play := b.source, b.play
	ok, muted := m.processStereo(left, right, src, generation, play&^tempoMask)
	if !ok || muted || generation%2 != 0 || play&tempoMask == 0 {
		return ok, muted, RhythmBlock{}
	}
	return ok, muted, RhythmBlock{m, play}
}

func (b RhythmBlock) Mix(left, right []float32) {
	if b.source != nil {
		b.source.mixRhythm(left, right, b.play)
	}
}

func (m *Mono) processStereo(left, right, src []float32, generation uint64, play uint32) (ok, muted bool) {
	if len(left) != len(right) {
		clear(left)
		clear(right)
		m.failed = true
		return false, true
	}
	plan, play := m.blockPlan(play)
	if m.chain == nil {
		ok, muted = m.process(left, nil, src, generation, play, plan)
		copy(right, left)
		return ok, muted
	}
	ok, muted = m.process(left, right, src, generation, play, plan)
	if !ok {
		clear(right)
	}
	return ok, muted
}

// Take the transport snapshot and re-arm mute detection before loading
// the plan. Or returns the snapshot with the previous reset still visible.
// A second mute will clear the bit again, even if immediately undone.
func (m *Mono) blockPlayback() uint32 {
	play := m.playback.Load()
	if play&audible != 0 && play&historyOK == 0 {
		play = m.playback.Or(historyOK)
		if play&audible == 0 {
			// Mute won between Load and Or. Do not mark the next
			// unmute as already processed.
			m.playback.And(^historyOK)
			return play
		}
		// Settle both sides of an interrupted switch, even when no
		// muted samples ran. Only previously active stages need a ramp
		// from this snapshot. Fresh stages start at their current values.
		m.applyGains(m.resumeGains.Load(), false)
		if p := m.resumePlan.Load(); p != nil && m.chain != nil {
			m.rigGain.set(p.rigTrim.gain, false)
			for i := range m.chain.stages {
				if s := &m.chain.stages[i]; s.active {
					s.ramp.set(&p.params[i], p.Blocks[i].Mix, false)
				}
			}
		}
	}
	return play
}

// The UI mutes before publishing a preview. If this block sees that new
// plan, it must not use a stale audible flag. Never adopt an unmute mid-block.
// Share this snapshot across all chunks of a mono render.
func (m *Mono) blockPlan(play uint32) (*plan, uint32) {
	m.levelTicket = m.levelEdit.Load()
	p := m.effects.Load()
	gains := m.gainControl(p).Load()
	current := m.playback.Load()
	if current&audible == 0 || current&historyOK == 0 {
		play &^= audible | tempoMask
	}
	m.historyReset = m.wasAudible && (play&historyOK == 0 || current&historyOK == 0)
	m.wasAudible = play&audible != 0
	live := m.wasAudible
	if m.chain != nil {
		// Fresh stages start at their current settings. Start a paired
		// OUTPUT there too, or an A/B switch can briefly stack both boosts.
		if p.pair != nil && !m.chain.started {
			live = false
		}
		if gain := p.rigTrim.gain; m.rigGain.target != gain || !live && m.rigGain.remaining != 0 {
			m.rigGain.set(gain, live && m.chain.started)
		}
		if live && p.pair != nil && (m.inputGain.remaining != 0 || m.outputGain.remaining != 0) {
			m.retargetSwitch(p, gains)
		}
		if m.historyReset {
			m.chain.resetHistory(p)
		}
	}
	m.applyGains(gains, live)
	return p, play
}

// HistoryReset reports a mute boundary for downstream effects in this
// block. Only the processing thread may read it.
func (m *Mono) HistoryReset() bool { return m.historyReset }

func (m *Mono) process(dst, right, src []float32, generation uint64, play uint32, plan *plan) (ok, muted bool) {
	if m.failed {
		clear(dst)
		return false, true
	}
	m.click.limited = false
	enabled := play&audible != 0
	dry := generation%2 != 0 || m.Bypassed()
	if probe := m.learn.Load(); probe != nil && !enabled && !dry && plan == probe.plan && generation == probe.generation {
		probe.feed(src[:min(len(dst), len(src))])
	}
	if enabled {
		for i := range dst {
			gain := m.inputGain.next()
			if m.model == nil && m.chain == nil {
				gain *= m.outputGain.next()
			}
			var x float32
			if i < len(src) {
				x = src[i] * gain
			}
			if !finite(x) {
				x = 0
			}
			dst[i] = x
		}
	} else {
		clear(dst)
	}
	if m.model != nil || m.chain != nil {
		target := 0
		if dry {
			target = fadeSamples
		}
		if !enabled || m.historyReset {
			m.dryMix = target
		}
		if m.chain != nil {
			m.chain.muted = !enabled
			m.chain.dryFX = false
			m.chain.fx.levels = FXPeaks{}
		}
		direct := !enabled || (target == 0 && m.dryMix == 0 && m.OversampleDelay() == 0)
		if direct {
			// Muted blocks advance history with silence.
			if !m.wet(dst, right, plan) {
				clear(dst)
				m.failed = true
				return false, !enabled
			}
		} else if !m.mixBypass(dst, right, target, plan) {
			clear(dst)
			m.failed = true
			return false, false
		}
		for i, x := range dst {
			gain := m.outputGain.next()
			if direct && m.chain != nil {
				gain *= m.rigGain.next()
			}
			x *= gain
			if right != nil {
				right[i] *= gain
			}
			if !finite(x) || (right != nil && !finite(right[i])) {
				clear(dst)
				m.failed = true
				return false, !enabled
			}
			dst[i] = x
		}
		if !enabled {
			clear(dst)
			clear(right)
		} else if m.chain != nil {
			if !dry {
				plan.meters.publish(m.chain.fx.levels)
			}
			if m.levelTicket&levelMask != 0 && len(dst) > 0 {
				m.ackLevelEdit(plan)
			}
		}
	}
	if enabled && generation%2 == 0 && play&tempoMask != 0 {
		m.mixRhythm(dst, right, play)
	}
	return true, !enabled
}

// RhythmLimited reports a clamped sum in this block, on the audio thread only.
func (m *Mono) RhythmLimited() bool { return m.click.limited }

func (m *Mono) mixRhythm(dst, right []float32, play uint32) {
	if len(dst) > 0 {
		session, beat, bar, step := m.click.session, m.click.beat, m.click.bar, m.click.rock.step
		pair := m.rhythmGains.Load()
		if play&rockMode != 0 { // Includes the drum count-in.
			pair >>= 8
		}
		m.click.mix(dst, right, play, coefficients[int(int8(pair))-MinGainDB])
		if session != m.click.session || beat != m.click.beat || bar != m.click.bar || step != m.click.rock.step {
			value := m.click.session*newBeat | uint32(m.click.beat+1)
			if r := &m.click.rock; r.kit != nil {
				value |= uint32(r.step)<<3 | uint32(r.pattern)*patternUnit | uint32(r.kit.id)*kitUnit
			}
			m.clickBeat.Store(uint64(m.click.bar)<<32 | uint64(value))
		}
	}
}

// ContinueRhythm runs only on the processing thread at successful handoff.
// Voices reference immutable samples. Never overwrite a concurrent mute.
func (m *Mono) ContinueRhythm(old *Mono) {
	play := old.playback.Load()
	current := m.playback.Load()
	if play&tempoMask == 0 || current&^historyOK != audible ||
		!m.playback.CompareAndSwap(current, play&^historyOK|current&historyOK) {
		return
	}
	m.click = old.click
	m.rhythmGains.Store(old.rhythmGains.Load())
	m.clickBeat.Store(old.clickBeat.Load())
}

func finite(x float32) bool { return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) }

const fadeSamples = 240 // 5 ms at 48 kHz

// Keep the model history current even when only the dry signal is audible.
// Both paths share the input gain and the final output gain.
func (m *Mono) mixBypass(samples, right []float32, target int, plan *plan) bool {
	for len(samples) > 0 {
		n := min(len(m.dry), len(samples))
		// The mix advances before each output sample. Stop PRE echoes
		// before processing the first fully dry sample through downstream IRs.
		if m.chain != nil && target == fadeSamples {
			wetRemaining := target - m.dryMix - 1
			m.chain.dryFX = wetRemaining <= 0
			if wetRemaining > 0 {
				n = min(n, wetRemaining)
			}
		}
		copy(m.dry[:], samples[:n])
		block := samples[:n]
		if m.OversampleDelay() > 0 {
			for i, v := range block {
				m.dry[i] = m.chain.bypassDelay.push(v)
			}
		}
		var r []float32
		if right != nil {
			r, right = right[:n], right[n:]
		}
		if !m.wet(block, r, plan) {
			return false
		}
		for i, wet := range block {
			if !finite(wet) {
				return false
			}
			if m.dryMix < target {
				m.dryMix++
			} else if m.dryMix > target {
				m.dryMix--
			}
			mix := float32(m.dryMix) / fadeSamples
			dry := m.dry[i] * m.dryGain * mix
			wetGain := 1 - mix
			if m.chain != nil {
				wetGain *= m.rigGain.next()
			}
			block[i] = wet*wetGain + dry
			if r != nil {
				r[i] = r[i]*wetGain + dry
			}
		}
		samples = samples[n:]
	}
	return true
}

func gainCoefficients(pair uint32) (float32, float32) {
	return coefficients[int(int8(pair))-MinGainDB], coefficients[int(int8(pair>>8))-MinGainDB]
}

// A live adjustment during a paired switch must not leave the rising side
// on a shorter ramp than the falling side. Only a changed gain restarts
// the clock, never a repeated target or an unrelated effects edit.
func (m *Mono) retargetSwitch(p *plan, pair uint32) {
	in, out := gainCoefficients(pair)
	changed := in != m.inputGain.target || out != m.outputGain.target
	for i := range m.chain.stages {
		s := &m.chain.stages[i]
		if s.active && s.ramp.targets() != p.params[i].stageGains {
			changed = true
			break
		}
	}
	if !changed {
		return
	}
	m.inputGain.set(in, true)
	m.outputGain.set(out, true)
	for i := range m.chain.stages {
		s := &m.chain.stages[i]
		if s.active {
			s.ramp.setGains(p.params[i].stageGains, true)
		}
	}
}

// Retarget the pair together. An unchanged target on one side can still
// have a ramp in flight, which must finish in sync with the other side.
func (m *Mono) applyGains(pair uint32, enabled bool) {
	ramp := enabled && pair&smooth != 0
	in, out := gainCoefficients(pair)
	if in == m.inputGain.target && out == m.outputGain.target && (ramp || m.inputGain.remaining == 0 && m.outputGain.remaining == 0) {
		return
	}
	m.inputGain.set(in, ramp)
	m.outputGain.set(out, ramp)
}

// Both ramps advance once per output frame, on opposite sides of NAM.
// Multiplication by a constant ratio gives equal dB steps. Keep the
// accumulator in float64 and snap to the original coefficient at the end.
type gainRamp struct {
	delay          *gainDelay
	current, ratio float64
	target         float32
	remaining      int
}

func (g *gainRamp) set(target float32, ramp bool) {
	if !ramp || (g.delay == nil && g.current == float64(target)) {
		*g = gainRamp{current: float64(target), target: target, delay: g.delay}
		return
	}
	if g.current == float64(target) && g.target == target {
		return
	}
	if g.current == 0 {
		g.current = 1
	}
	if g.delay != nil && g.remaining == 0 {
		for i := range g.delay.values {
			g.delay.values[i] = float32(g.current)
		}
	}
	g.target = target
	g.remaining = fadeSamples
	if g.delay != nil {
		g.remaining += len(g.delay.values)
	}
	g.ratio = math.Pow(float64(target)/g.current, 1.0/fadeSamples)
}

func (g *gainRamp) next() float32 {
	if g.remaining == 0 {
		return g.target
	}
	g.remaining--
	if d := g.delay; d != nil {
		if g.remaining <= len(d.values) {
			g.current = float64(g.target)
		} else {
			g.current *= g.ratio
		}
		v := d.values[d.pos]
		d.values[d.pos] = float32(g.current)
		d.pos++
		if d.pos == len(d.values) {
			d.pos = 0
		}
		return v
	}
	if g.remaining == 0 {
		g.current = float64(g.target)
	} else {
		g.current *= g.ratio
	}
	return float32(g.current)
}

// ApplyPlaybackGain advances one shared gain ramp for both pre-rendered
// channels. Only the comparison callback owns this bypass processor.
func (m *Mono) ApplyPlaybackGain(left, right []float32) Peaks {
	m.blockPlayback()
	m.applyGains(m.gains.Load(), true)
	var p Peaks
	for i, l := range left {
		g := m.inputGain.next() * m.outputGain.next()
		r := right[i]
		left[i], right[i] = l*g, r*g
		p.Input = max(p.Input, l, -l, r, -r)
		p.Output = max(p.Output, left[i], -left[i], right[i], -right[i])
	}
	return p
}
