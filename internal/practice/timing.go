package practice

import "math"

const (
	msFrames     = Rate / 1000
	MaxLatencyMS = 200
)

// CaptureInput retains only 1 ms peaks of the selected PRE channel. Keep
// bins private to each lap, even when the boundary splits a millisecond.
// Like Capture, this runs before Mix advances the shared cursor.
func (b Block) CaptureInput(x []float32) {
	if !b.Taking() || b.paused {
		return
	}
	run := b.run
	t := run.takes
	x = x[min(len(x), len(run.lead)-run.count):]
	for lap, pos := run.lap-1, run.pos; lap < TakeCount && len(x) > 0; lap, pos = lap+1, 0 {
		n := min(len(x), t.frames-pos)
		for i, sample := range x[:n] {
			if sample < 0 {
				sample = -sample
			}
			j := (pos + i) / msFrames
			// A muted callback can see the plan before unmute without
			// advancing its cursor. Overwrite those provisional peaks
			// as each bin starts, even if the new block is shorter.
			if (pos+i)%msFrames == 0 {
				t.peaks[lap][j] = 0
			}
			if sample > t.peaks[lap][j] && sample <= math.MaxFloat32 {
				t.peaks[lap][j] = sample
			}
		}
		x = x[n:]
	}
}

type Pick struct {
	Frame  int     // nearest grid position in the source WAV
	Offset float64 // playback milliseconds, positive is late
}

type Timing struct {
	Hits         []Pick
	Mean, Spread float64
}

// Timing runs on the control side. A is beat one on each lap. Subtract
// measured round-trip latency in playback time before mapping to the source.
func (t *Takes) Timing(latencyMS, divisions int) (out [TakeCount]Timing) {
	if latencyMS < 0 || latencyMS > MaxLatencyMS || (divisions != 1 && divisions != 2 && divisions != 4) {
		return
	}
	s := t.settings
	step := float64(60*Rate*100) / float64(s.BPM*s.Speed*divisions)
	last := -Rate
	var envelope float32
	for lap := range t.Count() {
		for j, peak := range t.peaks[lap] {
			frame := lap*t.frames + j*msFrames
			// A sharp rise above a decaying peak, with a -60 dBFS
			// floor and 32 ms lockout to reject ringing and string noise.
			attack := peak >= .001 && peak > envelope*1.8 && frame-last >= 32*msFrames
			envelope = max(peak, envelope*.96)
			if !attack {
				continue
			}
			last = frame
			corrected := frame - latencyMS*msFrames
			if corrected < 0 {
				// The measured input belongs to the count-in or pre-roll.
				continue
			}
			i := corrected / t.frames
			local := float64(corrected - i*t.frames)
			grid := math.Round(local/step) * step
			// At the wrap the next downbeat can be closer than the
			// last subdivision, including for non-integral beat counts.
			if grid > float64(t.frames) || float64(t.frames)-local < math.Abs(grid-local) {
				grid = float64(t.frames)
			}
			hit := Pick{
				Frame:  min(s.B-1, s.A+int(math.Round(grid*float64(s.Speed)/100))),
				Offset: (local - grid) / msFrames,
			}
			row := &out[i]
			row.Hits = append(row.Hits, hit)
			row.Mean += hit.Offset
		}
	}
	for i := range out {
		row := &out[i]
		if n := float64(len(row.Hits)); n > 0 {
			row.Mean /= n
			for _, hit := range row.Hits {
				d := hit.Offset - row.Mean
				row.Spread += d * d
			}
			row.Spread = math.Sqrt(row.Spread / n)
		}
	}
	return out
}
