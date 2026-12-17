package riff

import "math"

// Synthesize a two-bar dry guitar part once, before device initialization.
// Each eighth note lasts 250 ms at 120 bpm. Negative frets are rests.
func Dry() []float32 {
	frets := [...]int{0, 0, 3, 0, 5, -1, 3, 2, 0, 0, 7, 5, 3, 2, 0, -1}
	const step = 48000 / 4
	buf := make([]float32, len(frets)*step)
	for beat, fret := range frets {
		if fret < 0 {
			continue
		}
		hz := 82.4069 * math.Exp2(float64(fret)/12)
		decay := 7.0
		if beat%2 == 1 {
			decay = 20
		}
		for i := range step {
			t := float64(i) / 48000
			phase := 2 * math.Pi * hz * t
			env := min(1, t*1000, float64(step-1-i)/480) * math.Exp(-decay*t)
			x := math.Sin(phase) + .45*math.Sin(2*phase) + .23*math.Sin(3*phase) + .15*math.Sin(5*phase)
			buf[beat*step+i] = float32(.075 * env * x)
		}
	}
	return buf
}
