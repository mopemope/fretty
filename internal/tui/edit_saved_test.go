package tui

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestEditLoadedRig(t *testing.T) {
	dir := t.TempDir()
	model, _ := testCapture(t, dir)
	wave, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff3f")
	if err != nil {
		t.Fatal(err)
	}
	cab := filepath.Join(dir, "A.wav")
	other := filepath.Join(dir, "B.wav")
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(cab, wave)
	wave[len(wave)-1] = 0x2f
	write(other, wave)
	q := config.Preset{Name: "Original", InputDB: 2, OutputDB: -12, Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "drive", Kind: "nam", Role: "pedal", File: model, Mix: .6},
		{ID: "head", Kind: "nam", File: model, Mix: 1},
		{ID: "speaker", Kind: "ir", Role: "cab", File: cab, Mix: .8, OutDB: -2},
	}}}
	if err := library.SaveAs(dir, "lead.toml", q); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "lead.toml")
	read := func(path string) config.Preset {
		t.Helper()
		v, err := config.LoadRig(path)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	m, err := library.Prepare(read(src))
	if err != nil {
		t.Fatal(err)
	}
	port := &AmpPort{RigDir: dir, IRDir: dir}
	start := func(q config.Preset, m *dsp.Mono) panel {
		p := newPanel(&m.Controls, "RIG", q)
		port.Next = nil
		p.attachAmp(port)
		p.width, p.height = 80, 24
		return p
	}
	p := start(m.Preset, m.Mono)
	panelView(t, p, "c Cab IR", "s Save", "S Save As")
	keys := func(keys ...rune) {
		for _, key := range keys {
			sendLibrary(&p, key)
		}
	}
	choose := func(move rune) {
		t.Helper()
		deliverAmp(t, &p, sendLibrary(&p, 'c'))
		keys(move)
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		next := p.amp.Next
		if next == nil || !next.Mono.Muted() {
			t.Fatal(p.View().Content)
		}
		p = start(next.Preset, next.Mono)
	}
	checkUnsaved(t, p, false)
	choose(tea.KeyDown)
	checkUnsaved(t, p, true)
	choose(tea.KeyHome)
	checkUnsaved(t, p, false)
	keys('a', tea.KeyLeft, 'a', '1', tea.KeyEnter, '2', tea.KeyRight, '3', tea.KeyLeft, '4', tea.KeyRight)
	choose(tea.KeyDown)
	panelView(t, p, "B.wav", "+1 dB", "Unsaved")
	keys('s')
	panelView(t, p, "Overwrite", "CHANGES · 6", "Input B", "Cab A.wav → Cab B.wav", "DESTINATION", "lead.toml")
	keys(tea.KeyEsc)
	checkUnsaved(t, p, true)
	if read(src).RigHash != m.Preset.RigHash {
		t.Fatal("cancel wrote file")
	}
	keys('s')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	checkUnsaved(t, p, false)
	v := read(src)
	wantMemory := config.GainMemory{Active: "A", OtherInput: 1, OtherOutput: -12}
	if v.GainMemory != wantMemory {
		t.Fatal(v.GainMemory)
	}
	b := v.Rig.Blocks
	if !v.Rig.Gate.Enabled || v.Rig.Master.Bass != 1 || v.Rig.Master.Middle != -1 || v.Rig.Master.Treble != 1 || len(b) != 3 || b[0].Mix != .6 || b[2].ID != "speaker" || filepath.Base(b[2].File) != "B.wav" || b[2].Mix != .8 || b[2].OutDB != -2 || v.InputDB != 2 || v.OutputDB != -12 {
		t.Fatal(v.Rig)
	}
	keys('2', tea.KeyRight, 's')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	if read(src).Rig.Master.Bass != 2 {
		t.Fatal("second overwrite")
	}
	choose(tea.KeyEnd)
	keys('S')
	applyPackMessage(&p, tea.PasteMsg{Content: "Bare"})
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	checkUnsaved(t, p, false)
	copyPath := filepath.Join(dir, "Bare.json")
	if read(copyPath).GainMemory != wantMemory || len(read(copyPath).Rig.Blocks) != 2 || len(read(src).Rig.Blocks) != 3 {
		t.Fatal("save as")
	}
	choose(tea.KeyHome)
	keys('s')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	if len(read(copyPath).Rig.Blocks) != 3 || filepath.Base(read(src).Rig.Blocks[2].File) != "B.wav" {
		t.Fatal("wrong overwrite target")
	}
	keys(tea.KeyRight)
	external := []byte("external change")
	keys('s')
	write(copyPath, external)
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	panelView(t, p, "changed")
	keys(tea.KeyEsc)
	checkUnsaved(t, p, true)
	if got, err := os.ReadFile(copyPath); err != nil || !bytes.Equal(got, external) {
		t.Fatal("overwrote external edit")
	}
}

