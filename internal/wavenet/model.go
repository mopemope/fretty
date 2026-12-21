package wavenet

// Keep the working set of both phases small during a two-Rig fade.
// Larger callbacks are processed immediately in consecutive chunks.
const chunk = 128

// Every row, including the last tap in a history, has space for a full
// chunk. SIMD can round up to 32 frames without touching caller buffers.
type row [chunk]float32

// A stack reuses the current input across residual updates. The prefix
// holds one layer's delayed samples only until its convolution finishes.
type inputRow [2 * chunk]float32

func (x *inputRow) current() *row { return (*row)(x[chunk:]) }

var mac2 func(dst []*row, inputs []*row, weights [][2]float32, bias []float32, frames int, residual bool)
var activate func(hidden, sum []row, frames int)

type coefficients struct {
	weights [][2]float32
	bias    []float32
}

type matrix struct {
	coefficients
	rows []*row
}

// pack transposes NAM's output/input/tap layout to tap/input groups of
// two outputs. The mono condition is the last column of the same dot.
func pack(take func(int) []float32, in, out, taps int, bias bool) coefficients {
	w := take(in * out * taps)
	cols := in * taps
	// The final mono projection uses just the first of two output rows.
	m := coefficients{bias: make([]float32, max(2, out))}
	if bias {
		copy(m.bias, take(out))
	}
	var mix []float32
	if taps == 3 {
		mix = take(out)
		cols++
	}
	m.weights = make([][2]float32, len(m.bias)/2*cols)
	for o := range out {
		group := m.weights[o/2*cols:]
		for k := range taps {
			for i := range in {
				group[k*in+i][o%2] = w[(o*in+i)*taps+k]
			}
		}
		if mix != nil {
			group[cols-1][o%2] = mix[o]
		}
	}
	return m
}

func rowPointers(data []row) []*row {
	rows := make([]*row, len(data))
	for i := range data {
		rows[i] = &data[i]
	}
	return rows
}

// pack pads the mono projection to a pair. All other output widths
// are multiples of four. Each pair consumes two weights per input row.
func (m *matrix) apply(dst []*row, n int, residual bool) {
	mac2(dst, m.rows, m.weights, m.bias, n, residual)
}

type layer struct {
	conv, residual matrix
	history        tapHistory
}

type stack struct {
	input, head                matrix
	layers                     []layer
	current, hiddenDst, output []*row
	hidden, sum                []row
}

// Model owns a single stream's history and scratch.
type Model struct {
	stacks []stack
	input  [1]row
	scale  float32
}

// The packed coefficients never change. Share them across phases and
// builds of this plan, but bind the row pointers separately for each model.
type packedLayer struct {
	conv, residual coefficients
	dilation       int
}

type packedStack struct {
	input, head coefficients
	layers      []packedLayer
}

func packPlan(stacks []stackConfig, w []float32, warm int) *Plan {
	p := &Plan{warm: warm, stacks: make([]packedStack, 0, len(stacks))}
	take := func(n int) []float32 {
		block := w[:n]
		w = w[n:]
		return block
	}
	for _, cfg := range stacks {
		c := cfg.Channels
		s := packedStack{
			input:  pack(take, cfg.Input, c, 1, false),
			layers: make([]packedLayer, 0, len(cfg.Dilations)),
		}
		for _, d := range cfg.Dilations {
			s.layers = append(s.layers, packedLayer{
				conv:     pack(take, c, c, 3, true),
				residual: pack(take, c, c, 1, true),
				dilation: d,
			})
		}
		s.head = pack(take, c, cfg.Head, 1, cfg.HeadBias)
		p.stacks = append(p.stacks, s)
	}
	p.scale = w[0]
	return p
}

