package riff

import "math"

const Rate = 48000

type Section struct {
	Name       string
	Start, End int
}

// Sections returns half-open frame ranges in the four-second test phrase.
func Sections() []Section {
	return []Section{
		{"soft", 0, Rate / 2},
		{"hard", Rate / 2, Rate},
		{"palm", Rate, 3 * Rate / 2},
		{"bright", 3 * Rate / 2, 2 * Rate},
		{"chord", 2 * Rate, 13 * Rate / 4},
		{"silence", 13 * Rate / 4, 4 * Rate},
	}
}

// Extended keeps the loop duration and changes one stimulus at a time.
// The final rest exposes bias, gate behavior and delayed reflections.
func Extended() []float32 {
	buf := make([]float32, 4*Rate)
	play := func(dst []float32, hz, level, decay float64, partials int) {
		for i := range dst {
			t := float64(i) / Rate
			phase := 2 * math.Pi * hz * t
			env := min(1, t*1000, float64(len(dst)-1-i)/480) * math.Exp(-decay*t)
			var x float64
			for k := 1; k <= partials; k++ {
				x += math.Sin(phase*float64(k)) / float64(k)
			}
			dst[i] += float32(level * x * env)
		}
	}
	for _, s := range Sections() {
		x := buf[s.Start:s.End]
		switch s.Name {
		case "soft":
			play(x, 110, .018, 5, 6)
		case "hard":
			play(x, 110, .18, 5, 6)
		case "palm":
			play(x, 110, .18, 28, 6)
		case "bright":
			play(x, 659.255, .1, 5, 20)
		case "chord":
			for j, hz := range []float64{98, 123.471, 146.832, 196, 246.942, 391.995} {
				play(x[j*Rate/100:], hz, .035, 2.5, 6)
			}
		}
	}
	return buf
}
