package dsp

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

type Block struct {
	SHA256  string   `json:"sha256,omitempty"`
	Author  string   `json:"author,omitempty"`
	Source  string   `json:"source,omitempty"`
	License string   `json:"license,omitempty"`
	Tags    []string `json:"tags,omitempty"`

	EQ             EQ      `json:"eq,omitzero"`
	Normalize      bool    `json:"normalize"`
	Calibrate      bool    `json:"calibrate,omitzero"`
	SendCalibrated bool    `json:"send_calibrated,omitzero"`
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	Role           string  `json:"role"`
	File           string  `json:"file"`
	Size           string  `json:"size,omitempty"`
	InDB           int     `json:"in_db"`
	OutDB          int     `json:"out_db"`
	Mix            float32 `json:"mix"`
	Bypass         bool    `json:"bypass"`
}

type Rig struct {
	Gate      Gate     `json:"gate"`
	Master    Master   `json:"master"`
	FullScale *float64 `json:"-"`
	Blocks    []Block  `json:"blocks"`
}

type stage struct {
	active bool

	model      namProcessor
	ir         *fir
	pre, post  equalizer
	correction float32
	input      float32
}

// Only the last IR may expand mono into stereo. Its input and pre-EQ
// are shared, while each output owns its FIR, post-EQ and master history.
type stereoTail struct {
	ir           *fir
	post, master equalizer
	scratch      [512]float32 // right output for mono-only callers
}

type chain struct {
	right  *stereoTail
	gate   gateState
	master equalizer
	stages []stage
	dry    [512]float32
}

