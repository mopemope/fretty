package tui

import "github.com/mopemope/fretty/internal/dsp"

type fxPreset struct {
	name string
	fx   dsp.FX
}

// Built-ins are independent of the writable bank. Recall copies just the
// selected effect and keeps the session tempo. Compressor makeup starts at unity.
var factoryPresets = [len(fxNames)][4]fxPreset{
	{
		delayPreset("Slapback", 90, "", .15, .20),
		delayPreset("Rock Solo", 380, "", .35, .25),
		delayPreset("Dotted Eighth", 375, "1/8.", .35, .28),
		delayPreset("Ambient", 500, "1/4", .65, .40),
	},
	{
		compressorPreset("Clean Sustain", -24, 4, 12, 220),
		compressorPreset("Funk Tight", -16, 5, 3, 60),
		compressorPreset("Country Pick", -22, 6, 20, 100),
		compressorPreset("Gentle Leveling", -14, 2, 25, 250),
	},
	{
		chorusPreset("Classic Clean", .8, 40, .30, 0),
		chorusPreset("Wide Chorus", .5, 65, .45, 100),
		chorusPreset("Subtle Shimmer", 1.2, 18, .18, 0),
		chorusPreset("Deep Modulation", 2, 80, .50, 0),
	},
	{
		drivePreset("Warm Edge", 9, 3000, -9, 70),
		drivePreset("Bright Push", 12, 11000, -10, 85),
		drivePreset("Thick Crunch", 20, 4100, -15, 100),
		drivePreset("Parallel Dirt", 28, 5000, -16, 45),
	},
	{
		tremoloPreset("Slow Swell", 1.2, 55, 0),
		tremoloPreset("Vintage Pulse", 4.5, 45, 30),
		tremoloPreset("Deep Chop", 6, 100, 100),
		tremoloPreset("Fast Flutter", 10, 25, 10),
	},
}

func tremoloPreset(name string, rate float64, depth, shape int) fxPreset {
	return fxPreset{name, dsp.FX{Tremolo: dsp.Tremolo{Enabled: true, Rate: rate, Depth: depth, Shape: shape}}}
}

func drivePreset(name string, gain, tone, level, mix int) fxPreset {
	return fxPreset{name, dsp.FX{Drive: dsp.Drive{Enabled: true, GainDB: gain, ToneHz: tone, LevelDB: level, Mix: mix}}}
}

func delayPreset(name string, ms int, sync string, feedback, mix float32) fxPreset {
	return fxPreset{name, dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: ms, Sync: sync, Feedback: feedback, Mix: mix}}}
}

func compressorPreset(name string, threshold, ratio, attack, release int) fxPreset {
	return fxPreset{name, dsp.FX{Compressor: dsp.Compressor{Enabled: true, Threshold: threshold, Ratio: ratio, Attack: attack, Release: release}}}
}

func chorusPreset(name string, rate float64, depth int, mix float32, width int) fxPreset {
	return fxPreset{name, dsp.FX{Chorus: dsp.Chorus{Enabled: true, Rate: rate, Depth: depth, Mix: mix, Width: width}}}
}
