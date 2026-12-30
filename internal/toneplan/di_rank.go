package toneplan

import (
	"context"
	"math"

	"github.com/mopemope/fretty/internal/config"
)

type rankTake struct {
	dry     []float32
	windows diWindows
}

// Performance is measured over the full take. Section labels from the
// synthetic riff would be misleading on arbitrary player input.
type Performance struct {
	Low      float64  `json:"low_db"`
	Mid      float64  `json:"mid_db"`
	High     float64  `json:"high_db"`
	Contrast *float64 `json:"contrast_db,omitempty"`
}

func (p Profile) rankingFeatures() Features {
	d := p.Performance
	if d == nil {
		return p.Features
	}
	// The shared bass score averages two terms. Use whole-take balance
	// alone. response skips traits without measurements.
	f := Features{Low: d.Low, PalmLow: d.Low, Mid: d.Mid, High: d.High}
	if d.Contrast != nil {
		f.Picking = *d.Contrast
	}
	return f
}

func (opts renderContext) takeProfile(ctx context.Context, preset config.Preset) (Profile, *CabLevels, error) {
	take := opts.take
	m, bands, _ := opts.renderTake(ctx, preset, take.dry, take.windows)
	if ctx.Err() != nil {
		return Profile{}, nil, cancelled
	}
	switch m.Code {
	case "ok", "clipped":
	case "silent":
		return Profile{}, nil, noSignal
	default:
		return Profile{}, nil, Unsupported
	}
	p := Profile{RenderDetails: m.RenderDetails, TruePeak: m.TruePeak, Clips: m.Left.Clips}
	var levels *CabLevels
	if len(preset.Rig.Blocks) > 1 {
		p.Clips += m.Right.Clips
		levels = cabLevels(m)
	}
	if p.clipped() {
		return p, levels, nil
	}
	if m.WindowLost || m.level() <= 0 {
		return Profile{}, nil, noSignal
	}
	// Same stereo energy normalization as relativeEnergy in DI evaluation.
	energy := m.level() * m.level() * float64(2*len(take.dry))
	for i, b := range bands {
		if b <= 0 {
			return Profile{}, nil, noSignal
		}
		bands[i] = 10 * math.Log10(b/energy)
	}
	p.Performance = &Performance{bands[0], bands[1], bands[2], m.Contrast}
	return p, levels, nil
}
