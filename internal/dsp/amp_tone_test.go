package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestAmpToneResponse(t *testing.T) {
	// Integer cycles at 48 kHz after 0.5 s settling. Allow 0.001 dB for
	// sample rounding, well below a one-dB control step.
	for _, tc := range []struct {
		tone AmpTone
		hz   int
		want float64
	}{
		{AmpTone{Presence: 6}, 3200, 6},
		{AmpTone{Presence: -3}, 3200, -3},
		{AmpTone{Presence: 3}, 8000, .46594},
		{AmpTone{Resonance: 6}, 110, 6},
		{AmpTone{Resonance: -3}, 110, -3},
		{AmpTone{Resonance: 3}, 65, .80977},
	} {
		r := identityRig(t, "")
		r.Blocks[0].AmpTone = tc.tone
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		x := make([]float32, 72000)
		for i := range x {
			x[i] = float32(.125 * math.Sin(2*math.Pi*float64(tc.hz*i)/48000))
		}
		if !m.Process(x, x) {
			t.Fatal("fault")
		}
		var power float64
		for _, v := range x[24000:] {
			power += float64(v) * float64(v)
		}
		got := 10 * math.Log10(power/(24000*.125*.125))
		t.Logf("%+v at %d Hz: %.5f dB", tc.tone, tc.hz, got)
		if !(math.Abs(got-tc.want) < .001) {
			t.Fatal("want", tc.want)
		}
	}
}

func TestAmpToneWet(t *testing.T) {
	// Compare against two explicit, equivalent post-EQ bands on a
	// nonlinear capture. A pre-NAM or master filter would change the dry mix.
	input := tone(1301)
	amp := Block{ID: "amp", Kind: "nam", Role: "amp_head", File: "../nam/testdata/synthetic.nam", Mix: .5, EQ: DefaultEQ()}
	render := func(b Block, n int) []float32 {
		t.Helper()
		m, err := (Rig{Blocks: []Block{b}}).Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		out := make([]float32, len(input))
		for i := 0; i < len(input); i += n {
			end := min(len(input), i+n)
			if !m.Process(out[i:end], input[i:end]) {
				t.Fatal("fault")
			}
		}
		return out
	}
	flat := render(amp, 512)
	ref := amp
	ref.EQ.Bands[2] = Band{"bell", 110, 5, 1.5, true}
	ref.EQ.Bands[3] = Band{"bell", 3200, -4, 1, true}
	want := render(ref, 512)
	if slices.Equal(flat, want) {
		t.Fatal("unchanged reference")
	}
	amp.AmpTone = AmpTone{Presence: -4, Resonance: 5}
	for _, position := range []string{"pre", "post"} {
		amp.EQ.Position = position
		if !slices.Equal(want, render(amp, 17)) {
			t.Fatal(position)
		}
	}
	amp.Mix = 0
	if !slices.Equal(input, render(amp, 64)) {
		t.Fatal("colored dry signal")
	}
	amp.Mix, amp.Bypass = 1, true
	if !slices.Equal(input, render(amp, 64)) {
		t.Fatal("colored bypass")
	}
}

func TestAmpToneLimitsAndCapacity(t *testing.T) {
	r := identityRig(t, "", "")
	r.Blocks[0].Role = "pedal"
	b := &r.Blocks[1]
	b.AmpTone = AmpTone{Presence: 6, Resonance: -6}
	b.EQ = DefaultEQ()
	for i := range b.EQ.Bands {
		b.EQ.Bands[i].Enabled = true
		b.EQ.Bands[i].DB = 1
	}
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if m.effects.Load().params[1].post.count != 8 {
		t.Fatal("missing bands")
	}
	before := m.Settings()
	for _, tc := range []struct {
		i    int
		tone AmpTone
	}{{0, AmpTone{Presence: 1}}, {1, AmpTone{Resonance: -7}}, {1, AmpTone{Presence: 7}}} {
		e := before
		e.Blocks[tc.i].AmpTone = tc.tone
		if m.UpdateLiveEffects(e) == nil || m.Settings() != before {
			t.Fatal("invalid edit", tc)
		}
		bad := r.Blocks[tc.i]
		bad.AmpTone = tc.tone
		if _, err := (Rig{Blocks: []Block{bad}}).Prepare(); err == nil {
			t.Fatal("invalid Rig", tc)
		}
	}
	m.SetMuted(false)
	var x, y [17]float32
	x[0] = .1
	step := func() {
		if !m.Process(y[:], x[:]) {
			t.Fatal("fault")
		}
	}
	step()
	e := before
	e.Blocks[1].AmpTone = AmpTone{}
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	step()
	if n := m.chain.stages[1].post.remaining; n != fadeSamples-len(x) {
		t.Fatal("fade", n)
	}
	if n := testing.AllocsPerRun(100, step); n != 0 {
		t.Fatal("allocations", n)
	}
}
