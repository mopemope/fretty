package wavenet

import "math"

const chunk = 256

// Every row, including the last tap in a history, has space for a full
// chunk. SIMD can round up to eight lanes without touching caller buffers.
type row [chunk]float32

var mac4 func(dst *[4]row, inputs []*row, weights [][4]float32, frames int)

type matrix struct {
	weights [][4]float32
	bias    []float32
	rows    []*row
}

// pack transposes NAM's output/input/tap layout to tap/input groups of
// four outputs. The mono condition is the last column of the same dot.
func pack(take func(int) []float32, in, out, taps int, bias bool) matrix {
	w := take(in * out * taps)
	cols := in * taps
	// The final mono projection uses just the first of four output rows.
	m := matrix{bias: make([]float32, max(4, out))}
	if bias {
		copy(m.bias, take(out))
	}
	var mix []float32
	if taps == 3 {
		mix = take(out)
		cols++
	}
	m.rows = make([]*row, cols)
	m.weights = make([][4]float32, len(m.bias)/4*cols)
	for o := range out {
		group := m.weights[o/4*cols:]
		for k := range taps {
			for i := range in {
				group[k*in+i][o%4] = w[(o*in+i)*taps+k]
			}
		}
		if mix != nil {
			group[cols-1][o%4] = mix[o]
		}
	}
	return m
}

func (m *matrix) apply(dst []row, n int, residual bool) {
	for i, b := range m.bias {
		y := dst[i][:n]
		if residual {
			// Match NAM's rounding order: (input + bias) + dot.
			for j := range y {
				y[j] += b
			}
		} else {
			for j := range y {
				y[j] = b
			}
		}
	}
	cols := len(m.rows)
	for i := 0; i < len(m.bias); i += 4 {
		start := i / 4 * cols
		mac4((*[4]row)(dst[i:]), m.rows, m.weights[start:start+cols], n)
	}
}

func (m *matrix) project(dst, src []row, n int, residual bool) {
	for i := range m.rows {
		m.rows[i] = &src[i]
	}
	m.apply(dst, n, residual)
}

type layer struct {
	conv, residual matrix
	history        [][]float32
	pos, dilation  int
}

type stack struct {
	input, head            matrix
	layers                 []layer
	x, hidden, sum, output []row
}

// Model owns a single stream's history and scratch.
type Model struct {
	stacks []stack
	input  [1]row
	scale  float32
}

// New prepares a fresh, settled model off the audio thread.
func (p *Plan) New() *Model {
	w := p.weights
	take := func(n int) []float32 {
		block := w[:n]
		w = w[n:]
		return block
	}
	m := &Model{}
	for _, cfg := range p.stacks {
		c := cfg.Channels
		s := stack{
			input:  pack(take, cfg.Input, c, 1, false),
			x:      make([]row, c),
			hidden: make([]row, c),
			sum:    make([]row, c),
			output: make([]row, max(4, cfg.Head)),
		}
		for _, d := range cfg.Dilations {
			l := layer{
				conv:     pack(take, c, c, 3, true),
				residual: pack(take, c, c, 1, true),
				dilation: d,
				pos:      2 * d,
				history:  make([][]float32, c),
			}
			for i := range l.history {
				l.history[i] = make([]float32, 2*d+8*chunk)
			}
			s.layers = append(s.layers, l)
		}
		s.head = pack(take, c, cfg.Head, 1, cfg.HeadBias)
		m.stacks = append(m.stacks, s)
	}
	m.scale = w[0]
	for n := p.warm; n > 0; n -= chunk {
		m.run(min(n, chunk))
	}
	return m
}

// Process supports arbitrary block sizes and in-place operation.
func (m *Model) Process(in, out []float32) {
	out = out[:len(in)]
	for len(in) > 0 {
		n := min(chunk, len(in))
		copy(m.input[0][:], in[:n])
		y := m.run(n)
		for i, v := range y[:n] {
			out[i] = m.scale * v
		}
		in, out = in[n:], out[n:]
	}
}

func (m *Model) run(n int) *row {
	x := m.input[:]
	var head []row
	for i := range m.stacks {
		s := &m.stacks[i]
		s.input.project(s.x, x, n, false)
		for r := range s.sum {
			if i == 0 {
				clear(s.sum[r][:n])
			} else {
				copy(s.sum[r][:n], head[r][:n])
			}
		}
		for j := range s.layers {
			s.layers[j].process(s, &m.input[0], n)
		}
		s.head.project(s.output, s.sum, n, false)
		x, head = s.x, s.output
	}
	return &head[0]
}

func (l *layer) process(s *stack, condition *row, n int) {
	d, c := l.dilation, len(s.x)
	if l.pos+chunk > len(l.history[0]) {
		for _, h := range l.history {
			copy(h, h[l.pos-2*d:l.pos])
		}
		l.pos = 2 * d
	}
	for i, h := range l.history {
		copy(h[l.pos:], s.x[i][:n])
		for tap := range 3 {
			l.conv.rows[tap*c+i] = (*row)(h[l.pos-(2-tap)*d:])
		}
	}
	l.pos += n // only real frames enter the history
	l.conv.rows[3*c] = condition
	l.conv.apply(s.hidden, n, false)
	for i := range s.hidden {
		y, sum := s.hidden[i][:n], s.sum[i][:n]
		for t, x := range y {
			y[t] = fastTanh(x)
			sum[t] += y[t]
		}
	}
	l.residual.project(s.x, s.hidden, n, true)
}

// Both Tanh and Fasttanh use NAM's rational approximation. Keep the
// float32 operation order of vst3go/v2/pkg/dsp/nam v2.2.3 (see vst3go.LICENSE).
func fastTanh(x float32) float32 {
	abs := func(v float32) float32 { return math.Float32frombits(math.Float32bits(v) & 0x7fffffff) }
	a, square := abs(x), x*x
	num := 2.45550750702956 + 2.45550750702956*a + (0.893229853513558+0.821226666969744*a)*square
	den := 2.44506634652299 + (2.44506634652299+square)*abs(x+0.814642734961073*x*a)
	return x * num / den
}
