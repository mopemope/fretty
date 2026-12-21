package toneplan

import "math"

// ITU-R BS.1770-5, Annexes 1 and 2. Offline stereo at 48 kHz only.
type levelMeter struct {
	channels [2]levelChannel
	frames   int
	energy   [4]float64
	blocks   []float64
}

type levelChannel struct {
	shelf, high [2]float64
	history     [12]float64
	peak        float64
}

func (c *levelChannel) weighted(x float64) float64 {
	y := 1.53512485958697*x + c.shelf[0]
	c.shelf[0] = -2.69169618940638*x + 1.69065929318241*y + c.shelf[1]
	c.shelf[1] = 1.19839281085285*x - .73248077421585*y
	z := y + c.high[0]
	c.high[0] = -2*y + 1.99004745483398*z + c.high[1]
	c.high[1] = y - .99007225036621*z
	return z * z
}

// The other two interpolation phases are the time reversals of these.
// Include sample peaks too, so trim advice never ignores a clipped sample.
var phases = [2][12]float64{
	{.001708984375, .010986328125, -.0196533203125, .033203125, -.0594482421875, .1373291015625, .97216796875, -.102294921875, .047607421875, -.026611328125, .014892578125, -.00830078125},
	{-.0291748046875, .029296875, -.0517578125, .089111328125, -.16650390625, .465087890625, .77978515625, -.2003173828125, .1015625, -.0582275390625, .0330810546875, -.0189208984375},
}

func (c *levelChannel) interpolate(x float64) {
	c.peak = max(c.peak, math.Abs(x))
	copy(c.history[1:], c.history[:])
	c.history[0] = x
	for i := range phases {
		var a, b float64
		for j, v := range c.history {
			a += v * phases[i][j]
			b += v * phases[i][11-j]
		}
		c.peak = max(c.peak, math.Abs(a), math.Abs(b))
	}
}

func (m *levelMeter) add(left, right []float32) {
	// Four consecutive 100 ms slices per block, 75% overlap.
	const hop = 4800
	for i, x := range left {
		for ch, v := range [2]float64{float64(x), float64(right[i])} {
			c := &m.channels[ch]
			c.interpolate(v)
			m.energy[3] += c.weighted(v)
		}
		m.frames++
		if m.frames%hop == 0 {
			if m.frames >= 4*hop {
				e := m.energy
				m.blocks = append(m.blocks, (e[0]+e[1]+e[2]+e[3])/(4*hop))
			}
			copy(m.energy[:], m.energy[1:])
			m.energy[3] = 0
		}
	}
}

func integrated(blocks []float64) *float64 {
	threshold := math.Pow(10, (-70+.691)/10)
	var mean float64
	for range 2 {
		var sum, n float64
		for _, power := range blocks {
			if power > threshold {
				sum += power
				n++
			}
		}
		if n == 0 {
			return nil
		}
		mean = sum / n
		threshold = max(threshold, mean/10)
	}
	return new(-.691 + 10*math.Log10(mean))
}

func (m *levelMeter) finish() (*float64, float64) {
	// Drain only the interpolation FIR. Do not pad the loudness interval.
	for i := range m.channels {
		for range 11 {
			m.channels[i].interpolate(0)
		}
	}
	return integrated(m.blocks), max(m.channels[0].peak, m.channels[1].peak)
}
