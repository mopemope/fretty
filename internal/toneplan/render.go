package toneplan

import (
	"context"
	"fmt"
	"math"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

const MaxTailMS = 5000

type Tail struct {
	TruePeak float64 `json:"true_peak"`
	EndPeak  float64 `json:"end_peak"`
	FullPeak float64 `json:"full_true_peak"`
	Clips    int     `json:"clip_samples"`
}

// Render retains the unfaded, uncompensated-in-level stereo signal. The
// Comparison covers just the original DI, independently of the tail length.
type Render struct {
	Comparison
	Audio       [2][]float32
	Added       [2]int
	Corrections []dsp.Correction
	InputTrim   string
}

func RenderRig(ctx context.Context, p config.Preset, dry []float32, device *float64, factor, bpm, tailMS int) (Render, error) {
	if err := ctx.Err(); err != nil {
		return Render{}, err
	}
	p, err := library.Pin(p)
	if err != nil {
		return Render{}, err
	}
	m, err := new(dsp.RigBuilder).PrepareFactor(*p.Rig, factor)
	if err != nil {
		return Render{}, err
	}
	if m.OversampleFactor() != factor {
		return Render{}, fmt.Errorf("Cannot use %dx without a NAM", factor)
	}
	return renderWithProbe(ctx, m, p, dry, device, bpm, tailMS)
}

// Probe one further delay interval on the same aligned processor. The
// comparison, exported samples and full-program meters end before this.
func renderWithProbe(ctx context.Context, m *dsp.Mono, p config.Preset, dry []float32, device *float64, bpm, tailMS int) (Render, error) {
	result, err := measureRender(ctx, m, p, dry, device, bpm, tailMS)
	if err != nil {
		return Render{}, err
	}
	if err := result.probeDelay(ctx, m, p.Rig.FX.Delay, bpm); err != nil {
		return Render{}, err
	}
	return result, nil
}

func (row *Measurement) probeDelay(ctx context.Context, m *dsp.Mono, d dsp.Delay, bpm int) error {
	if !d.Enabled || d.Mix == 0 {
		return nil
	}
	row.ProbeFrames = d.Frames(bpm)
	var left, right [128]float32
	var stats channelStats
	for offset := 0; offset < row.ProbeFrames; offset += len(left) {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(len(left), row.ProbeFrames-offset)
		if ok, muted := m.ProcessStereoGeneration(left[:n], right[:n], nil, 0); !ok || muted {
			return fmt.Errorf("Rig processing failed beyond render end")
		}
		for i := range n {
			stats.add(left[i])
			stats.add(right[i])
		}
	}
	if stats.nonFinite != 0 {
		return fmt.Errorf("Non-finite output beyond render end")
	}
	row.BeyondPeak = stats.peak
	return ctx.Err()
}

func measureRender(ctx context.Context, m *dsp.Mono, p config.Preset, dry []float32, device *float64, bpm, tailMS int) (Render, error) {
	if len(dry) == 0 || bpm < dsp.MinBPM || bpm > dsp.MaxBPM || tailMS < 0 || tailMS > MaxTailMS {
		return Render{}, fmt.Errorf("Invalid render input, tempo or tail")
	}
	m.SetDelayTempo(bpm)
	m.SetGains(p.InputDB, p.OutputDB)
	m.ApplyAutoNAM(device)
	m.SetMuted(false)
	out, err := alignedRenderTail(ctx, m, dry, tailMS*48)
	if err != nil {
		return Render{}, err
	}
	n := len(dry)
	var stats stereoStats
	stats.add(out[0][:n], out[1][:n])
	row := Comparison{Measurement: stats.result(), Factor: m.OversampleFactor(), Delay: m.OversampleDelay()}
	if row.Code == "non_finite" {
		return Render{}, fmt.Errorf("Non-finite output")
	}
	var meter levelMeter
	meter.add(out[0][:n], out[1][:n])
	// Finish drains the interpolation history. Keep it intact in the full
	// meter to catch intersample peaks that straddle the DI/tail boundary.
	main := meter
	row.LUFS, row.TruePeak = main.finish()
	if tailMS > 0 {
		if err := row.meterTail(meter, stereo{out[0][n:], out[1][n:]}); err != nil {
			return Render{}, err
		}
	}
	result := Render{Comparison: row, Audio: out, InputTrim: m.InputTrimLabel()}
	result.Added[0], result.Added[1] = m.Alignment()
	for i := range p.Rig.Blocks {
		result.Corrections = append(result.Corrections, m.Correction(i))
	}
	return result, ctx.Err()
}

func (row *Measurement) meterTail(meter levelMeter, out stereo) error {
	meter.add(out[0], out[1])
	_, fullPeak := meter.finish()
	var tailMeter levelMeter
	tailMeter.add(out[0], out[1])
	_, peak := tailMeter.finish()
	var end, tail channelStats
	for _, ch := range out {
		for _, v := range ch {
			tail.add(v)
		}
		for _, v := range ch[max(0, len(ch)-2400):] {
			end.add(v)
		}
	}
	if tail.nonFinite != 0 {
		return fmt.Errorf("Non-finite tail")
	}
	row.Tail = &Tail{TruePeak: peak, FullPeak: fullPeak, EndPeak: end.peak, Clips: tail.clips}
	return nil
}

// MonoDB compares (L+R)/2 with the RMS of both channels. Silence has
// no reference level, whereas complete cancellation is negative infinity.
func (m Measurement) MonoDB() *float64 {
	if m.level() == 0 {
		return nil
	}
	return new(20 * math.Log10(m.MonoRMS/m.level()))
}

type MixerCheck struct {
	MonoBands dsp.MonoBands
	Measurement
	Mix   dsp.Mixer
	Added [2]int
}

// CheckMixer compares both timing choices with both polarities of one
// lane. Never infer a preferred setting from correlation alone.
func CheckMixer(ctx context.Context, p config.Preset, mix dsp.Mixer, right bool, dry []float32, device *float64, bpm int) ([4]MixerCheck, error) {
	var rows [4]MixerCheck
	if err := ctx.Err(); err != nil {
		return rows, err
	}
	p, err := library.Pin(p)
	if err != nil {
		return rows, err
	}
	var builder dsp.RigBuilder
	for i := range rows {
		if err := ctx.Err(); err != nil {
			return rows, err
		}
		candidate := mix
		if i&1 != 0 {
			candidate.AutoAlign = !candidate.AutoAlign
		}
		if i&2 != 0 {
			lane := &candidate.Left
			if right {
				lane = &candidate.Right
			}
			lane.Invert = !lane.Invert
		}
		p.Rig.Mixer = &candidate
		m, err := builder.PrepareFactor(*p.Rig, 1)
		if err != nil {
			return rows, err
		}
		render, err := measureRender(ctx, m, p, dry, device, bpm, 0)
		if err != nil {
			return rows, err
		}
		var meter dsp.MonoMeter
		for j := 0; j < len(dry); j += 2048 {
			if err := ctx.Err(); err != nil {
				return rows, err
			}
			end := min(j+2048, len(dry))
			meter.Add(render.Audio[0][j:end], render.Audio[1][j:end])
		}
		rows[i] = MixerCheck{MonoBands: meter.Finish(), Measurement: render.Measurement, Mix: candidate, Added: render.Added}
	}
	return rows, nil
}
