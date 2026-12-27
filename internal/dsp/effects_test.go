package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestGateEnvelope(t *testing.T) {
	e := Edit{Gate: Gate{Enabled: true, Threshold: -20, Hold: 1, Release: 1, Range: 40}}
	p, err := e.compile(0)
	if err != nil {
		t.Fatal(err)
	}
	var g gateState
	run := func(v float32, n int) {
		for range n {
			g.process([]float32{v}, p.gate)
		}
	}
	run(.2, 10)
	run(.08, 100)
	if !g.open || g.gain != 1 {
		t.Fatal(g)
	}
	run(.01, 48)
	if !g.open {
		t.Fatal(g)
	}
	run(.01, 24)
	if g.open || math.Abs(g.gain-.505) > 1e-6 {
		t.Fatal(g)
	}
	run(.01, 48)
	if g.gain != .01 {
		t.Fatal(g)
	}
	run(.08, 100)
	if g.open {
		t.Fatal(g)
	}
	run(.5, 100)
	if g.gain != 1 {
		t.Fatal(g)
	}
}

func TestCorrection(t *testing.T) {
	device, input, output, loud := 10., 7., 8., -23.
	info := NAMInfo{InputLevelDBu: &input, OutputLevelDBu: &output, Loudness: &loud}
	b := Block{Kind: "nam", Calibrate: true, SendCalibrated: true}
	if c, err := b.correction(info, &device); err != nil || c != (Correction{3, -2}) {
		t.Fatal(c, err)
	}
	if _, err := b.correction(info, nil); err == nil {
		t.Fatal("missing device")
	}
	b.Normalize = true
	if _, err := b.correction(info, &device); err == nil {
		t.Fatal("double")
	}
	b.SendCalibrated = false
	if c, err := b.correction(info, &device); err != nil || c.Output != 5 {
		t.Fatal(c, err)
	}
	for _, l := range []*float64{nil, new(math.NaN()), new(-60.), new(1.)} {
		info.Loudness = l
		if _, err := b.correction(info, &device); err == nil {
			t.Fatal(l)
		}
	}
}

func TestEQResponse(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		hz, want float64
	}{{"bell", 1000, 6}, {"low_shelf", 50, 6}, {"high_shelf", 10000, 6}, {"low_cut", 100, -40}, {"high_cut", 10000, -43}} {
		var f filters
		if err := f.add(Band{tc.kind, 1000, 6, math.Sqrt(.5), true}); err != nil {
			t.Fatal(err)
		}
		b := bank{filters: f}
		var sum float64
		for i := range 9600 {
			v := b.tick(math.Sin(float64(i) * 2 * math.Pi * tc.hz / 48000))
			if i >= 4800 {
				sum += v * v
			}
		}
		db := 10 * math.Log10(sum/2400)
		if !(math.Abs(db-tc.want) < .6) {
			t.Fatal(tc, db)
		}
	}
	var e equalizer
	for i := range 200 {
		var f filters
		if err := f.add(Band{"bell", []float64{20, 20000}[i%2], 15, 10, true}); err != nil {
			t.Fatal(err)
		}
		x := tone(17)
		if !e.process(x, &f) {
			t.Fatal(i)
		}
		for _, v := range x {
			if math.Abs(float64(v)) > 10 {
				t.Fatal(v)
			}
		}
	}
}

func TestRigMixAndPosition(t *testing.T) {
	const path = "../nam/testdata/synthetic.nam"
	input := tone(512)
	run := func(b Block) []float32 {
		m, err := (Rig{Blocks: []Block{b}}).Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		out := make([]float32, len(input))
		if !m.Process(out, input) {
			t.Fatal("fault")
		}
		return out
	}
	b := Block{ID: "amp", Kind: "nam", File: path, Mix: 1, EQ: DefaultEQ()}
	wet := run(b)
	b.EQ.Bands[2].Enabled = true
	if !slices.Equal(wet, run(b)) {
		t.Fatal("flat EQ")
	}
	b.OutDB = -20
	for _, mix := range []float32{0, .5, 1} {
		b.Mix = mix
		for i, v := range run(b) {
			if v != (mix*wet[i]+(1-mix)*input[i])*.1 {
				t.Fatal(mix, i)
			}
		}
	}
	b.Bypass = true
	if !slices.Equal(input, run(b)) {
		t.Fatal("bypass")
	}
	b.Bypass = false
	b.EQ.Bands[2].DB = 12
	post := run(b)
	b.EQ.Position = "pre"
	pre := run(b)
	if slices.Equal(post, pre) {
		t.Fatal("EQ position")
	}
}

