package dsp

// Oversample the memoryless clipper only. Tone, Tight and the crossfade
// stay at 48 kHz. Each side of an edit owns independent filter history.
type clipLane struct {
	filter *doubleNAM
	gain   float64
	audio  [512]float32
}

func newClipLane() *clipLane {
	l := new(clipLane)
	l.filter = newDoubleNAM(l, l, false)
	return l
}

func (l *clipLane) Process(in, out []float32) {
	for i, x := range in {
		out[i] = float32(saturate(l.gain * float64(x)))
	}
}

func (l *clipLane) render(v *driveVoice, src, dry []float32) []float32 {
	p := v.params
	if p.mix == 0 {
		return dry
	}
	y := l.audio[:len(src)]
	l.gain = p.gain
	if p.tight.b0 != 0 {
		for i, x := range src {
			y[i] = float32(v.pre(float64(x)))
		}
		src = y
	}
	l.filter.Process(src, y)
	for i, x := range y {
		y[i] = float32(v.blend(float64(dry[i]), float64(x)*p.level))
	}
	return y
}

type driveHQ struct {
	a, b  *clipLane
	delay laneState
	dry   [512]float32
}

func newDriveHQ() *driveHQ {
	return &driveHQ{a: newClipLane(), b: newClipLane(), delay: laneState{delay: make([]float32, namDelay)}}
}

func (q *driveHQ) align(dst, src []float32) {
	for i, x := range src {
		dst[i] = q.delay.push(x)
	}
}

// Prime an incoming voice with the preceding dry block so a live edit
// doesn't fade toward a silent resampler for the first 48 frames.
func (q *driveHQ) prime(l *clipLane, v *driveVoice) {
	l.filter.resetFilters()
	n := q.delay.filled
	if n == 0 || v.params.mix == 0 {
		return
	}
	for i := range n {
		q.dry[i] = q.delay.delay[(q.delay.pos+namDelay-n+i)%namDelay]
	}
	l.render(v, q.dry[:n], q.dry[:n])
}

func (q *driveHQ) process(s *driveState, x []float32, p driveParams, enabled, live bool) {
	if !enabled || p.mix == 0 {
		p = driveParams{}
	}
	if !live {
		*s = driveState{current: driveVoice{params: p}}
		q.prime(q.a, &s.current)
	} else if s.remaining > 0 && p == s.current.params {
		s.current, s.next = s.next, s.current
		q.a, q.b = q.b, q.a
		s.remaining = fadeSamples - s.remaining
	}
	for len(x) > 0 {
		if s.remaining == 0 && s.current.params != p {
			s.next = driveVoice{params: p}
			if s.next.follow(&s.current) {
				// Reuse the previous high-pass output for the FIR pre-roll.
				// The interpolator retains twice the input, newest first.
				up := &q.a.filter.up
				n := q.delay.filled
				for i := range n {
					q.dry[i] = up.samples[up.pos+n-1-i] * .5
				}
				q.b.filter.resetFilters()
				s.next.params.tight = biquad{}
				q.b.render(&s.next, q.dry[:n], q.dry[:n])
				s.next.params.tight = p.tight
			} else {
				q.prime(q.b, &s.next)
			}
			s.remaining = fadeSamples
		}
		n := len(x)
		if s.remaining > 0 {
			n = min(n, s.remaining)
		}
		dry := q.dry[:n]
		q.align(dry, x[:n])
		a := q.a.render(&s.current, x[:n], dry)
		if s.remaining == 0 {
			copy(x, a)
			return
		}
		b := q.b.render(&s.next, x[:n], dry)
		for i := range n {
			s.remaining--
			x[i] = b[i] + (a[i]-b[i])*float32(s.remaining)/fadeSamples
		}
		if s.remaining == 0 {
			s.current = s.next
			q.a, q.b = q.b, q.a
		}
		x = x[n:]
	}
}

// Keep the gain history for every frame in flight, including across
// mid-ramp retargets. Allocate all buffers during Rig preparation.
type gainDelay struct {
	values []float32
	pos    int
}

func newGainDelay(n int) *gainDelay {
	return &gainDelay{values: make([]float32, n)}
}

// IN and amp drive precede this stage's resampler. Wet trim and OUT
// follow it. IR channels share the same fixed upstream latency.
func (s *stage) prepareGainDelays(delay int) {
	g := &s.ramp
	if delay > 0 {
		g.in.delay = newGainDelay(delay)
		if s.model != nil {
			g.drive.delay = newGainDelay(delay)
		}
		if s.second != nil {
			s.second.inDelay.values = make([]float32, delay)
			s.second.outDelay.values = make([]float32, delay)
		}
	}
	if s.resampler != nil {
		delay += namDelay
	}
	if delay > 0 {
		g.out.delay = newGainDelay(delay)
		if s.model != nil {
			g.wetTrim.delay = newGainDelay(delay)
		}
	}
}

// A stereo IR uses IN and OUT only. Its right side must read the same
// buffered gains without advancing the persistent left-side histories.
func (s *irChannel) otherRamp(r *stageRamp) stageRamp {
	other := *r
	if d := r.in.delay; d != nil && r.in.remaining > 0 {
		copy(s.inDelay.values, d.values)
		s.inDelay.pos = d.pos
		other.in.delay = &s.inDelay
	}
	if d := r.out.delay; d != nil && r.out.remaining > 0 {
		copy(s.outDelay.values, d.values)
		s.outDelay.pos = d.pos
		other.out.delay = &s.outDelay
	}
	return other
}

// Mix and bypass must start on the same frame as the delayed gains.
// Split a stage only at an actual change, even for short callbacks.
type stageBlend struct {
	mix          float32
	bypass, fade bool
}

type blendDelay struct {
	ready          bool
	last           stageBlend
	remaining, pos int
	values         [namDelay]stageBlend
}

func (d *blendDelay) next(want stageBlend, n int, muted bool) (stageBlend, int) {
	if muted || !d.ready {
		d.ready, d.last, d.remaining = !muted, want, 0
		return want, n
	}
	if d.remaining == 0 {
		if d.last == want {
			return want, n
		}
		for i := range d.values {
			d.values[i] = d.last
		}
	}
	if d.last != want {
		d.remaining, d.last = namDelay, want
	}
	first := d.values[d.pos]
	i := 0
	for i < n && d.remaining > 0 && d.values[d.pos] == first {
		d.values[d.pos] = want
		d.pos = (d.pos + 1) % namDelay
		d.remaining--
		i++
	}
	return first, i
}
