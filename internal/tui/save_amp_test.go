package tui

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/recording"
)

func TestSaveAmpRig(t *testing.T) {
	dir := t.TempDir()
	model, original := testCapture(t, dir)
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff3f")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Open.wav")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, wav)
	m, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	m, err = m.WithCabIR(path, "")
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "Amp", config.Preset{ModelFile: model})
	p.attachAmp(&AmpPort{ModelFile: model, CabFile: path, PrepareCab: m.WithCabIR, RigDir: dir, Blocks: m.SessionBlocks(model)})
	p.width, p.height = 80, 24
	panelView(t, p, "s Save Rig")
	p.take = recording.Status{Saving: true}
	sendLibrary(&p, 's')
	if p.chooser != nil {
		t.Fatal("save during recording write")
	}
	p.take = recording.Status{}
	sendLibrary(&p, 's')
	applyPackMessage(&p, tea.PasteMsg{Content: "../outside"})
	if sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("accepted path")
	}
	panelView(t, p, "without a path")
	sendLibrary(&p, tea.KeyEsc)
	for _, key := range []rune{tea.KeyLeft, tea.KeyDown, tea.KeyLeft, tea.KeyLeft, 'a', tea.KeyUp, tea.KeyRight, tea.KeyDown, tea.KeyLeft, '1', tea.KeyEnter, tea.KeyRight, '2', tea.KeyRight, '3', tea.KeyLeft, '4', tea.KeyRight, 'u', 's'} {
		sendLibrary(&p, key)
	}
	panelView(t, p, "Save Rig", "Open.wav", "Muted")
	if !m.Muted() {
		t.Fatal("not muted")
	}
	applyPackMessage(&p, tea.PasteMsg{Content: "Stage.toml"})
	dest := filepath.Join(dir, "Stage.toml")
	save := func() { t.Helper(); deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter)) }
	for name, data := range map[string][]byte{model: original, path: wav} {
		write(name, append(slices.Clone(data), 0))
		save()
		panelView(t, p, "Save failed", "Changed")
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal("saved changed asset")
		}
		write(name, data)
	}
	save()
	panelView(t, p, "Saved Stage.toml · New Rig")
	checkUnsaved(t, p, false)
	sendLibrary(&p, tea.KeyRight)
	checkUnsaved(t, p, true)
	sendLibrary(&p, tea.KeyLeft)
	checkUnsaved(t, p, false)
	q, err := config.LoadRig(dest)
	if err != nil {
		t.Fatal(err)
	}
	loaded := newPanel(&dsp.Controls{}, "RIG", q)
	loaded.width, loaded.height = 80, 24
	loaded.attachAmp(&AmpPort{RigDir: dir})
	checkUnsaved(t, loaded, false)
	panelView(t, loaded, "A  -1 dB  [B  +1 dB]", "A  -2 dB  [B  -1 dB]")
	sendLibrary(&loaded, 'a')
	if in, out := loaded.controls.GainTargets(); in != -1 || out != -2 {
		t.Fatal(in, out)
	}
	checkUnsaved(t, loaded, true)
	sendLibrary(&loaded, 'a')
	checkUnsaved(t, loaded, false)
	v := m.Settings()
	if q.Name != "Stage" || q.InputDB != 1 || q.OutputDB != -1 || q.Rig.Gate != v.Gate || q.Rig.Master != v.Master || len(q.Rig.Blocks) != 2 || q.Rig.Blocks[0].SHA256 != m.SessionNAMHash() || q.Rig.Blocks[1].SHA256 != p.amp.Blocks[1].SHA256 {
		t.Fatal(q, q.Rig)
	}
	ref, err := q.Rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	render := func(m *dsp.Mono, step int) []float32 {
		m.SetGains(q.InputDB, q.OutputDB)
		m.SetMuted(false)
		x := make([]float32, 4096)
		for i := 0; i < 2048; i += 8 {
			x[i] = .4
		}
		for i := 0; i < len(x); i += step {
			buf := x[i:min(i+step, len(x))]
			if !m.Process(buf, buf) {
				t.Fatal("process")
			}
		}
		return x
	}
	got := render(m, 17)
	if slices.Equal(got, make([]float32, len(got))) || !slices.Equal(got, render(ref, 128)) {
		t.Fatal("saved Rig changed signal")
	}
	before, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 's')
	applyPackMessage(&p, tea.PasteMsg{Content: "Stage.toml"})
	save()
	panelView(t, p, "exists")
	after, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("overwritten")
	}
}

func TestDemoSaveRig(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	keys := func(keys ...rune) {
		t.Helper()
		for _, key := range keys {
			if sendLibrary(&p, key) != nil {
				t.Fatal("unexpected command")
			}
		}
	}
	keys('o', tea.KeyEnter, 'c', tea.KeyDown, tea.KeyEnter, tea.KeyLeft, 'a', tea.KeyRight, '1', tea.KeyEnter, '2', tea.KeyRight, 'u', 's')
	panelView(t, p, "Save Rig", "Demo session only", "Muted")
	keys('q', 'u', 'i', 'e', 't', tea.KeyEnter)
	panelView(t, p, "Saved", "quiet")
	if len(p.demoSaved) != len(demoRigs)+1 || !p.muted {
		t.Fatal(p.demoSaved)
	}
	keys('s', 'q', 'u', 'i', 'e', 't', tea.KeyEnter)
	panelView(t, p, "already exists")
	keys(tea.KeyEsc, 'o', tea.KeyDown, tea.KeyEnter, tea.KeyUp, tea.KeyLeft, 'o', tea.KeyEnd)
	panelView(t, p, "SAVED quiet")
	keys(tea.KeyEnter, 'd')
	checkUnsaved(t, p, false)
	if !p.memoryB || p.otherInput != -1 {
		t.Fatal(p.View().Content)
	}
	if p.demoIndex != 0 || p.demoCab != "1×12 Alnico.wav" || p.input != 1 || !p.demoKnobs.enabled || p.demoKnobs.db[1] != 1 {
		t.Fatal(p.View().Content)
	}
	keys('s')
	applyPackMessage(&p, tea.BlurMsg{})
	if p.chooser != nil || !p.muted || len(p.demoSaved) != len(demoRigs)+1 {
		t.Fatal("blur")
	}
}

func TestSnapshotStageOrder(t *testing.T) {
	model, _ := testCapture(t, t.TempDir())
	base := config.Preset{Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "drive", Role: "pedal", Kind: "nam", File: model, Mix: 1},
		{ID: "amp", Role: "amp_head", Kind: "nam", File: model, Mix: 1},
	}}}
	m, err := base.Rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	v := m.Settings()
	v.Blocks[0].Mix = .5
	v.Blocks[0].Bypass = true
	v.Blocks[1].InDB = 3
	if err = m.UpdateEffects(v); err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "Amp", base)
	got := p.snapshotRig(base).Rig.Blocks
	if got[0].ID != "drive" || got[0].Mix != .5 || !got[0].Bypass || got[1].ID != "amp" || got[1].InDB != 3 || base.Rig.Blocks[0].Mix != 1 {
		t.Fatal(got)
	}
}
