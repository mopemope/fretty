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

func TestAmpPedal(t *testing.T) {
	dir := t.TempDir()
	model, data := testCapture(t, dir)
	for _, name := range []string{"A.nam", "B.nam"} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	mono, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff3f")
	if err != nil {
		t.Fatal(err)
	}
	cab := filepath.Join(dir, "Open.wav")
	if err := os.WriteFile(cab, wav, 0600); err != nil {
		t.Fatal(err)
	}
	mono, err = mono.WithCabIR(cab, "")
	if err != nil {
		t.Fatal(err)
	}
	start := func(q config.Preset, m *dsp.Mono) panel {
		p := newPanel(&m.Controls, "Amp", q)
		p.amp = &AmpPort{Dir: dir, RigDir: dir, ModelFile: q.ModelFile, CabFile: m.SessionCabFile(), Blocks: m.SessionBlocks(q.ModelFile), PrepareCab: m.WithCabIR}
		p.width, p.height = 80, 24
		return p
	}
	p := start(config.Preset{ModelFile: model}, mono)
	choose := func(key rune) {
		t.Helper()
		deliverAmp(t, &p, sendLibrary(&p, 'p'))
		panelView(t, p, "PEDAL NAM", "A.nam", "B.nam")
		sendLibrary(&p, key)
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		n := p.amp.Next
		if n == nil || !n.Mono.Muted() || n.Preset.Rig == nil {
			t.Fatal(p.View().Content)
		}
		p = start(n.Preset, n.Mono)
	}
	sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyRight)
	choose(tea.KeyHome)
	panelView(t, p, "A.nam", "PEDAL", "s Save Rig")
	sendLibrary(&p, 's')
	sendLibrary(&p, 'X')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	check := func(name string) {
		t.Helper()
		q, err := config.LoadRig(filepath.Join(dir, "X.json"))
		if err != nil {
			t.Fatal(err)
		}
		b := q.Rig.Blocks
		if len(b) < 2 || q.Rig.Master.Bass != 1 || b[len(b)-2].File != model || b[len(b)-1].File != cab {
			t.Fatal(q.Rig)
		}
		if name == "" {
			if len(b) != 2 {
				t.Fatal(b)
			}
			return
		}
		if len(b) != 3 || b[0].Role != "pedal" || filepath.Base(b[0].File) != name || b[0].SHA256 == "" {
			t.Fatal(q.Rig)
		}
	}
	check("A.nam")
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, 'r')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil {
		t.Fatal(p.View().Content)
	}
	p = start(p.amp.Next.Preset, p.amp.Next.Mono)
	for _, step := range []struct {
		key  rune
		name string
	}{{tea.KeyDown, "B.nam"}, {tea.KeyEnd, ""}, {tea.KeyHome, "A.nam"}} {
		choose(step.key)
		sendLibrary(&p, 's')
		deliverAmp(t, &p, sendLibrary(&p, 'y'))
		check(step.name)
	}
	// Choose POST while the scanner is still running. The active PRE pedal
	// must not be replaced, and both new pedals belong before the existing IR.
	for range 2 {
		scan := sendLibrary(&p, 'p')
		sendLibrary(&p, '2')
		deliverAmp(t, &p, scan)
		panelView(t, p, "Add after amp")
		sendLibrary(&p, tea.KeyDown)
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		if p.amp.Next == nil {
			t.Fatal(p.View().Content)
		}
		p = start(p.amp.Next.Preset, p.amp.Next.Mono)
	}
	b := p.rig.Blocks
	if len(b) != 5 || filepath.Base(b[0].File) != "A.nam" || b[1].File != model || filepath.Base(b[2].File) != "B.nam" || b[2].File != b[3].File || b[2].ID == b[3].ID || b[4].File != cab || p.rig.Master.Bass != 1 {
		t.Fatal(b)
	}
}

func TestDemoPedal(t *testing.T) {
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
	keys('o', tea.KeyEnter, 'c', tea.KeyEnter, 'p', tea.KeyDown, tea.KeyEnter, 's', 'X', tea.KeyEnter, 'o', tea.KeyEnd, tea.KeyEnter)
	panelView(t, p, "Silk Comp", "Ember 45", "2×12 Open", "p Pedal")
	keys('p', tea.KeyDown, tea.KeyEnter, 's', 'y', 'o', tea.KeyEnd, tea.KeyEnter)
	panelView(t, p, "Red Boost", "X")
	keys('p', tea.KeyEnd, tea.KeyEnter, 's', 'y', 'o', tea.KeyEnd, tea.KeyEnter)
	if len(p.demoPedals) > 0 {
		t.Fatal("pedal survived removal")
	}
	panelView(t, p, "IN", "Ember 45", "2×12 Open")
	keys('p')
	panelView(t, p, "PEDAL NAM", "Gold Drive")
}

func TestLoadedPedalTarget(t *testing.T) {
	dir := t.TempDir()
	model, data := testCapture(t, dir)
	replacement := filepath.Join(dir, "Boost.nam")
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(replacement, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(data)
	q := config.Preset{Name: "Stack", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "drive", Kind: "nam", Role: "pedal", File: model, Mix: 1},
		{ID: "comp", Kind: "nam", Role: "pedal", File: model, Mix: .4, OutDB: -2, Bypass: true},
		{ID: "head", Kind: "nam", Role: "amp_head", File: model, Mix: 1},
		{ID: "post", Kind: "nam", Role: "pedal", File: model, Mix: 1},
	}}}
	ready, err := library.Prepare(q)
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&ready.Mono.Controls, "RIG", ready.Preset)
	p.width, p.height = 80, 24
	p.amp = &AmpPort{Dir: dir}
	deliverAmp(t, &p, sendLibrary(&p, 'p'))
	panelView(t, p, "Tab · Pedal #1")
	sendLibrary(&p, tea.KeyTab)
	panelView(t, p, "Tab · Pedal #2")
	sendLibrary(&p, tea.KeyTab)
	panelView(t, p, "Tab · Pedal #4 · POST")
	sendLibrary(&p, tea.KeyTab)
	panelView(t, p, "Tab · Pedal #1")
	sendLibrary(&p, tea.KeyTab)
	write(append(data, ' '))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "F5 Rescan")
	if p.amp.Next != nil || !p.muted {
		t.Fatal("changed pedal applied")
	}
	write(data)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil {
		t.Fatal(p.View().Content)
	}
	b := p.amp.Next.Preset.Rig.Blocks
	if b[0].File != model || b[1].ID != "comp" || b[1].File != replacement || b[1].Mix != .4 || b[1].OutDB != -2 || !b[1].Bypass || b[2].File != model || b[3].File != model || p.rig.Blocks[1].File != model {
		t.Fatal(b)
	}
}
