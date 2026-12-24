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
