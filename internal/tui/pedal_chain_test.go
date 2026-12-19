package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestPedalChain(t *testing.T) {
	dir := t.TempDir()
	model, data := testCapture(t, dir)
	for _, name := range []string{"A.nam", "B.nam", "C.nam"} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	m, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	start := func(q config.Preset, m *dsp.Mono) panel {
		p := newPanel(&m.Controls, "Amp", q)
		p.amp = &AmpPort{Dir: dir, RigDir: dir, ModelFile: q.ModelFile, Blocks: m.SessionBlocks(q.ModelFile), PrepareCab: m.WithCabIR}
		p.width, p.height = 80, 24
		return p
	}
	p := start(config.Preset{ModelFile: model}, m)
	keys := func(keys ...rune) {
		t.Helper()
		for _, k := range keys {
			if sendLibrary(&p, k) != nil {
				t.Fatal("unexpected command")
			}
		}
	}
	open := func() { t.Helper(); deliverAmp(t, &p, sendLibrary(&p, 'p')) }
	apply := func(k rune) {
		t.Helper()
		deliverAmp(t, &p, sendLibrary(&p, k))
		n := p.amp.Next
		if n == nil || !n.Mono.Muted() {
			t.Fatal(p.View().Content)
		}
		p = start(n.Preset, n.Mono)
	}
	open()
	apply(tea.KeyEnter)
	open()
	keys('+', tea.KeyDown)
	panelView(t, p, "Add before amp")
	apply(tea.KeyEnter)
	panelView(t, p, "A.nam", "B.nam", "5 Pedal 2/2")
	keys('5', tea.KeyDown, tea.KeyEnter, 'x', tea.KeyDown, tea.KeyRight, tea.KeyTab, tea.KeyLeft, tea.KeyTab, tea.KeyLeft, 's', 'X')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	id := p.rig.Blocks[1].ID
	open()
	keys(tea.KeyTab)
	apply('[')
	keys('s')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	load := func(name string) {
		t.Helper()
		q, err := config.LoadRig(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		r, err := library.Prepare(q)
		if err != nil {
			t.Fatal(err)
		}
		p = start(r.Preset, r.Mono)
	}
	load("X")
	b := p.rig.Blocks
	if len(b) != 3 || b[0].ID != id || filepath.Base(b[0].File) != "B.nam" || !b[0].Bypass || b[0].InDB != 1 || b[0].OutDB != -1 || b[0].Mix != .99 || filepath.Base(b[1].File) != "A.nam" || b[1].Bypass || b[2].File != model {
		t.Fatal(b)
	}
	open()
	apply(']')
	open()
	keys('+', tea.KeyDown, tea.KeyDown)
	apply(tea.KeyEnter)
	panelView(t, p, "A.nam", "B.nam", "C.nam")
	open()
	keys(tea.KeyTab, tea.KeyEnd)
	apply(tea.KeyEnter)
	keys('S', 'Y')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	load("Y")
	b = p.rig.Blocks
	if len(b) != 3 || filepath.Base(b[0].File) != "A.nam" || filepath.Base(b[1].File) != "C.nam" || b[2].File != model {
		t.Fatal(b)
	}
	// Move C across the amp, append B, edit B and swap the post pedals.
	open()
	keys(tea.KeyTab)
	apply(']')
	open()
	keys('2', tea.KeyDown)
	panelView(t, p, "Add after amp")
	apply(tea.KeyEnter)
	keys('5', tea.KeyEnd, tea.KeyEnter, 'x', tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyRight, tea.KeyTab, tea.KeyLeft, tea.KeyTab, tea.KeyLeft)
	open()
	keys(tea.KeyTab, tea.KeyTab)
	apply('[')
	keys('s')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	load("Y")
	b = p.rig.Blocks
	if len(b) != 4 || filepath.Base(b[0].File) != "A.nam" || b[1].File != model || filepath.Base(b[2].File) != "B.nam" || !b[2].Bypass || b[2].InDB != 1 || b[2].OutDB != -1 || b[2].Mix != .99 || filepath.Base(b[3].File) != "C.nam" {
		t.Fatal(b)
	}
	open()
	keys(tea.KeyTab)
	apply('[')
	b = p.rig.Blocks
	if b[1].ID == "" || !b[1].Bypass || b[1].Mix != .99 || b[2].File != model {
		t.Fatal(b)
	}
}

func TestDemoPedalChain(t *testing.T) {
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
	keys('p', '+', tea.KeyDown, tea.KeyEnter)
	panelView(t, p, "Gold Drive", "Silk Comp", "5 Pedal 2/2")
	keys('5', tea.KeyDown, tea.KeyEnter, 'x', tea.KeyDown, tea.KeyRight, tea.KeyTab, tea.KeyLeft, tea.KeyTab, tea.KeyLeft, 'p', tea.KeyTab, '[', 'S', 'X', tea.KeyEnter)
	keys('o', tea.KeyEnd, tea.KeyEnter, 'x')
	panelView(t, p, "Silk Comp", "Gold Drive", "5 Pedal 1/2", "99%")
	keys('p', tea.KeyEnd)
	_ = p.View()
	keys(tea.KeyEsc, 'p', ']', 'o', tea.KeyEnd, tea.KeyEnter, 'd', '5')
	panelView(t, p, "1 OFF Silk Comp", "2 ON  Gold Drive")
	keys(tea.KeyEsc, 'p', tea.KeyTab, tea.KeyEnd, tea.KeyEnter, 's', 'y', 'o', tea.KeyEnd, tea.KeyEnter)
	panelView(t, p, "Silk Comp", "5 Pedal OFF")
	for range 5 {
		keys('p', '+', tea.KeyEnter)
	}
	keys('p', '+', tea.KeyEnter)
	panelView(t, p, "Maximum of 8 stages")
}

func TestPedalMoveGuards(t *testing.T) {
	var mono dsp.Mono
	q := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{
		{ID: "drive", Kind: "nam", Role: "pedal", Branch: "left"},
		{ID: "boost", Kind: "nam", Role: "pedal", Branch: "right"},
		{ID: "amp", Kind: "nam", Role: "amp_head", Branch: "post"},
	}}}
	p := newPanel(&mono.Controls, "Rig", q)
	p.width, p.height = 80, 24
	p.amp = &AmpPort{}
	_, targets := library.PedalTargets(q.Rig.Blocks)
	p.chooser = &chooser{stage: pedalStage, namTargets: targets}
	for _, key := range "[]" {
		if sendLibrary(&p, key) != nil || p.chooser.status == "" || p.amp.Next != nil || p.rig.Blocks[0].ID != "drive" {
			t.Fatal("invalid move", key)
		}
		p.chooser.status = ""
	}
}

