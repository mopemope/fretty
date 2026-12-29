package toneplan

import (
	"context"
	"fmt"
	"math"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type Comparison struct {
	Measurement
	Factor, Delay int
	ProbeFrames   int
	BeyondPeak    float64
	Tail          *Tail
	DifferenceDB  *float64
	bands         [3]float64
}

type stereo [2][]float32

// CompareRig pins one Rig once. Only two renders are needed to compare
// adjacent NAM factors. Output levels include the Rig's saved gains.
func CompareRig(p config.Preset, dry []float32, device *float64, factors []int) ([]Comparison, error) {
	return CompareRigAtTempo(p, dry, device, factors, 120)
}

func CompareRigAtTempo(p config.Preset, dry []float32, device *float64, factors []int, bpm int) ([]Comparison, error) {
	// Show checks only consume measurements inside the DI.
	return compareRig(p, dry, device, factors, bpm, 0, false)
}

// CompareRigWithTail keeps matching and factor differences on the original
// DI interval. Later echoes are measured separately, even after a pause.
func CompareRigWithTail(p config.Preset, dry []float32, device *float64, factors []int, bpm, tailMS int) ([]Comparison, error) {
	return compareRig(p, dry, device, factors, bpm, tailMS, true)
}

func compareRig(p config.Preset, dry []float32, device *float64, factors []int, bpm, tailMS int, probe bool) ([]Comparison, error) {
	measure := measureRender
	if probe {
		measure = renderWithProbe
	}
	if bpm < dsp.MinBPM || bpm > dsp.MaxBPM {
		return nil, fmt.Errorf("Invalid comparison tempo")
	}
	p, err := library.Pin(p)
	if err != nil {
		return nil, err
	}
	var results []Comparison
	var prev stereo
	var builder dsp.RigBuilder
	for _, factor := range factors {
		m, err := builder.PrepareFactor(*p.Rig, factor)
		if err != nil {
			return nil, fmt.Errorf("%dx: %w", factor, err)
		}
		if m.OversampleFactor() != factor {
			if len(results) > 0 {
				break
			}
			return nil, fmt.Errorf("Cannot use %dx without a NAM", factor)
		}
		render, err := measure(context.Background(), m, p, dry, device, bpm, tailMS)
		if err != nil {
			return nil, fmt.Errorf("%dx: %w", factor, err)
		}
		row := render.Comparison
		out := stereo{render.Audio[0][:len(dry)], render.Audio[1][:len(dry)]}
		if len(results) > 0 {
			row.DifferenceDB = difference(prev, out)
		}
		results = append(results, row)
		prev = out
	}
	return results, nil
}

func alignedRender(ctx context.Context, m *dsp.Mono, dry []float32) (stereo, error) {
	return alignedRenderTail(ctx, m, dry, 0)
}

func alignedRenderTail(ctx context.Context, m *dsp.Mono, dry []float32, tailFrames int) (stereo, error) {
	delay := m.OversampleDelay()
	frames := len(dry) + tailFrames + delay
	l, r := make([]float32, frames), make([]float32, frames)
	// Flush the fixed delay with silence so even the last input is compared.
	for i := 0; i < frames; i += 128 {
		if err := ctx.Err(); err != nil {
			return stereo{}, err
		}
		var x [128]float32
		n := min(128, frames-i)
		if i < len(dry) {
			copy(x[:n], dry[i:])
		}
		if ok, muted := m.ProcessStereoGeneration(l[i:i+n], r[i:i+n], x[:n], 0); !ok || muted {
			return stereo{}, fmt.Errorf("Rig processing failed")
		}
	}
	return stereo{l[delay:], r[delay:]}, nil
}

// Relative RMS error, without level matching. Identical outputs give -Inf.
// A silent reference has no meaningful denominator.
func difference(a, b stereo) *float64 {
	var total, diff float64
	for ch := range a {
		for i, v := range a[ch] {
			x := float64(v)
			delta := x - float64(b[ch][i])
			total += x * x
			diff += delta * delta
		}
	}
	if total == 0 {
		return nil
	}
	return new(10 * math.Log10(diff/total))
}

// MatchLoudness suggests attenuation only. Keep every matched true peak
// at or below unity, even when the quietest Rig has a large transient.
func MatchLoudness(rows []Comparison) {
	target := math.Inf(1)
	for _, r := range rows {
		if r.LUFS != nil {
			target = min(target, *r.LUFS-20*math.Log10(max(1, r.TruePeak)))
		}
	}
	for i, r := range rows {
		if r.LUFS != nil {
			rows[i].Trim = new(target - *r.LUFS)
		}
	}
}

// RenderLoop renders a saved Rig at 1x and measures the actual faded loop.
// All file access, inference and loudness processing precede device startup.
func RenderLoop(ctx context.Context, p config.Preset, dry []float32, device *float64, bpm int) ([2][]float32, Comparison, error) {
	var row Comparison
	p, err := library.Pin(p)
	if err != nil {
		return stereo{}, row, err
	}
	return renderPinnedLoop(ctx, p, dry, device, bpm, nil)
}

func renderPinnedLoop(ctx context.Context, p config.Preset, dry []float32, device *float64, bpm int, windows *diWindows) ([2][]float32, Comparison, error) {
	var row Comparison
	if err := ctx.Err(); err != nil {
		return stereo{}, row, err
	}
	m, err := p.Rig.Prepare()
	if err != nil {
		return stereo{}, row, err
	}
	m.SetDelayTempo(bpm)
	m.SetGains(p.InputDB, p.OutputDB)
	m.ApplyAutoNAM(device)
	m.SetMuted(false)
	out, err := alignedRender(ctx, m, dry)
	if err != nil {
		return stereo{}, row, err
	}
	const edge = 240
	for _, track := range out {
		for i := range track {
			track[i] *= float32(min(i, len(track)-1-i, edge)) / edge
		}
	}
	if windows == nil {
		var meter levelMeter
		meter.add(out[0], out[1])
		row.LUFS, row.TruePeak = meter.finish()
	} else {
		row.Measurement, row.bands = measureTake(out, *windows)
	}
	if !(row.TruePeak > 0 && row.TruePeak <= math.MaxFloat64) {
		return stereo{}, row, fmt.Errorf("Silent or invalid Rig output")
	}
	row.Factor, row.Delay = 1, m.OversampleDelay()
	return out, row, nil
}

// TrimLoops attenuates one or two private stereo renders in place.
// With matching disabled both sides use the same true-peak attenuation.
func TrimLoops(tracks [2][2][]float32, rows [2]Comparison, match bool) (common float64, trims [2]float64, err error) {
	count := 2
	if len(tracks[1][0]) == 0 {
		count = 1
	}
	peak := max(1, rows[0].TruePeak, rows[1].TruePeak)
	common = 20 * math.Log10(1/peak)
	if match {
		MatchLoudness(rows[:])
	}
	for i, row := range rows[:count] {
		gain := 1 / peak
		if match {
			if row.Trim == nil {
				return 0, trims, fmt.Errorf("Cannot match LUFS: use at least 400 ms of audible input")
			}
			trims[i] = *row.Trim
			gain = math.Pow(10, *row.Trim/20)
		}
		ScaleLoop(tracks[i], gain)
	}
	return common, trims, nil
}

// ScaleLoop applies a measured linear gain to a private stereo render.
func ScaleLoop(track [2][]float32, gain float64) {
	for _, channel := range track {
		for j, x := range channel {
			channel[j] = float32(float64(x) * gain)
		}
	}
}
