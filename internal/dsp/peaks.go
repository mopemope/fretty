package dsp

import (
	"math"
	"sync/atomic"
)

// Peaks contains absolute sample maxima at two points in the signal path.
type Peaks struct {
	Input, Output float32
	RhythmLimited bool
}

// The sign bit of an absolute POST peak is free, even at zero.
const limitedBit uint32 = 1 << 31

// Keep both peaks in one atomic word so the UI always samples the same interval.
func unpackPeaks(bits uint64) Peaks {
	return Peaks{
		Input:         math.Float32frombits(uint32(bits >> 32)),
		Output:        math.Float32frombits(uint32(bits) &^ limitedBit),
		RhythmLimited: uint32(bits)&limitedBit != 0,
	}
}

func (p Peaks) pack() uint64 {
	out := math.Float32bits(p.Output) &^ limitedBit
	if p.RhythmLimited {
		out |= limitedBit
	}
	return uint64(math.Float32bits(p.Input))<<32 | uint64(out)
}

// PublishPeaks merges one block's finite, nonnegative peaks on the audio thread.
func (c *Controls) PublishPeaks(block Peaks) {
	publishPeaks(&c.peaks, block)
}

func publishPeaks(dst *atomic.Uint64, block Peaks) {
	old := dst.Load()
	prev := unpackPeaks(old)
	merged := Peaks{max(prev.Input, block.Input), max(prev.Output, block.Output), prev.RhythmLimited || block.RhythmLimited}
	if !dst.CompareAndSwap(old, merged.pack()) {
		// Only the reader can have intervened. The previous interval was
		// consumed, so publish just this block without retrying.
		dst.Store(block.pack())
	}
}

// TakePeaks starts a fresh interval and returns the preceding one.
func (c *Controls) TakePeaks() Peaks { return unpackPeaks(c.peaks.Swap(0)) }

// One audio producer, one UI consumer, independent of PRE/POST metering.
// Positive float bits are ordered. Only a drain can interrupt the merge.
func (c *Controls) publishReduction(peak float64) {
	bits := math.Float64bits(peak)
	old := c.reductionPeak.Load()
	if !c.reductionPeak.CompareAndSwap(old, max(bits, old)) {
		c.reductionPeak.Store(bits)
	}
}

// TakeGainReductionDB drains the largest compressor attenuation before makeup.
// Convert to dB only on the reader, flooring the remaining gain at -120 dB.
func (c *Controls) TakeGainReductionDB() float64 {
	peak := math.Float64frombits(c.reductionPeak.Swap(0))
	if peak == 0 {
		return 0
	}
	return -20 * math.Log10(max(1e-6, 1-peak))
}

// FXPeaks measures each enabled insert immediately before and after it.
// Stereo channels contribute to the same maxima. Delay follows its selected
// position, excluding the outgoing tap during position changes and trails.
type FXPeaks struct {
	Compressor, Delay, Chorus, Tremolo, Drive Peaks
}

type fxMeters struct {
	compressor, delay, chorus, tremolo, drive *atomic.Uint64
}

// Keep the same receiver across unrelated edits. A callback still finishing
// the old route can only publish to the old receiver after a switch.
func (p *plan) prepareMeters(old *plan) {
	if old != nil {
		p.meters = old.meters
	}
	p.meters.compressor = meterFor(p.meters.compressor, p.FX.Compressor.Enabled)
	p.meters.drive = meterFor(p.meters.drive, p.FX.Drive.Enabled)
	p.meters.tremolo = meterFor(p.meters.tremolo, p.FX.Tremolo.Enabled)
	p.meters.chorus = meterFor(p.meters.chorus, p.FX.Chorus.Enabled)
	if old != nil && old.FX.Delay.Pre != p.FX.Delay.Pre {
		p.meters.delay = nil
	}
	p.meters.delay = meterFor(p.meters.delay, p.FX.Delay.Enabled)
}

func meterFor(prev *atomic.Uint64, enabled bool) *atomic.Uint64 {
	if !enabled {
		return nil
	}
	if prev == nil {
		return new(atomic.Uint64)
	}
	return prev
}

func (m *fxMeters) publish(v FXPeaks) {
	if v.Compressor != (Peaks{}) {
		publishPeaks(m.compressor, v.Compressor)
	}
	if v.Delay != (Peaks{}) {
		publishPeaks(m.delay, v.Delay)
	}
	if v.Drive != (Peaks{}) {
		publishPeaks(m.drive, v.Drive)
	}
	if v.Tremolo != (Peaks{}) {
		publishPeaks(m.tremolo, v.Tremolo)
	}
	if v.Chorus != (Peaks{}) {
		publishPeaks(m.chorus, v.Chorus)
	}
}

// FXReading retains the meter identities, never the Rig or its audio buffers.
type FXReading struct {
	FXPeaks
	source fxMeters
}

func (c *Controls) currentMeters() fxMeters {
	if p := c.effects.Load(); p != nil {
		return p.meters
	}
	return fxMeters{}
}

// Current hides stale readings immediately, even between UI ticks.
func (r FXReading) Current(c *Controls) FXPeaks {
	m := c.currentMeters()
	if r.source.delay != m.delay {
		r.Delay = Peaks{}
	}
	if r.source.compressor != m.compressor {
		r.Compressor = Peaks{}
	}
	if r.source.drive != m.drive {
		r.Drive = Peaks{}
	}
	if r.source.tremolo != m.tremolo {
		r.Tremolo = Peaks{}
	}
	if r.source.chorus != m.chorus {
		r.Chorus = Peaks{}
	}
	return r.FXPeaks
}

func drainMeter(m *atomic.Uint64) Peaks {
	if m == nil {
		return Peaks{}
	}
	return unpackPeaks(m.Swap(0))
}

// TakeFXPeaks starts a fresh interval for each input/output pair.
// Each pair is atomic. Independent inserts may straddle a UI tick.
func (c *Controls) TakeFXPeaks() FXReading {
	m := c.currentMeters()
	return FXReading{
		source: m,
		FXPeaks: FXPeaks{
			Compressor: drainMeter(m.compressor),
			Delay:      drainMeter(m.delay),
			Drive:      drainMeter(m.drive),
			Tremolo:    drainMeter(m.tremolo),
			Chorus:     drainMeter(m.chorus),
		},
	}
}

func blockPeak(peak float32, x []float32) float32 {
	for _, s := range x {
		if a := float32(math.Abs(float64(s))); a > peak && a <= math.MaxFloat32 {
			peak = a
		}
	}
	return peak
}

func (t delayTaps) metered(s *delayState, x, buf []float32, d Delay, enabled, live bool, levels *Peaks) bool {
	if enabled {
		levels.Input = blockPeak(levels.Input, x)
	}
	if !t.process(s, x, buf, d, enabled, live) {
		return false
	}
	if enabled {
		levels.Output = blockPeak(levels.Output, x)
	}
	return true
}