func TestConcurrentEffects(t *testing.T) {
	m, err := (Rig{Blocks: []Block{{ID: "a", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1}}}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 300 {
			v := m.Settings()
			v.Master.Middle = i % 15
			v.Blocks[0].AmpTone = AmpTone{Presence: i%13 - 6, Resonance: 6 - i%13}
			v.FX = v.FX.WithDefaults()
			v.FX.Delay.Enabled, v.FX.Delay.Pre = true, i%4 == 0
			v.FX.Delay.TimeMS = 10 + i
			v.FX.Chorus.Enabled = i%2 == 0
			v.FX.Compressor.Enabled = true
			m.SetDelayTempo(60 + i%100)
			if i%30 == 0 {
				v.Pitch = Pitch{Semitones: -(i / 30 % 3), Mix: 1}
			}
			v.Blocks[0].EQ.Bands[0].Enabled = i%2 == 0
			v.Blocks[0].Bypass = i%5 == 0
			if err := m.UpdateLiveEffects(v); err != nil {
				t.Error(err)
			}
		}
	}()
	in, out := tone(128), make([]float32, 128)
	for range 300 {
		if !m.Process(out, in) {
			t.Fatal("fault")
		}
	}
	<-done
	if a := testing.AllocsPerRun(100, func() { m.Process(out, in) }); a != 0 {
		t.Fatal(a)
	}
}

// A new target during the first fade must start at the next sample after
// that fade, independent of how the backend divides the same input.
func TestEQQueuedEdit(t *testing.T) {
	var boost, cut filters
	for f, db := range map[*filters]float64{&boost: 12, &cut: -12} {
		if err := f.add(Band{"bell", 440, db, 1, true}); err != nil {
			t.Fatal(err)
		}
	}
	render := func(step int) []float32 {
		var e equalizer
		x := tone(640)
		for i := range x {
			x[i] /= 8
		}
		if !e.process(x[:1], &filters{}) || !e.process(x[1:65], &boost) {
			t.Fatal("prime")
		}
		for i := 65; i < len(x); i += step {
			if !e.process(x[i:min(i+step, len(x))], &cut) {
				t.Fatal("process")
			}
		}
		if e.remaining != 0 || e.active.filters != cut {
			t.Fatal("queued edit did not settle")
		}
		return x
	}
	ref := render(1)
	for _, step := range []int{17, 64, 128, 256, 512} {
		got := render(step)
		var peak float64
		for i, v := range got {
			peak = max(peak, math.Abs(float64(v-ref[i])))
		}
		if peak != 0 {
			t.Errorf("block %d: peak difference %g", step, peak)
		}
	}
}

func TestMasterEditPreservesDC(t *testing.T) {
	rig := Rig{Master: Master{DC: true}, Blocks: []Block{
		{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1},
	}}
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	// Let the 10 Hz high-pass settle on the synthetic NAM's constant bias.
	x := make([]float32, 48000)
	if !m.Process(x, nil) || math.Abs(float64(x[len(x)-1])) > 1e-8 {
		t.Fatal("DC did not settle")
	}
	e := m.Settings()
	e.Master.Treble++
	if err := m.UpdateEffects(e); err != nil {
		t.Fatal(err)
	}
	if !m.Process(x[:4800], nil) {
		t.Fatal("fault")
	}
	// Allow less than one float32 unit of roundoff at full scale.
	peak := max(slices.Max(x[:4800]), -slices.Min(x[:4800]))
	t.Logf("peak after Treble edit: %g", peak)
	if peak > 1e-8 {
		t.Fatal("DC returned during EQ edit")
	}
	m.SetMuted(true)
	if !m.Process(x[:128], nil) {
		t.Fatal("mute")
	}
	m.SetMuted(false)
	if !m.Process(x[:4800], nil) || max(slices.Max(x[:4800]), -slices.Min(x[:4800])) > 1e-8 {
		t.Fatal("settled bias returned after a short mute")
	}
}
