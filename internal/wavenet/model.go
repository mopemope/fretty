package wavenet

// Keep the working set of both phases small during a two-Rig fade.
// Larger callbacks are processed immediately in consecutive chunks.
const chunk = 128

// Every row, including the last tap in a history, has space for a full
// chunk. SIMD can round up to a 64-frame tile without touching caller buffers.
type row [chunk]float32

// A stack reuses the current input across residual updates. The prefix
// holds one layer's delayed samples only until its convolution finishes.
type inputRow [2 * chunk]float32

func (x *inputRow) current() *row { return (*row)(x[chunk:]) }

type matrixKernel func(dst []*row, inputs []*row, weights [][2]float32, bias []float32, frames int, residual bool)

var mac2, wideA2 matrixKernel
var activate, leakyReLU func(hidden, sum []row, frames int)

type coefficients struct {
	weights [][2]float32
	bias    []float32
}

type matrix struct {
	coefficients
	rows []*row
}

// pack transposes NAM's output/input/tap layout to tap/input groups of
// two outputs. Only the layer convolutions have a final mono mixin column.
func pack(take func(int) []float32, in, out, taps int, bias, mixin bool) coefficients {
	w := take(in * out * taps)
	cols := in * taps
	// Pad the unpaired output of a mono head or a three-channel Lite layer.
	m := coefficients{bias: make([]float32, (out+1)&^1)}
	if bias {
		copy(m.bias, take(out))
	}
	var mix []float32
	if mixin {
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

// Each output pair consumes two weights per input row. Both destination
// rows must exist even when the last output is padding.
func (m *matrix) apply(kernel matrixKernel, dst []*row, n int, residual bool) {
	kernel(dst, m.rows, m.weights, m.bias, n, residual)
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
	headHistory                *tapHistory
	activate                   func([]row, []row, int)
}

// Model owns a single stream's history and scratch.
type Model struct {
	wide   matrixKernel
	stacks []stack
	input  [1]row
	scale  float32
}

// The packed coefficients never change. Share them across phases and
// builds of this plan, but bind the row pointers separately for each model.
type packedLayer struct {
	conv, residual   coefficients
	kernel, dilation int
}

type packedStack struct {
	channels    int
	input, head coefficients
	layers      []packedLayer
	headTaps    int
}

func packLayer(take func(int) []float32, c, k, d int) packedLayer {
	return packedLayer{
		conv:     pack(take, c, c, k, true, true),
		residual: pack(take, c, c, 1, true, false),
		kernel:   k,
		dilation: d,
	}
}

// Both plan builders check the full weight count before packing.
func weightReader(w []float32) func(int) []float32 {
	return func(n int) []float32 {
		block := w[:n]
		w = w[n:]
		return block
	}
}

func packPlan(stacks []stackConfig, w []float32, warm int) *Plan {
	p := &Plan{warm: warm, stacks: make([]packedStack, 0, len(stacks))}
	take := weightReader(w)
	for _, cfg := range stacks {
		c := cfg.Channels
		s := packedStack{
			channels: c,
			input:    pack(take, cfg.Input, c, 1, false, false),
			layers:   make([]packedLayer, 0, len(cfg.Dilations)),
		}
		for _, d := range cfg.Dilations {
			s.layers = append(s.layers, packLayer(take, c, cfg.Kernel, d))
		}
		s.head = pack(take, c, cfg.Head, 1, cfg.HeadBias, false)
		p.stacks = append(p.stacks, s)
	}
	p.scale = take(1)[0]
	return p
}

// New prepares a fresh, settled model off the audio thread.
func (p *Plan) New() *Model {
	m := &Model{wide: p.wide, scale: p.scale, stacks: make([]stack, 0, len(p.stacks))}
	src := []*row{&m.input[0]}
	for _, cfg := range p.stacks {
		// mac2 writes pairs. Only real channels feed the next matrix, the
		// activation and the delay lines, so padding never enters a dot product.
		c, padded := cfg.channels, len(cfg.input.bias)
		hidden := make([]row, padded)
		s := stack{
			input:     matrix{cfg.input, src},
			layers:    make([]layer, 0, len(cfg.layers)),
			current:   make([]*row, padded),
			hidden:    hidden[:c],
			hiddenDst: rowPointers(hidden),
			sum:       make([]row, c),
			output:    rowPointers(make([]row, len(cfg.head.bias))),
		}
		x := make([]inputRow, padded)
		for i := range x {
			s.current[i] = x[i].current()
		}
		src = s.current[:c]
		for _, layerPlan := range cfg.layers {
			cols := layerPlan.kernel * c
			l := layer{
				conv:     matrix{layerPlan.conv, make([]*row, cols+1)},
				residual: matrix{layerPlan.residual, s.hiddenDst[:c]},
			}
			l.history = newTapHistory(l.conv.rows[:cols], x[:c], layerPlan.dilation, p.warm)
			l.conv.rows[cols] = &m.input[0]
			s.layers = append(s.layers, l)
		}
		s.activate = activate
		if cfg.headTaps > 1 {
			// A2 accumulates LeakyReLU outputs into a causal 16-tap head.
			s.activate = leakyReLU
			s.head = matrix{cfg.head, make([]*row, c*cfg.headTaps)}
			history := newTapHistory(s.head.rows, make([]inputRow, c), 1, p.warm)
			s.headHistory = &history
		} else {
			s.head = matrix{cfg.head, rowPointers(s.sum)}
		}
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
	// Only widen when 64-frame tiles cover the same number of frames
	// as AVX2's 32-frame tiles. All padding stays in private rows.
	kernel := mac2
	if m.wide != nil && ((n > 32 && n <= 64) || n > 96) {
		kernel = m.wide
	}
	var head []*row
	for i := range m.stacks {
		s := &m.stacks[i]
		s.input.apply(kernel, s.current, n, false)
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
			l.conv.apply(kernel, s.hiddenDst, n, false)
			s.activate(s.hidden, s.sum, n)
			// The last stack only returns the accumulated head.
			if j+1 < len(s.layers) || i+1 < len(m.stacks) {
				l.residual.apply(kernel, s.current, n, true)
			}
		}
		if h := s.headHistory; h != nil {
			for i := range s.sum {
				copy(h.x[i].current()[:n], s.sum[i][:n])
			}
			h.stage(n)
		}
		s.head.apply(kernel, s.output, n, false)
		head = s.output
	}
	return head[0]
}

// For each channel the taps run from the oldest input to the current
// one. Only layers with a span longer than one chunk move row pointers.
type tapHistory struct {
	x                  []inputRow
	rows               []*row
	data               []float32
	span, dilation     int
	cycle, stride, pos int
}

func newTapHistory(rows []*row, x []inputRow, d, warm int) tapHistory {
	channels := len(x)
	delayed := len(rows)/channels - 1
	span := delayed * d
	for i := range x {
		rows[delayed*channels+i] = x[i].current()
	}
	if span <= chunk {
		// All delayed windows fit in the prefix and current input.
		for k := range delayed {
			start := chunk - span + k*d
			for i := range x {
				rows[k*channels+i] = (*row)(x[i][start:])
			}
		}
		return tapHistory{x: x, data: make([]float32, channels*span), span: span}
	}

	// Round the full delay up to whole chunks and reserve one incoming
	// chunk so it cannot overwrite the oldest tap. Offset successive
	// channels by an extra cache line to spread accesses across sets.
	cycle := ((span+chunk-1)/chunk + 1) * chunk
	stride := cycle + chunk + 16
	return tapHistory{
		x:        x,
		rows:     rows[:delayed*channels],
		data:     make([]float32, channels*stride),
		cycle:    cycle,
		stride:   stride,
		span:     span,
		dilation: d,
		// Start the oldest tap at zero after silent prewarming. Delays
		// divisible by chunk then need no copies on full-block wraps.
		pos: (span + cycle - warm%cycle) % cycle,
	}
}

func (t *tapHistory) stage(n int) {
	x, span := t.x, t.span
	if t.cycle == 0 {
		for i := range x {
			window := x[i][chunk-span:]
			old := t.data[i*span : (i+1)*span]
			copy(window[:span], old)
			// Save the next history before the residual update
			// overwrites this input. Partial blocks retain older samples.
			copy(old, window[n:n+span])
		}
		return
	}

	rows, c := t.rows, len(x)
	// Long delays use a ring. Copy just the part of a window that
	// crosses the boundary, never the whole delay.
	pos := t.pos
	offset := pos - span
	if offset < 0 {
		offset += t.cycle
	}
	// All channels wrap at the same frame. Mirror enough for the
	// furthest crossing of any delayed window.
	readOver := 0
	for len(rows) > 0 {
		for i := range c {
			rows[i] = (*row)(t.data[i*t.stride+offset:])
		}
		rows = rows[c:]
		readOver = max(readOver, offset+n-t.cycle)
		offset += t.dilation
		if offset >= t.cycle {
			offset -= t.cycle
		}
	}
	writeOver := pos + n - t.cycle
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
	}
	t.pos += n
	if t.pos >= t.cycle {
		t.pos -= t.cycle
	}
}
