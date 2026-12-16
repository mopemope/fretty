package dsp

import "fmt"

// Mixer is fixed when the Rig is prepared. Pan and Balance are percentages.
type Mixer struct {
	Left    Lane `json:"left"`
	Right   Lane `json:"right"`
	Balance int  `json:"balance"`
}

type Lane struct {
	Pan          int  `json:"pan"`
	Solo         bool `json:"solo"`
	Invert       bool `json:"invert"`
	DelaySamples int  `json:"delay_samples"`
}

func (m Mixer) validate() error {
	if m.Balance < -100 || m.Balance > 100 {
		return fmt.Errorf("balance は -100〜100 です")
	}
	for _, b := range []Lane{m.Left, m.Right} {
		if b.Pan < -100 || b.Pan > 100 || b.DelaySamples < 0 || b.DelaySamples > 4800 {
			return fmt.Errorf("pan は -100〜100、delay_samples は 0〜4800 です")
		}
	}
	return nil
}

type laneState struct {
	delay       []float32
	pos, filled int
	l, r        float32
}

type branchMixer struct {
	left, right laneState
	muted       bool
}

func (m Mixer) prepare() *branchMixer {
	compile := func(b Lane, otherSolo bool) laneState {
		if otherSolo && !b.Solo {
			return laneState{}
		}
		// Linear pan preserves the sum when folded to mono. Balance trims
		// the opposite output after panning; fold both into the matrix.
		gain := float32(1)
		if b.Invert {
			gain = -1
		}
		return laneState{
			delay: make([]float32, b.DelaySamples),
			l:     gain * float32(100-b.Pan) / 200 * float32(100-max(0, m.Balance)) / 100,
			r:     gain * float32(100+b.Pan) / 200 * float32(100+min(0, m.Balance)) / 100,
		}
	}
	return &branchMixer{left: compile(m.Left, m.Right.Solo), right: compile(m.Right, m.Left.Solo)}
}

func (s *laneState) push(x float32) float32 {
	if len(s.delay) == 0 {
		return x
	}
	y := s.delay[s.pos]
	if s.filled < len(s.delay) {
		s.filled++
		y = 0
	}
	s.delay[s.pos] = x
	s.pos++
	if s.pos == len(s.delay) {
		s.pos = 0
	}
	return y
}

func (m *branchMixer) process(left, right []float32) bool {
	for i := range left {
		l, r := m.left.push(left[i]), m.right.push(right[i])
		left[i], right[i] = l*m.left.l+r*m.right.l, l*m.left.r+r*m.right.r
		if !finite(left[i]) || !finite(right[i]) {
			return false
		}
	}
	return true
}

// WarmupSamples is the input history to fill before fading into a fresh Rig.
// It covers the explicitly buffered effects, not latency inherent in assets.
func (m *Mono) WarmupSamples() int {
	if m.chain == nil {
		return 0
	}
	n := 0
	if m.chain.pitch != nil {
		n = pitchHistory
	}
	if b := m.chain.mixer; b != nil {
		n += max(len(b.left.delay), len(b.right.delay))
	}
	return n
}
