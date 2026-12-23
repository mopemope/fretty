package tui

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestAmpTonesRig(t *testing.T) {
	models, rigs := t.TempDir(), t.TempDir()
	model, data := testCapture(t, models)
	q := config.Preset{Name: "Club Lead", InputDB: 4, OutputDB: -13, Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: model, Mix: 1}}}}
	q.Rig.Gate.Enabled = true
	q.Rig.Master.Bass = 3
	if err := library.SaveAs(rigs, "one.toml", q); err != nil {
		t.Fatal(err)
	}
	p := ampPanel(models)
	p.amp.RigDir = rigs
	p.width, p.height = 80, 24
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	panelView(t, p, "NAM   Full Rig.nam", "RIG   Club Lead")
	p.width, p.height = 38, 10
	panelView(t, p, "r Rigs", "a Info", "Esc Back")
	p.width, p.height = 80, 24
	sendLibrary(&p, 'r')
	panelView(t, p, "Selected Rig", "one.toml", "saved gains IN +4 OUT -13 dB")
	sendLibrary(&p, 'a')
	panelView(t, p, "Selected Rig")
	sendLibrary(&p, tea.KeyEsc)
	path := filepath.Join(rigs, "one.toml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, append(raw, '\n'))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "F5 Rescan", "changed")
	write(path, raw)
	write(model, append(data, ' '))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "F5 Rescan", "Changed")
	write(model, data)
	if p.amp.Next != nil {
		t.Fatal("stale selection")
	}
	cmd := sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, tea.KeyEsc)
	deliverAmp(t, &p, cmd)
	if p.amp.Next != nil {
		t.Fatal("canceled load")
	}
	p.width, p.height = 38, 10
	p.amp.Dir = ""
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	panelView(t, p, "RIG   Club Lead", "Enter Load muted")
	sendLibrary(&p, '/')
	applyPackMessage(&p, tea.PasteMsg{Content: "club"})
	sendLibrary(&p, tea.KeyEnter)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	n := p.amp.Next
	if n == nil || n.Preset.Name != q.Name || !n.Mono.Muted() || n.Mono.Settings().Master.Bass != 3 || !n.Mono.Settings().Gate.Enabled {
		t.Fatal(n)
	}
	loaded := newPanel(&n.Mono.Controls, "RIG", n.Preset)
	loaded.amp = p.amp
	loaded.width, loaded.height = 80, 24
	panelView(t, loaded, "o Tones", "Club Lead", "Full Rig.nam", "Mix 100%")
	if i, o := n.Mono.GainTargets(); i != 4 || o != -13 {
		t.Fatal(i, o)
	}
}

func TestAmpRigFallback(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("other", 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"here.json", "other/nested.json"} {
		if err := os.WriteFile(path, []byte(`{"schema_version":1,"name":"Top Level","input_db":1,"output_db":0,"blocks":[{"id":"a","kind":"nam","file":"./missing.nam"}]}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := ampPanel("")
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	if view := panelView(t, p, "RIG   Top Level"); strings.Count(view, "Top Level") != 1 || len(p.chooser.entries) != 1 {
		t.Fatal(view)
	}
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "F5 Rescan")
}

func TestAmpTonesRigStageStatus(t *testing.T) {
	models, irs, rigs := t.TempDir(), t.TempDir(), t.TempDir()
	model, _ := testCapture(t, models)
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff7f")
	if err != nil {
		t.Fatal(err)
	}
	ir := filepath.Join(irs, "Open.wav")
	if err := os.WriteFile(ir, wav, 0600); err != nil {
		t.Fatal(err)
	}
	q := config.Preset{Name: "Club Lead", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "amp", Kind: "nam", Role: "amp_head", File: model, Mix: 1},
		{ID: "cab", Kind: "ir", Role: "cab", File: ir, Mix: 1},
	}}}
	if err := library.SaveAs(rigs, "one.toml", q); err != nil {
		t.Fatal(err)
	}
	p := ampPanel(models)
	p.amp.RigDir = rigs
	p.width, p.height = 80, 24
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, 'r')
	sendLibrary(&p, 'a')
	// Tones scanned the NAM, so its pinned hash is checked. It never scans IRs.
	sendLibrary(&p, ']')
	panelView(t, p, "Stage 1/2", "NAM  SHA OK")
	sendLibrary(&p, ']')
	panelView(t, p, "Stage 2/2", "IR  Unchecked")
}

func TestConfirmUsesRigDisplayName(t *testing.T) {
	p := dirtyAmp(t)
	q := config.Preset{Name: "Club Lead", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: p.amp.ModelFile, Mix: 1}}}}
	if err := library.SaveAs(p.amp.RigDir, "one.toml", q); err != nil {
		t.Fatal(err)
	}
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, 'r')
	panelView(t, p, "RIG   Club Lead")
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Load RIG   Club Lead", "?")
}
