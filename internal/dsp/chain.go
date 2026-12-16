package dsp

import (
	"fmt"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

type Block struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"`
	Role   string  `json:"role"`
	File   string  `json:"file"`
	Size   string  `json:"size,omitempty"`
	InDB   int     `json:"in_db"`
	OutDB  int     `json:"out_db"`
	Mix    float32 `json:"mix"`
	Bypass bool    `json:"bypass"`
}

type Rig struct {
	Blocks []Block `json:"blocks"`
}

type stage struct {
	model        *nam.Model
	ir           *fir
	in, out, mix float32
	bypass       bool
}

type chain struct {
	stages []stage
	dry    [512]float32
}

func (r Rig) Prepare() (*Mono, error) {
	if len(r.Blocks) < 1 || len(r.Blocks) > 8 {
		return nil, fmt.Errorf("blocks は1〜8個が必要です")
	}
	c := &chain{}
	seen := map[string]bool{}
	for _, b := range r.Blocks {
		if b.ID == "" || seen[b.ID] || b.InDB < MinGainDB || b.InDB > MaxGainDB || b.OutDB < MinGainDB || b.OutDB > MaxGainDB || !finite(b.Mix) || b.Mix < 0 || b.Mix > 1 {
			return nil, fmt.Errorf("block %q: ID、gain または mix が不正です", b.ID)
		}
		seen[b.ID] = true
		s := stage{in: coefficients[b.InDB-MinGainDB], out: coefficients[b.OutDB-MinGainDB], mix: b.Mix, bypass: b.Bypass}
		switch b.Kind {
		case "nam":
			size := b.Size
			if size == "" {
				size = "default"
			}
			m, err := LoadSizedNAM(b.File, size)
			if err != nil {
				return nil, fmt.Errorf("%q: %w", b.ID, err)
			}
			s.model = m.model
		case "ir":
			if b.Size != "" {
				return nil, fmt.Errorf("%q: IR に size は指定できません", b.ID)
			}
			data, err := readAsset(b.File, 1<<20, fmt.Errorf("IR が1 MiBを超えています"))
			if err != nil {
				return nil, err
			}
			taps, err := decodeIR(data)
			if err != nil {
				return nil, fmt.Errorf("%q: %w", b.ID, err)
			}
			s.ir = newFIR(taps)
		default:
			return nil, fmt.Errorf("%q: kind は nam または ir です", b.ID)
		}
		c.stages = append(c.stages, s)
	}
	return &Mono{chain: c, dryGain: 1}, nil
}

func (m *Mono) wet(x []float32) bool {
	if m.chain == nil {
		m.model.Process(x, x)
		return true
	}
	for len(x) > 0 {
		n := min(len(x), 512)
		if !m.chain.process(x[:n]) {
			return false
		}
		x = x[n:]
	}
	return true
}

func (c *chain) process(x []float32) bool {
	for i := range c.stages {
		s := &c.stages[i]
		if s.bypass {
			continue
		}
		if s.mix != 1 {
			copy(c.dry[:], x)
		}
		if s.in != 1 {
			for j := range x {
				x[j] *= s.in
				if !finite(x[j]) {
					return false
				}
			}
		}
		if s.ir != nil {
			s.ir.process(x)
		} else {
			s.model.Process(x, x)
		}
		for j, v := range x {
			if !finite(v) {
				return false
			}
			if s.mix != 1 {
				v = v*s.mix + c.dry[j]*(1-s.mix)
			}
			x[j] = v * s.out
			if !finite(x[j]) {
				return false
			}
		}
	}
	return true
}