// ReadAsset checks the same bytes that will be decoded, including bypassed stages.
func (b Block) ReadAsset() ([]byte, string, error) {
	var data []byte
	var err error
	switch b.Kind {
	case "nam":
		data, err = readNAM(b.File)
	case "ir":
		data, err = readAsset(b.File, 1<<20, fmt.Errorf("IR が1 MiBを超えています"))
	default:
		return nil, "", fmt.Errorf("kind は nam または ir です")
	}
	if err != nil {
		return nil, "", err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if b.SHA256 != "" && !strings.EqualFold(b.SHA256, digest) {
		return nil, "", fmt.Errorf("SHA256 不一致: %q が変更されています", b.File)
	}
	return data, digest, nil
}

func (r Rig) Prepare() (*Mono, error) {
	if len(r.Blocks) < 1 || len(r.Blocks) > 8 {
		return nil, fmt.Errorf("blocks は1〜8個が必要です")
	}
	c := &chain{}
	seen := map[string]bool{}
	e := Edit{Gate: r.Gate, Master: r.Master}
	if e.Gate == (Gate{}) {
		e.Gate = DefaultGate()
	}
	mono := &Mono{chain: c, dryGain: 1}
	for index, b := range r.Blocks {
		if b.ID == "" || seen[b.ID] {
			return nil, fmt.Errorf("block ID %q が空または重複しています", b.ID)
		}
		seen[b.ID] = true
		if b.EQ == (EQ{}) {
			b.EQ = DefaultEQ()
		}
		e.Blocks[index] = BlockEdit{b.InDB, b.OutDB, b.Mix, b.Bypass, b.EQ}
		var s stage
		var info NAMInfo
		data, _, err := b.ReadAsset()
		if err != nil {
			return nil, fmt.Errorf("%q: %w", b.ID, err)
		}
		switch b.Kind {
		case "nam":
			size := b.Size
			if size == "" {
				size = "default"
			}
			m, err := NewSizedNAM(data, size)
			if err != nil {
				return nil, fmt.Errorf("%q: %w", b.ID, err)
			}
			s.model = m.model
			info = m.info
		case "ir":
			if b.Size != "" {
				return nil, fmt.Errorf("%q: IR に size は指定できません", b.ID)
			}
			taps, err := decodeIR(data)
			if err != nil {
				return nil, fmt.Errorf("%q: %w", b.ID, err)
			}
			s.ir = newFIR(taps[0])
			if len(taps) == 2 {
				if index != len(r.Blocks)-1 {
					return nil, fmt.Errorf("%q: ステレオ IR は最終段にのみ配置できます", b.ID)
				}
				c.right = &stereoTail{ir: newFIR(taps[1])}
			}
		default:
			return nil, fmt.Errorf("%q: kind は nam または ir です", b.ID)
		}
		if b.SendCalibrated {
			found := false
			for _, later := range r.Blocks[index+1:] {
				if later.Kind == "nam" {
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("%q: 後続 NAM が必要です", b.ID)
			}
		}
		adj, err := b.correction(info, r.FullScale)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", b.ID, err)
		}
		mono.corrections[index] = adj
		s.input, s.correction = float32(linear(adj.Input)), float32(linear(adj.Output))
		c.stages = append(c.stages, s)
	}
	p, err := e.compile(len(r.Blocks))
	if err != nil {
		return nil, err
	}
	mono.effects.Store(p)
	return mono, nil
}

func (m *Mono) wet(x, right []float32) bool {
	if m.chain == nil {
		m.model.Process(x, x)
		return true
	}
	p := m.effects.Load()
	for len(x) > 0 {
		n := min(len(x), 512)
		var r []float32
		if right != nil {
			r, right = right[:n], right[n:]
		}
		if !m.chain.process(x[:n], r, p) {
			return false
		}
		x = x[n:]
	}
	return true
}

func (c *chain) process(x, right []float32, p *plan) bool {
	if p.Gate.Enabled {
		c.gate.process(x, p.gate)
	} else {
		c.gate = gateState{}
	}
	for i := range c.stages {
		s, b, a := &c.stages[i], &p.Blocks[i], &p.params[i]
		stereo := c.right != nil && i == len(c.stages)-1
		if b.Bypass {
			if stereo {
				if s.active {
					clear(c.right.ir.history)
					c.right.post = equalizer{}
				}
				copy(right, x)
			}
			if !s.bypass(c.dry[:len(x)]) {
				return false
			}
			continue
		}
		s.active = true
		if b.Mix != 1 {
			copy(c.dry[:], x)
		}
		if !scale(x, a.in*s.input) || !s.pre.process(x, &a.pre) {
			return false
		}
		if stereo {
			copy(right, x)
			c.right.ir.process(right)
			if !finishStage(right, c.dry[:len(x)], &c.right.post, a, b.Mix, s.correction) {
				return false
			}
		}
		if s.ir != nil {
			s.ir.process(x)
		} else {
			s.model.Process(x, x)
		}
		if !finishStage(x, c.dry[:len(x)], &s.post, a, b.Mix, s.correction) {
			return false
		}
	}
	return c.master.process(x, &p.master) && (c.right == nil || c.right.master.process(right, &p.master))
}

func finishStage(x, dry []float32, post *equalizer, a *blockParams, mix, correction float32) bool {
	if !scale(x, correction) || !post.process(x, &a.post) {
		return false
	}
	for j, v := range x {
		if !finite(v) {
			return false
		}
		if mix != 1 {
			v = v*mix + dry[j]*(1-mix)
		}
		x[j] = v * a.out
		if !finite(x[j]) {
			return false
		}
	}
	return true
}

func scale(x []float32, gain float32) bool {
	if gain != 1 {
		for i := range x {
			x[i] *= gain
			if !finite(x[i]) {
				return false
			}
		}
	}
	return true
}
func (c *Controls) Correction(i int) Correction { return c.corrections[i] }

// Drop pending FIR and EQ tails when a block leaves the signal path.
// A previously active NAM must keep advancing with silence, even when
// muted. Rebuilding or resetting it in the callback would allocate.
func (s *stage) bypass(scratch []float32) bool {
	if s.active {
		s.active = false
		s.pre, s.post = equalizer{}, equalizer{}
		if s.ir != nil {
			clear(s.ir.history)
		}
	}
	if s.model != nil {
		clear(scratch)
		s.model.Process(scratch, scratch)
		for _, v := range scratch {
			if !finite(v) {
				return false
			}
		}
	}
	return true
}
