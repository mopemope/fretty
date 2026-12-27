package dsp

// PracticeTempo describes a single callback. The shortest pass exceeds the
// maximum block size, so there is at most one change. Zero means session BPM.
type PracticeTempo struct {
	BPM100, ChangeAt, Next100 int
}

// ProcessPracticeGuitar uses the same playback snapshot as ProcessStereoGuitar.
// Only the callback owns the override. It never reaches the saved Rig or click.
func (b Playback) ProcessPracticeGuitar(left, right []float32, generation uint64, tempo PracticeTempo) (bool, bool, RhythmBlock) {
	m := b.source
	if m.chain != nil {
		m.chain.practice = tempo
	}
	ok, muted, rhythm := b.ProcessStereoGuitar(left, right, left, generation)
	if m.chain != nil {
		m.chain.practice = PracticeTempo{}
	}
	return ok, muted, rhythm
}

type delayTaps struct{ first, changeAt, next int }

func (t PracticeTempo) taps(d Delay, session int) delayTaps {
	base := d.Frames(session)
	v := delayTaps{first: base, next: base}
	if t.BPM100 == 0 || !d.Enabled || d.Sync == "" {
		return v
	}
	if n, ok := d.SyncedFrames(t.BPM100); ok {
		v.first = n
	}
	if t.ChangeAt > 0 {
		v.changeAt = t.ChangeAt
		if n, ok := d.SyncedFrames(t.Next100); ok {
			v.next = n
		}
	}
	return v
}

// Split the delay only, preserving the guitar, meter and mute block boundaries.
func (v delayTaps) process(s *delayState, x, buf []float32, d Delay, enabled, live bool) bool {
	if i := v.changeAt; enabled && i > 0 && i < len(x) && v.first != v.next {
		return s.process(x[:i], buf, d, v.first, true, live) && s.process(x[i:], buf, d, v.next, true, true)
	}
	return s.process(x, buf, d, v.first, enabled, live)
}
