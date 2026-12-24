package toneplan

import (
	"context"
	"errors"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

type ReferenceInfo struct {
	Input    string  `json:"input"`
	Channels int     `json:"channels"`
	Seconds  float64 `json:"seconds"`
}

// Reference retains measurements only for the target. No path or target
// samples are needed after startup. An optional paired DI is CLI-only.
type Reference struct {
	info    ReferenceInfo
	target  matchSignal
	dry     []float32
	windows diWindows
}

// measureTake returns sums of squared samples while level() is RMS.
// Put both sums on the same time basis before relativeEnergy compares them.
func (a *matchSignal) scaleDuration(inputFrames, targetFrames int) {
	for i := range a.bands {
		a.bands[i] *= float64(inputFrames) / float64(targetFrames)
	}
}

func LoadReference(path, dryPath string) (*Reference, error) {
	planes, err := dsp.ReadReference(path)
	if err != nil {
		return nil, err
	}
	n := len(planes[0])
	ref := &Reference{info: ReferenceInfo{Input: "synthetic", Channels: len(planes), Seconds: float64(n) / recording.Rate}, dry: evaluationRiff()}
	if dryPath != "" {
		dry, err := dsp.ReadDI(dryPath)
		if err != nil {
			return nil, errors.New("Use a 48 kHz mono dry WAV up to 30 seconds.")
		}
		if len(dry) != n {
			return nil, errors.New("Use the same start and frame count for the dry and reference WAVs.")
		}
		analysis, w := analyzeDI(dry)
		var meter levelMeter
		meter.add(dry, dry)
		_, peak := meter.finish()
		if analysis.Active == 0 || peak >= 1 {
			return nil, errors.New("Use audible, unclipped dry audio.")
		}
		ref.dry, ref.windows, ref.info.Input = dry, w, "paired_di"
	}
	out := stereo{planes[0], planes[len(planes)-1]}
	ref.target.m, ref.target.bands = measureTake(out, ref.windows)
	if !ref.target.usable() {
		return nil, errors.New("Check the reference WAV for silence, lost playing dynamics or true peaks at or above full scale.")
	}
	ref.target.scaleDuration(len(ref.dry), n)
	return ref, nil
}

// Match accepts one base plan. File selection never comes from JSON.
func (ref *Reference) Match(ctx context.Context, data []byte) Result {
	var req struct {
		Base PlanSpec `json:"base"`
	}
	if Decode(data, &req) != nil || req.Base.Version == 0 {
		return Failure(Invalid)
	}
	_, c, err := catalog(ctx, "")
	if err != nil {
		return Failure(err)
	}
	return ref.search(ctx, c, req.Base)
}

func (ref *Reference) search(ctx context.Context, c *library.Catalog, base PlanSpec) Result {
	r := Result{Version: 1, Code: "ok"}
	if ref.info.Input == "synthetic" {
		r.Hints = []string{"The synthetic phrase may differ from the reference performance. Treat gain and EQ as approximate."}
	}
	return (matchRequest{Base: base}).fit(ctx, c, ref.dry, ref.windows, r, ref)
}
