package dsp

import (
	"math"
	"testing"
)

func TestCabCheck(t *testing.T) {
	// At 1 kHz, 24 frames is exactly half a cycle. The equal blend
	// cancels, while a 3:1 blend loses 6.02 dB relative to in-phase.
	taps := make([]float32, 25)
	taps[24] = 1
	b := cabWave(t, "cab", "cab", taps)
	for _, mix := range []float32{.5, .75, 1, 0} {
		b.Mix = mix
		channels, err := b.CheckCab()
		if err != nil || len(channels) != 1 {
			t.Fatal(err, channels)
		}
		c := channels[0]
		if c.Onset != 24 || c.Polarity != 1 {
			t.Fatal(c)
		}
		if mix == .5 && (c.Hz != 1000 || c.LossDB > -100) {
			t.Fatal(c)
		}
		if mix == .75 && math.Abs(c.LossDB+6.0206) > .001 {
			t.Fatal(c)
		}
		if (mix == 0 || mix == 1) && c.LossDB != 0 {
			t.Fatal(c)
		}
	}
}

func TestCabinetLabel(t *testing.T) {
	blocks := []Block{{Kind: "nam", Role: "amp_cab", Branch: "left"}, {Kind: "ir", Role: "cab", Branch: "right"}, {Kind: "ir", Role: "room", Branch: "post"}, {Kind: "ir", Role: "cab", Branch: "post"}}
	var e Edit
	for i := range blocks {
		e.Blocks[i].Mix = 1
	}
	check := func(want string) {
		t.Helper()
		if got := (Rig{Blocks: blocks}).CabinetLabel(e); got != want {
			t.Fatal(got, want)
		}
	}
	check("Double Cab")
	solo := Rig{Blocks: blocks, Mixer: &Mixer{Left: Lane{Solo: true}}}
	if label := solo.CabinetLabel(e); label != "L Double Cab / R muted" {
		t.Fatal(label)
	}
	e.Blocks[3].Bypass = true
	check("L Cab in NAM / R Cab IR 100%")
	// Balance cuts an output, not a branch. Both centered branches
	// still reach the left output, even with the right output muted.
	mix := Mixer{Balance: -100}
	rig := Rig{Blocks: blocks, Mixer: &mix}
	if label := rig.CabinetLabel(e); label != "L Cab in NAM / R Cab IR 100%" {
		t.Fatal(label)
	}
	mix.Left.Pan = 100
	if label := rig.CabinetLabel(e); label != "L muted / R Cab IR 100%" {
		t.Fatal(label)
	}
	mix.Spread = -100
	if label := rig.CabinetLabel(e); label != "L Cab in NAM / R Cab IR 100%" {
		t.Fatal(label)
	}
	e.Blocks[0].Mix = 0
	e.Blocks[1].Mix = .5
	check("L No active Cab / R Cab IR 50% mixed")
	blocks[0].Role = "unknown"
	e.Blocks[0].Mix = 1
	check("L NAM cab unknown / R Cab IR 50% mixed")
}

func TestCabBypassAndRoom(t *testing.T) {
	b := cabWave(t, "cab", "cab", []float32{.0001, 0, -1})
	b.Mix, b.Bypass = .5, true
	ch, err := b.CheckCab()
	if err != nil || len(ch) != 1 || ch[0] != (CabCheck{Onset: 2, Polarity: -1}) {
		t.Fatal(ch, err)
	}
	b.Role = "room"
	if ch, err := b.CheckCab(); err != nil || len(ch) != 0 {
		t.Fatal(ch, err)
	}
}
