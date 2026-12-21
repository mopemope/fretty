package wavenet

const chunk = 256

// Every row, including the last tap in a history, has space for a full
// chunk. SIMD can round up to 16 frames without touching caller buffers.
type row [chunk]float32

var mac4 func(dst *[4]row, inputs []*row, weights [][4]float32, bias *[4]float32, frames int, residual bool)
var activate func(hidden, sum []row, frames int)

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
	cols := len(m.rows)
	for i := 0; i < len(m.bias); i += 4 {
		start := i / 4 * cols
		mac4((*[4]row)(dst[i:]), m.rows, m.weights[start:start+cols], (*[4]float32)(m.bias[i:]), n, residual)
	}
}

func (m *matrix) bind(src []row) {
	for i := range m.rows {
		m.rows[i] = &src[i]
	}
}

type layer struct {
	conv, residual matrix
	history        []float32
	stride         int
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
	x := m.input[:]
	for _, cfg := range p.stacks {
		c := cfg.Channels
		s := stack{
			input:  pack(take, cfg.Input, c, 1, false),
			x:      make([]row, c),
			hidden: make([]row, c),
			sum:    make([]row, c),
			output: make([]row, max(4, cfg.Head)),
		}
		s.input.bind(x)
		x = s.x
		for _, d := range cfg.Dilations {
			// Keep short delays compact when many phases and rigs are live.
			// Leave more room between history moves for long dilations.
			span := chunk + min(7*chunk, max(chunk, 2*d))
			// Round up to an odd number of 64-byte cache lines so
			// power-of-two dilations spread channels across cache sets.
			stride := ((2*d+span+15)/16 | 1) * 16
			l := layer{
				conv:     pack(take, c, c, 3, true),
				residual: pack(take, c, c, 1, true),
				dilation: d,
				pos:      2 * d,
				stride:   stride,
				history:  make([]float32, c*stride),
			}
			l.conv.rows[3*c] = &m.input[0]
			l.residual.bind(s.hidden)
			s.layers = append(s.layers, l)
		}
		s.head = pack(take, c, cfg.Head, 1, cfg.HeadBias)
		s.head.bind(s.sum)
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
	var head []row
	for i := range m.stacks {
		s := &m.stacks[i]
		s.input.apply(s.x, n, false)
		for r := range s.sum {
			if i == 0 {
				clear(s.sum[r][:n])
			} else {
				copy(s.sum[r][:n], head[r][:n])
			}
		}
		for j := range s.layers {
			l := &s.layers[j]
			l.process(s, n)
			// The last stack only returns the accumulated head.
			if j+1 < len(s.layers) || i+1 < len(m.stacks) {
				l.residual.apply(s.x, n, true)
			}
		}
		s.head.apply(s.output, n, false)
		head = s.output
	}
	return &head[0]
}

func (l *layer) process(s *stack, n int) {
	d, c := l.dilation, len(s.x)
	pos := l.pos
	wrap := pos+chunk > l.stride
	if wrap {
		pos = 2 * d
	}
	for i := range c {
		h := l.history[i*l.stride : (i+1)*l.stride]
		if wrap {
			copy(h, h[l.pos-2*d:l.pos])
		}
		copy(h[pos:], s.x[i][:n])
		l.conv.rows[i] = (*row)(h[pos-2*d:])
		l.conv.rows[c+i] = (*row)(h[pos-d:])
		l.conv.rows[2*c+i] = (*row)(h[pos:])
	}
	l.pos = pos + n // only real frames enter the history
	l.conv.apply(s.hidden, n, false)
	activate(s.hidden, s.sum, n)
}
