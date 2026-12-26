package dsp

// BPM is always quarter notes. In click mode the two drum pattern bits
// select this grid. The zero value keeps existing 4/4 settings.
type beatGrid struct {
	name                      string
	beats, group, subdivision int
}

var grids = [...]beatGrid{{"4/4", 4, 4, 1}, {"3/4", 3, 3, 1}, {"6/8", 6, 3, 2}}

func gridIndex(name string) int {
	if name == "" {
		return 0
	}
	for i, g := range grids {
		if name == g.name {
			return i
		}
	}
	return -1
}

func MeterBeats(name string) int {
	if i := gridIndex(name); i >= 0 {
		return grids[i].beats
	}
	return 0
}

func NextMeter(name string) string {
	if i := gridIndex(name) + 1; i > 0 && i < len(grids) {
		return grids[i].name
	}
	return ""
}

func (c *Controls) SetClick(bpm int, meter string) {
	i := gridIndex(meter)
	if i < 0 {
		c.SetMetronome(0)
		return
	}
	c.setRhythm(bpm, uint32(i)*patternUnit)
}
