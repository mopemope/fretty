package dsp

import "math"

// Peaks contains absolute sample maxima before input gain and after output mute.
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
	old := c.peaks.Load()
	prev := unpackPeaks(old)
	merged := Peaks{max(prev.Input, block.Input), max(prev.Output, block.Output), prev.RhythmLimited || block.RhythmLimited}
	if !c.peaks.CompareAndSwap(old, merged.pack()) {
		// Only TakePeaks can have intervened. The previous interval was
		// consumed, so publish just this block without retrying.
		c.peaks.Store(block.pack())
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
