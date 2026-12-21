package wavenet

// Keep the working set of both phases small during a two-Rig fade.
// Larger callbacks are processed immediately in consecutive chunks.
const chunk = 128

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
	history        tapHistory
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
			l := layer{
				conv:     pack(take, c, c, 3, true),
				residual: pack(take, c, c, 1, true),
			}
			l.history = newTapHistory(l.conv.rows[:3*c], d, p.warm)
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
			l.history.stage(s.x, n)
			l.conv.apply(s.hidden, n, false)
			activate(s.hidden, s.sum, n)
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

// Each channel provides three contiguous windows delayed by 2d, d and 0.
// rows aliases the convolution inputs, excluding the mono condition.
type tapHistory struct {
	rows          []*row
	data          []float32
	cycle, stride int
	pos, dilation int
}

func newTapHistory(rows []*row, d, warm int) tapHistory {
	channels := len(rows) / 3
	if 2*d <= chunk {
		// One chunk can replace the entire delay. Keep just a prefix
		// and one input row, and bind the fixed tap addresses once.
		stride := 2*d + chunk
		data := make([]float32, channels*stride)
		for i := range channels {
			h := data[i*stride : (i+1)*stride]
			rows[i] = (*row)(h)
			rows[channels+i] = (*row)(h[d:])
			rows[2*channels+i] = (*row)(h[2*d:])
		}
		return tapHistory{rows: rows, data: data, stride: stride, dilation: d}
	}

	// Round two delays up to whole chunks and reserve one incoming
	// chunk so it cannot overwrite the oldest tap. Offset successive
	// channels by an extra cache line to spread accesses across sets.
	cycle := ((2*d+chunk-1)/chunk + 1) * chunk
	stride := cycle + chunk + 16
	return tapHistory{
		rows:     rows,
		data:     make([]float32, channels*stride),
		cycle:    cycle,
		stride:   stride,
		dilation: d,
		// Start the oldest tap at zero after silent prewarming. Delays
		// divisible by chunk then need no copies on full-block wraps.
		pos: (2*d + cycle - warm%cycle) % cycle,
	}
}

func (t *tapHistory) stage(x []row, n int) {
	rows, d, c := t.rows, t.dilation, len(x)
	if t.cycle == 0 {
		// The last 2d valid samples start at the previous block length,
		// even if that block was shorter than the delay.
		for i := range c {
			h := t.data[i*t.stride : (i+1)*t.stride]
			copy(h[:2*d], h[t.pos:])
			if n == chunk {
				*rows[2*c+i] = x[i]
			} else {
				copy(h[2*d:], x[i][:n])
			}
		}
		t.pos = n
		return
	}

	// Long delays use a ring. Copy just the part of a window that
	// crosses the boundary, never the whole delay.
	pos := t.pos
	oldest, middle := pos-2*d, pos-d
	if oldest < 0 {
		oldest += t.cycle
	}
	if middle < 0 {
		middle += t.cycle
	}
	writeOver := pos + n - t.cycle
	readOver := max(oldest, middle) + n - t.cycle
	for i := range c {
		h := t.data[i*t.stride : (i+1)*t.stride]
		copy(h[pos:], x[i][:n])
		if writeOver > 0 {
			// A wrapping write also covers any wrapping delayed tap.
			copy(h, h[t.cycle:t.cycle+writeOver])
		} else if readOver > 0 {
			copy(h[t.cycle:], h[:readOver])
		}
		rows[i] = (*row)(h[oldest:])
		rows[c+i] = (*row)(h[middle:])
		rows[2*c+i] = (*row)(h[pos:])
	}
	t.pos += n
	if t.pos >= t.cycle {
		t.pos -= t.cycle
	}
}
