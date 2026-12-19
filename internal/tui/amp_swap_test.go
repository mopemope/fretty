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

func TestAmpSwap(t *testing.T) {
	dir := t.TempDir()
	model, data := testCapture(t, dir)
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	wave, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff3f")
	if err != nil {
		t.Fatal(err)
	}
	cab := write("Cab.wav", wave)
	other := write("A.nam", append(data, ' '))
	q := config.Preset{Name: "Stack", InputDB: 3, OutputDB: -11, Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "drive", Kind: "nam", Role: "pedal", File: model, Mix: .7},
		{ID: "pre", Kind: "nam", Role: "preamp", File: model, Mix: 1},
		{ID: "head", Kind: "nam", Role: "amp_head", File: model, Mix: .8, InDB: 1, OutDB: -2, Author: "Old"},
		{ID: "speaker", Kind: "ir", Role: "cab", File: cab, Mix: .6},
	}}}
	if err := library.SaveAs(dir, "Stack.json", q); err != nil {
		t.Fatal(err)
	}
	read := func(name string) config.Preset {
		t.Helper()
		v, err := config.LoadRig(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	start := func(q config.Preset, m *dsp.Mono) panel {
		p := newPanel(&m.Controls, "RIG", q)
		p.amp = &AmpPort{Dir: dir, RigDir: dir}
		p.width, p.height = 80, 24
		return p
	}
	ready, err := library.Prepare(read("Stack"))
	if err != nil {
		t.Fatal(err)
	}
	p := start(ready.Preset, ready.Mono)
	keys := func(keys ...rune) {
		for _, k := range keys {
			sendLibrary(&p, k)
		}
	}
	panelView(t, p, "n Amp")
	keys('1', tea.KeyEnter, '2', tea.KeyRight, '3', tea.KeyLeft, '4', tea.KeyRight)
	deliverAmp(t, &p, sendLibrary(&p, 'n'))
	panelView(t, p, "AMP NAM", "Tab · Amp #2")
	keys(tea.KeyTab)
	panelView(t, p, "Tab · Amp #3")
	if len(p.chooser.visible) != 3 || p.chooser.visible[2] != localNAM {
		t.Fatal(p.chooser.visible)
	}
	write("A.nam", data)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "F5 Rescan")
	if p.amp.Next != nil || !p.muted {
		t.Fatal("applied changed capture")
	}
	write("A.nam", append(data, ' '))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	n := p.amp.Next
	if n == nil || !n.Mono.Muted() {
		t.Fatal(p.View().Content)
	}
	p = start(n.Preset, n.Mono)
	keys('S')
	applyPackMessage(&p, tea.PasteMsg{Content: "Copy"})
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if read("Stack").Rig.Blocks[2].File != model {
		t.Fatal("changed original")
	}
	keys('2', tea.KeyRight, 's')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	v := read("Copy")
	b := v.Rig.Blocks
	if len(b) != 4 || b[0].File != model || b[0].Mix != .7 || b[1].File != model || b[3].File != cab || b[3].Mix != .6 {
		t.Fatal(b)
	}
	h := b[2]
	if h.ID != "head" || h.File != other || h.Mix != .8 || h.InDB != 1 || h.OutDB != -2 || h.Author == "Old" || h.Role != "unknown" || h.SHA256 == b[1].SHA256 {
		t.Fatal(h)
	}
	if !v.Rig.Gate.Enabled || v.Rig.Master.Bass != 2 || v.Rig.Master.Middle != -1 || v.Rig.Master.Treble != 1 || v.InputDB != 3 || v.OutputDB != -11 {
		t.Fatal(v.Rig)
	}
}

func TestDemoAmpSwap(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	keys := func(keys ...rune) {
		for _, k := range keys {
			if sendLibrary(&p, k) != nil {
				t.Fatal("unexpected IO")
			}
		}
	}
	p.width, p.height = 38, 10
	panelView(t, p, "n Amp", "s Save", "q Quit")
	p.width, p.height = 80, 24
	keys('n', tea.KeyDown)
	panelView(t, p, "AMP NAM", "PREVIEW", "Gold Drive", "Pearl 22", "2×12 Open")
	keys(tea.KeyEsc)
	if p.demoIndex != 0 {
		t.Fatal("preview applied")
	}
	keys('n', tea.KeyDown, tea.KeyEnter, 's', 'y', 'o', tea.KeyEnd, tea.KeyUp, tea.KeyUp, tea.KeyEnter)
	panelView(t, p, "Sunset Crunch", "Pearl 22", "Gold Drive", "2×12 Open", "-52 dB")
	keys('n', tea.KeyDown, tea.KeyEnter, 'S', 'X', tea.KeyEnter, 'o', tea.KeyEnd, tea.KeyEnter)
	panelView(t, p, "Onyx 100", "Gold Drive", "2×12 Open")
	if p.demoSaved[0].index != 1 || p.demoKnobs != demoRigs[0].knobs() {
		t.Fatal(p.demoSaved)
	}
}
