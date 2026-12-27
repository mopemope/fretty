package tonemcp

import "github.com/mopemope/fretty/internal/dsp"

// Keep numeric limits in sync with the Rig editor and DSP validation.
func effectsSchema(digest object) object {
	integer := func(low, high int) object { return object{"type": "integer", "minimum": low, "maximum": high} }
	on := object{"type": "boolean", "const": true}
	flag := object{"type": "boolean"}
	mix := object{"type": "number", "exclusiveMinimum": 0, "maximum": 1}
	percent := integer(0, 100)
	return schema(object{
		"compressor": schema(object{
			"enabled": on, "threshold_db": integer(dsp.MinCompressorThresholdDB, 0),
			"ratio": integer(dsp.MinCompressorRatio, dsp.MaxCompressorRatio), "attack_ms": integer(dsp.MinAttackMS, dsp.MaxAttackMS),
			"release_ms": integer(dsp.MinCompressorReleaseMS, dsp.MaxCompressorReleaseMS), "makeup_db": integer(-dsp.MaxMakeupDB, dsp.MaxMakeupDB), "smooth": flag,
		}, "enabled", "threshold_db", "ratio", "attack_ms", "release_ms"),
		"chorus": schema(object{
			"enabled": on, "rate_hz": object{"type": "number", "minimum": dsp.MinChorusHz, "maximum": dsp.MaxChorusHz},
			"depth_percent": percent, "width_percent": percent, "mix": mix,
		}, "enabled", "rate_hz", "depth_percent", "mix"),
		"delay": schema(object{
			"enabled": on, "time_ms": integer(dsp.MinDelayMS, dsp.MaxDelayMS),
			"feedback": object{"type": "number", "minimum": 0, "maximum": dsp.MaxDelayFeedback}, "mix": mix,
			"pre": flag, "keep_dry": flag, "trails": flag, "sync": object{"type": "string", "enum": []string{"1/4", "1/8.", "1/8", "1/16"}},
		}, "enabled", "time_ms", "mix"),
		"room": schema(object{
			"id": digest, "sha256": digest, "role": object{"type": "string", "enum": []string{"room", "reverb"}}, "mix": mix,
		}, "id", "sha256", "role", "mix"),
	})
}
