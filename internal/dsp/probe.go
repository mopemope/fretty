package dsp

// ProbeRig checks an offline, unmuted instance only. Each serial FIR
// extends the impulse response by len(taps)-1 samples. NAM tails may
// last longer, so this remains a smoke test.
func (m *Mono) ProbeRig() bool {
	if m.chain == nil {
		return false
	}
	var x [512]float32
	remaining := len(x)
	for i := range m.chain.stages {
		if f := m.chain.stages[i].ir; f != nil {
			remaining += len(f.taps) - 1
		}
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