func TestDemoEditSaved(t *testing.T) {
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
	keys('c', tea.KeyDown, tea.KeyEnter, '2', tea.KeyRight, 's')
	panelView(t, p, "Overwrite Rig?", "Sunset Crunch", "1×12 Alnico.wav", "y Overwrite")
	keys('y', 'o', tea.KeyEnter, 'o', tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	panelView(t, p, "Sunset Crunch", "1×12 Alnico.wav", "+3 dB", "Gold Drive")
	keys('c', tea.KeyEnd, tea.KeyEnter, 's', 'a')
	panelView(t, p, "Save Rig As")
	keys('N', 'e', 'w', tea.KeyEnter, 's', 'y')
	if p.demoSaved[0].cab != "1×12 Alnico.wav" || p.demoSaved[len(demoRigs)].cab != "" {
		t.Fatal("copy changed source")
	}
	keys('o', tea.KeyEnd, tea.KeyEnter)
	panelView(t, p, "New", "Gold Drive", "OUT")
	keys('o', tea.KeyEnter, 's', 'D', tea.KeyEnter, 'o', tea.KeyEnd, tea.KeyEnter, 'c', tea.KeyEnter, '1', tea.KeyEnter, 's', 'y', 'o', tea.KeyEnd, tea.KeyEnter)
	if p.demoSource != "D" || !p.demoKnobs.enabled || p.demoCab == "" {
		t.Fatal(p.View().Content)
	}
}

func TestChooseRigCabStage(t *testing.T) {
	dir := t.TempDir()
	model, _ := testCapture(t, dir)
	wave, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff3f")
	if err != nil {
		t.Fatal(err)
	}
	ir := func(id, role string) dsp.Block {
		t.Helper()
		path := filepath.Join(dir, id+".wav")
		if err := os.WriteFile(path, wave, 0600); err != nil {
			t.Fatal(err)
		}
		return dsp.Block{ID: id, Kind: "ir", Role: role, File: path, Mix: 1}
	}
	base := config.Preset{Name: "Multi", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "amp", Kind: "nam", File: model, Mix: 1}, ir("a", "cab"), ir("b", "cab"), ir("studio", "room"),
	}}}
	ready, err := library.Prepare(base)
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&ready.Mono.Controls, "RIG", ready.Preset)
	p.amp = &AmpPort{IRDir: dir}
	p.width, p.height = 38, 10
	// The final room IR is not a Cab target. Wrap to the second cabinet.
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, tea.KeyLeft)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "Tab · #3 b.wav")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyEsc)
	deliverAmp(t, &p, sendLibrary(&p, 'c'))
	panelView(t, p, "Tab · #2 a.wav")
	sendLibrary(&p, tea.KeyTab)
	panelView(t, p, "Tab · #3 b.wav")
	sendLibrary(&p, tea.KeyEnd)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil {
		t.Fatal(p.View().Content)
	}
	got := p.amp.Next.Preset.Rig.Blocks
	if len(got) != 3 || got[1].ID != "a" || got[2].Role != "room" || len(ready.Preset.Rig.Blocks) != 4 {
		t.Fatal(got)
	}
}
