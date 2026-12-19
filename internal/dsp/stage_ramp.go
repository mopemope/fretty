package dsp

// Both channels start each block with the same ramps. Only the left
// (or single branch) render advances the persistent state.
type stageRamp struct {
	in, out     gainRamp
	mix, target float32
	remaining   int
}

func (r *stageRamp) set(a *blockParams, mix float32, live bool) {
	if !live || r.in.target != a.in {
		r.in.set(a.in, live)
	}
	if !live || r.out.target != a.out {
		r.out.set(a.out, live)
	}
	if !live {
		r.mix, r.target, r.remaining = mix, mix, 0
	} else if r.target != mix {
		r.target, r.remaining = mix, fadeSamples
	}
}

func (r *stageRamp) needsDry() bool { return r.target != 1 || r.remaining != 0 }

func (r *stageRamp) nextMix() float32 {
	if r.remaining > 0 {
		r.mix += (r.target - r.mix) / float32(r.remaining)
		r.remaining--
		if r.remaining == 0 {
			r.mix = r.target
		}
	}
	return r.mix
}

func (r *stageRamp) input(x []float32, correction float32) bool {
	if r.in.remaining == 0 {
		return scale(x, r.in.target*correction)
	}
	for i := range x {
		x[i] *= r.in.next() * correction
		if !finite(x[i]) {
			return false
		}
	}
	return true
}