// New prepares a fresh, settled model off the audio thread.
func (p *Plan) New() *Model {
	m := &Model{scale: p.scale, stacks: make([]stack, 0, len(p.stacks))}
	src := []*row{&m.input[0]}
	for _, cfg := range p.stacks {
		c := len(cfg.input.bias)
		s := stack{
			input:   matrix{cfg.input, src},
			layers:  make([]layer, 0, len(cfg.layers)),
			current: make([]*row, c),
			hidden:  make([]row, c),
			sum:     make([]row, c),
			output:  rowPointers(make([]row, len(cfg.head.bias))),
		}
		x := make([]inputRow, c)
		for i := range x {
			s.current[i] = x[i].current()
		}
		s.hiddenDst = rowPointers(s.hidden)
		src = s.current
		for _, layerPlan := range cfg.layers {
			l := layer{
				conv:     matrix{layerPlan.conv, make([]*row, 3*c+1)},
				residual: matrix{layerPlan.residual, s.hiddenDst},
			}
			l.history = newTapHistory(l.conv.rows[:3*c], x, layerPlan.dilation, p.warm)
			l.conv.rows[3*c] = &m.input[0]
			s.layers = append(s.layers, l)
		}
		s.head = matrix{cfg.head, rowPointers(s.sum)}
		m.stacks = append(m.stacks, s)
	}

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
	var head []*row
	for i := range m.stacks {
		s := &m.stacks[i]
		s.input.apply(s.current, n, false)
		for r := range s.sum {
			if i == 0 {
				clear(s.sum[r][:n])
			} else {
				copy(s.sum[r][:n], head[r][:n])
			}
		}
		for j := range s.layers {
			l := &s.layers[j]
			l.history.stage(n)
			l.conv.apply(s.hiddenDst, n, false)
			activate(s.hidden, s.sum, n)
			// The last stack only returns the accumulated head.
			if j+1 < len(s.layers) || i+1 < len(m.stacks) {
				l.residual.apply(s.current, n, true)
			}
		}
		s.head.apply(s.output, n, false)
		head = s.output
	}
	return head[0]
}

// Each channel provides three contiguous windows delayed by 2d, d and 0.
// Only the long delays need to move the two delayed input pointers.
type tapHistory struct {
	x             []inputRow
	rows          []*row
	data          []float32
	cycle, stride int
	pos, dilation int
}

func newTapHistory(rows []*row, x []inputRow, d, warm int) tapHistory {
	channels := len(x)
	for i := range x {
		rows[2*channels+i] = x[i].current()
	}
	if 2*d <= chunk {
		// The two delayed windows straddle the prefix and current input.
		// Only their previous 2d samples need private storage per layer.
		for i := range x {
			rows[i] = (*row)(x[i][chunk-2*d:])
			rows[channels+i] = (*row)(x[i][chunk-d:])
		}
		return tapHistory{x: x, data: make([]float32, channels*2*d), dilation: d}
	}

	// Round two delays up to whole chunks and reserve one incoming
	// chunk so it cannot overwrite the oldest tap. Offset successive
	// channels by an extra cache line to spread accesses across sets.
	cycle := ((2*d+chunk-1)/chunk + 1) * chunk
	stride := cycle + chunk + 16
	return tapHistory{
		x:        x,
		rows:     rows[:2*channels],
		data:     make([]float32, channels*stride),
		cycle:    cycle,
		stride:   stride,
		dilation: d,
		// Start the oldest tap at zero after silent prewarming. Delays
		// divisible by chunk then need no copies on full-block wraps.
		pos: (2*d + cycle - warm%cycle) % cycle,
	}
}

func (t *tapHistory) stage(n int) {
	x, d := t.x, t.dilation
	if t.cycle == 0 {
		for i := range x {
			window := x[i][chunk-2*d:]
			old := t.data[i*2*d : (i+1)*2*d]
			copy(window[:2*d], old)
			// Save the last 2d real samples before the residual update
			// overwrites this input. Partial blocks retain older samples.
			copy(old, window[n:n+2*d])
		}
		return
	}

	rows, c := t.rows, len(x)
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
		// The wrap scratch keeps a complete row writable at any
		// position. Avoid a variable-length copy for a full chunk.
		if n == chunk {
			*(*row)(h[pos:]) = *x[i].current()
		} else {
			copy(h[pos:], x[i].current()[:n])
		}
		if writeOver > 0 {
			// A wrapping write also covers any wrapping delayed tap.
			copy(h, h[t.cycle:t.cycle+writeOver])
		} else if readOver > 0 {
			copy(h[t.cycle:], h[:readOver])
		}
		rows[i] = (*row)(h[oldest:])
		rows[c+i] = (*row)(h[middle:])
	}
	t.pos += n
	if t.pos >= t.cycle {
		t.pos -= t.cycle
	}
}
