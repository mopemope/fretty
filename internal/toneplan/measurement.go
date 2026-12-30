package toneplan

import (
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// RenderSettings belong to one comparison. Never embed them in a plan,
// change the saved Rig or inherit a previous request's settings.
type RenderSettings struct {
	BPM     *int  `json:"bpm,omitzero"`
	Drive2x *bool `json:"drive_2x,omitzero"`
}

func (opts RenderSettings) validRender() bool {
	return opts.BPM == nil || *opts.BPM >= dsp.MinBPM && *opts.BPM <= dsp.MaxBPM
}

// Report the actual tap after subdivision rounding. The plan's time_ms
// remains the fallback for unsynced playback.
func (opts RenderSettings) delayFrames(d dsp.Delay) int {
	if opts.BPM == nil || !d.Enabled {
		return 0
	}
	return d.Frames(*opts.BPM)
}

func (opts RenderSettings) report() *RenderSettings {
	if opts == (RenderSettings{}) {
		return nil
	}
	return &opts
}

func (opts RenderSettings) prepare(p config.Preset) (*library.Ready, error) {
	if opts.Drive2x != nil {
		rig := *p.Rig
		rig.Drive2x = *opts.Drive2x
		p.Rig = &rig
	}
	if opts.BPM != nil {
		return library.PrepareAtTempo(p, *opts.BPM)
	}
	return library.Prepare(p)
}