func TestDemoPostPedals(t *testing.T) {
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
	keys('6', 'x', tea.KeyDown, tea.KeyRight, 'x', 'p', '2', tea.KeyDown, tea.KeyEnter, 'p', '2', tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	keys('5', tea.KeyEnd, tea.KeyEnter, 'x', tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyTab, tea.KeyTab, tea.KeyLeft, 'x', 'p', tea.KeyTab, tea.KeyTab, '[', 'S', 'Z', tea.KeyEnter)
	keys('p', tea.KeyTab, '[', 'o', tea.KeyEnd, tea.KeyEnter, 'd')
	check := func(names ...string) {
		t.Helper()
		blocks := p.demoBlocks()
		if len(blocks) != len(names) {
			t.Fatal(blocks)
		}
		for i, name := range names {
			if blocks[i].ID != name {
				t.Fatal(blocks)
			}
		}
	}
	check("Gold Drive", "Ember 45", "Red Boost", "Silk Comp", "2×12 Open.wav")
	if !p.demoStages[1].Bypass || p.demoStages[1].InDB != 1 || !p.demoStages[2].Bypass || p.demoStages[2].Mix != .99 || p.demoStages[4].Bypass {
		t.Fatal(p.demoStages)
	}
	keys('p', tea.KeyTab, '[', 'p', '1', tea.KeyEnter)
	check("Gold Drive", "Red Boost", "Gold Drive", "Ember 45", "Silk Comp", "2×12 Open.wav")
	keys('p', tea.KeyTab, tea.KeyTab, tea.KeyTab, tea.KeyEnd, tea.KeyEnter)
	check("Gold Drive", "Red Boost", "Gold Drive", "Ember 45", "2×12 Open.wav")
	keys('o', tea.KeyEnter, 'd', 'p', '2', tea.KeyEnter, 'c', tea.KeyEnter)
	check("Ember 45", "Gold Drive", "2×12 Open.wav")
	keys('p', '[')
	check("Gold Drive", "Ember 45", "2×12 Open.wav")
	keys('p', ']')
	check("Ember 45", "Gold Drive", "2×12 Open.wav")
}
