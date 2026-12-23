package tui

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestAmpStageSwitches(t *testing.T) {
	dir := t.TempDir()
	model, _ := testCapture(t, dir)
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff3f")
	if err != nil {
		t.Fatal(err)
	}
	cab := filepath.Join(dir, "Cab.wav")
	if err := os.WriteFile(cab, wav, 0600); err != nil {
		t.Fatal(err)
	}
	m, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	m, err = m.WithCabIR(cab, "")
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "Amp", config.Preset{ModelFile: model})
	p.width, p.height = 80, 24
	p.amp = &AmpPort{RigDir: dir, Dir: dir, ModelFile: model, CabFile: cab, PrepareCab: m.WithCabIR, Blocks: m.SessionBlocks(model)}
	keys := func(keys ...rune) {
		t.Helper()
		for _, k := range keys {
			if sendLibrary(&p, k) != nil {
				t.Fatal("unexpected command")
			}
		}
	}
	keys('u', '6', '7')
	p.width, p.height = 38, 10
	panelView(t, p, "Amp OFF", "Cab OFF", "Live")
	keys('2', tea.KeyEsc)
	if p.quitting || p.knob != 0 || p.muted {
		t.Fatal(p.View().Content)
	}
	p.width, p.height = 80, 24
	if !m.Settings().Blocks[0].Bypass || !m.Settings().Blocks[1].Bypass || m.Muted() || m.Bypassed() {
		t.Fatal("live switches")
	}
	// Both the input and the single PCM16 tap are exactly representable.
	impulse := func(want float32) {
		t.Helper()
		x := []float32{.25, 0, 0}
		if !m.Process(x, x) || x[0] != want || x[1] != 0 || x[2] != 0 {
			t.Fatal(x, want)
		}
	}
	impulse(.25)
	const wet = .25 * 16383 / 32768
	for _, want := range []float32{wet, .25} {
		keys('7')
		var x [240]float32
		x[0], x[239] = .25, .25
		if !m.Process(x[:], x[:]) || x[0] <= wet || x[0] >= .25 || x[239] != want {
			t.Fatal("cab transition", x[0], x[239], want)
		}
		impulse(want)
	}
	keys('6', '2', tea.KeyRight)
	deliverAmp(t, &p, sendLibrary(&p, 'p'))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	n := p.amp.Next
	if n == nil {
		t.Fatal(p.View().Content)
	}
	p = newPanel(&n.Mono.Controls, "RIG", n.Preset)
	p.width, p.height = 80, 24
	p.amp = &AmpPort{RigDir: dir}
	keys('5')
	applyPackMessage(&p, tea.KeyPressMsg{Code: '5', IsRepeat: true})
	panelView(t, p, "5 Pedal OFF", "6 Amp ON", "7 Cab OFF")
	keys('b', '5', '6', '7', 'b')
	panelView(t, p, "5 Pedal OFF", "6 Amp ON", "7 Cab OFF")
	keys('s', 'X')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	check := func(name string, off [3]bool) {
		t.Helper()
		q, err := config.LoadRig(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		ready, err := library.Prepare(q)
		if err != nil {
			t.Fatal(err)
		}
		v := ready.Mono.Settings()
		if v.Master.Bass != 1 || len(q.Rig.Blocks) != 3 {
			t.Fatal(q.Rig)
		}
		for i, want := range off {
			if v.Blocks[i].Bypass != want || v.Blocks[i].Mix != 1 {
				t.Fatal(i, v.Blocks[i])
			}
		}
	}
	check("X", [3]bool{true, false, true})
	keys('6', '7', 's')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	keys('5', 'S', 'Y')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	check("X", [3]bool{true, true, false})
	check("Y", [3]bool{false, true, false})
}

func multiStagePanel(t *testing.T) panel {
	t.Helper()
	dir := t.TempDir()
	model, _ := testCapture(t, dir)
	q := config.Preset{Name: "Stack", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "drive", Kind: "nam", Role: "pedal", File: model, Mix: .8},
		{ID: "boost", Kind: "nam", Role: "pedal", File: model, Mix: .5},
		{ID: "amp", Kind: "nam", File: model, Mix: 1},
	}}}
	ready, err := library.Prepare(q)
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&ready.Mono.Controls, "RIG", ready.Preset)
	p.width, p.height = 38, 10
	p.amp = &AmpPort{}
	return p
}

func TestSwitchMultipleStages(t *testing.T) {
	p := multiStagePanel(t)
	sendLibrary(&p, '5')
	panelView(t, p, "drive", "boost", "Esc")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, '5')
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyEnter)
	b := p.controls.Settings().Blocks
	if b[0].Bypass || !b[1].Bypass || b[1].Mix != .5 || b[2].Bypass || p.chooser != nil {
		t.Fatal(b)
	}
}

func TestDemoStageSwitches(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	keys := func(keys ...rune) {
		t.Helper()
		for _, k := range keys {
			if sendLibrary(&p, k) != nil {
				t.Fatal("unexpected IO")
			}
		}
	}
	keys('5', '7', 'n', tea.KeyDown, tea.KeyEnter, 's', 'y', 'o', tea.KeyEnter, 'o', tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	panelView(t, p, "Pearl 22", "5 Pedal OFF", "6 Amp ON", "7 Cab OFF")
	keys('5', '6', 'S', 'X', tea.KeyEnter, 'o', tea.KeyEnd, tea.KeyEnter)
	panelView(t, p, "5 Pedal ON", "6 Amp OFF", "7 Cab OFF")
	keys('c', tea.KeyEnd, tea.KeyEnter, 'c', tea.KeyEnter)
	p.width, p.height = 38, 10
	panelView(t, p, "5 Pedal ON", "6 Amp OFF", "7 Cab ON", "q Quit")
	keys('o', tea.KeyEnter, 'd')
	panelView(t, p, "6 Amp ON")
}
