package dsp

// ProbeRig checks an offline, unmuted instance only. Each serial FIR
// extends the impulse response by len(taps)-1 samples. NAM tails may
// last longer, so this remains a smoke test.
func (m *Mono) ProbeRig() bool {
	if m.chain == nil {
		return false
	}
	var x [512]float32
	var left, right int
	if b := m.chain.mixer; b != nil {
		left, right = len(b.left.delay), len(b.right.delay)
	}
	for i := range m.chain.stages {
		if f := m.chain.stages[i].ir; f != nil {
			if i < m.chain.splitAt || !m.chain.stages[i].right {
				left += f.length - 1
			}
			if i < m.chain.splitAt || m.chain.stages[i].merged || m.chain.stages[i].right {
				right += f.length - 1
			}
		}
	}
	remaining := len(x) + 2*m.OversampleDelay() + max(left, right)
	if p := m.effects.Load(); p != nil {
		if p.shift != nil {
			remaining += pitchHistory
		}
		remaining += p.FX.warmup(m.DelayTempo())
	}
	x[0] = .25
	for remaining > 0 {
		n := min(len(x), remaining)
		if !m.Process(x[:n], x[:n]) {
			return false
		}
		clear(x[:n])
		remaining -= n
	}
	return true
}
