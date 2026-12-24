package dsp

// Fade only the switch. Keep the gate's envelope, including its short
// attack on a new note, independent of the fade.
type gateSwitch struct {
	envelope    gateState
	wet         int
	initialized bool
}

func (g *gateSwitch) apply(x, dry []float32, p gateParams, enabled bool) {
	target := 0
	if enabled {
		target = fadeSamples
	}
	if !g.initialized {
		g.wet = target
		g.initialized = true
	}
	if g.wet == target {
		if enabled {
			g.envelope.process(x, p)
		}
		return
	}
	distance := g.wet
	if enabled {
		distance = fadeSamples - g.wet
	}
	n := min(len(x), distance)
	copy(dry[:n], x[:n])
	if enabled {
		g.envelope.process(x, p)
	} else {
		g.envelope.process(x[:n], p)
	}
	for i := range n {
		if enabled {
			g.wet++
		} else {
			g.wet--
		}
		mix := float32(g.wet) / fadeSamples
		x[i] = x[i]*mix + dry[i]*(1-mix)
	}
	if !enabled && g.wet == 0 {
		g.envelope = gateState{}
	}
}
