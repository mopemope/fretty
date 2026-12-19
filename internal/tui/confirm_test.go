package tui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestConfirmQuit(t *testing.T) {
	for _, key := range []rune{0, 'o', '?', tea.KeyF1, tea.KeyF12} {
		p := newDemo()
		p.width, p.height = 38, 10
		sendLibrary(&p, tea.KeyRight)
		sendLibrary(&p, 'u')
		if key != 0 {
			sendLibrary(&p, key)
		}
		if sendLibrary(&p, 'q') != nil || p.quitting || !p.controls.Muted() {
			t.Fatal(p.View().Content)
		}
		view := panelView(t, p, "Unsaved changes", "Quit?", "Input +0 → +1 dB", "Demo saves end", "d Discard", "Esc Cancel")
		if strings.Contains(view, "s Save") {
			t.Fatal(view)
		}
		for _, k := range []rune{'m', 'u', 'q', 's', tea.KeyEnter} {
			sendLibrary(&p, k)
		}
		applyPackMessage(&p, tea.KeyPressMsg{Code: 'd', IsRepeat: true})
		if p.confirm == nil || !p.muted || p.quitting {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyEsc)
		if p.confirm != nil || !p.ampUnsaved() || p.input != 1 || !p.muted {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, 'q')
		if sendLibrary(&p, 'd') == nil || !p.quitting {
			t.Fatal(p.View().Content)
		}
	}
	p := newDemo()
	p.width, p.height = 80, 24
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, 'q')
	if applyPackMessage(&p, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}) == nil || !p.quitting || !p.controls.Muted() {
		t.Fatal(p.View().Content)
	}
}

func TestConfirmDemoLoad(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	for _, k := range []rune{'a', tea.KeyRight, tea.KeyDown, tea.KeyLeft, '2', tea.KeyLeft, '7', 'o', tea.KeyDown, tea.KeyEnter} {
		sendLibrary(&p, k)
	}
	panelView(t, p, "Input", "Output", "Gain A/B", "Gate / EQ", "Stages", "Load NAM", "s Save", "Esc Cancel")
	choice := p.chooser.selected
	sendLibrary(&p, tea.KeyEsc)
	if p.chooser.selected != choice || p.demoIndex != 0 || !p.ampUnsaved() {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, 's')
	panelView(t, p, "Overwrite Rig?")
	sendLibrary(&p, 'y')
	if !p.demoNAM || p.demoIndex != 1 || p.ampUnsaved() || !p.muted || p.demoSaved[0].input != 1 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyRight)
	for _, k := range []rune{tea.KeyUp, tea.KeyEnter, tea.KeyDelete, 'y'} {
		sendLibrary(&p, k)
	}
	panelView(t, p, "Switch to dry?", "d Discard")
	sendLibrary(&p, 'd')
	if len(p.demoBlocks()) != 0 || !p.muted {
		t.Fatal(p.View().Content)
	}
}

func dirtyAmp(t *testing.T) panel {
	t.Helper()
	dir := t.TempDir()
	model, _ := testCapture(t, dir)
	m, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	p := ampPanel(dir)
	port := p.amp
	port.ModelFile, port.Blocks, port.RigDir = model, m.SessionBlocks(model), dir
	p = newPanel(&m.Controls, "Amp", config.Preset{ModelFile: model})
	p.attachAmp(port)
	p.width, p.height = 38, 10
	sendLibrary(&p, tea.KeyRight)
	return p
}

func TestConfirmSaveQuit(t *testing.T) {
	for _, interrupt := range []tea.Msg{nil, tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}} {
		p := dirtyAmp(t)
		sendLibrary(&p, 'q')
		sendLibrary(&p, 's')
		sendLibrary(&p, 'q') // text input, not a second quit
		save := sendLibrary(&p, tea.KeyEnter)
		if save == nil || p.quitting || !p.muted {
			t.Fatal(p.View().Content)
		}
		if interrupt != nil {
			applyPackMessage(&p, interrupt)
		}
		cmd := applyPackMessage(&p, save())
		if p.quitting != (interrupt == nil) || (cmd != nil) != p.quitting || p.ampUnsaved() || !p.muted {
			t.Fatal(p.View().Content)
		}
		saved, err := config.LoadRig(filepath.Join(p.amp.RigDir, "q.json"))
		if err != nil || saved.InputDB != 1 {
			t.Fatal(saved, err)
		}
	}
}

func TestConfirmSaveLoad(t *testing.T) {
	p := dirtyAmp(t)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyEnd)
	if sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("started before confirmation")
	}
	panelView(t, p, "Switch to dry?")
	sendLibrary(&p, 's')
	sendLibrary(&p, 'X')
	sendLibrary(&p, tea.KeyEnter)
	if applyPackMessage(&p, ampSaved{owner: p.chooser, err: errors.New("write failed")}) != nil || p.quitting || p.amp.Next != nil || !p.ampUnsaved() {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Save failed")
	save := sendLibrary(&p, tea.KeyEnter)
	if save == nil {
		t.Fatal(p.View().Content)
	}
	load := applyPackMessage(&p, save())
	if load == nil || p.ampUnsaved() || !p.muted {
		t.Fatal(p.View().Content)
	}
	deliverAmp(t, &p, load)
	if !p.quitting || p.amp.Next == nil || p.amp.Next.Preset.ModelFile != "" {
		t.Fatal(p.View().Content)
	}
}

func TestConfirmInterrupted(t *testing.T) {
	p := dirtyAmp(t)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyEnd)
	sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	if p.confirm != nil || p.chooser != nil || !p.ampUnsaved() || !p.muted {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'q')
	sendLibrary(&p, 's')
	sendLibrary(&p, tea.KeyEsc)
	if p.confirm != nil || p.quitting || !p.ampUnsaved() {
		t.Fatal(p.View().Content)
	}
}

func TestConfirmPathAndLateLoad(t *testing.T) {
	p := dirtyAmp(t)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyEnd)
	sendLibrary(&p, tea.KeyUp)
	sendLibrary(&p, tea.KeyEnter)
	path := p.amp.ModelFile
	applyPackMessage(&p, tea.PasteMsg{Content: path})
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Unsaved changes", "Load "+filepath.Base(path))
	applyPackMessage(&p, tea.PasteMsg{Content: "ignored"})
	sendLibrary(&p, tea.KeyEsc)
	if p.chooser.editing != "Path" || p.chooser.text != path {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEnter)
	load := sendLibrary(&p, 'd')
	if load == nil {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'q')
	deliverAmp(t, &p, load)
	if p.amp.Next != nil || p.quitting || !p.ampUnsaved() {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Quit?", "s Save then quit")
}

func TestConfirmLiveAI(t *testing.T) {
	p := aiPanel(t)
	sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyRight)
	before := p.controls.Settings()
	sendLibrary(&p, 'w')
	panelView(t, p, "Next AI candidate", "Gate / EQ")
	sendLibrary(&p, tea.KeyEsc)
	if p.controls.Settings() != before || p.amp.AI.Slot != 0 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'w')
	sendLibrary(&p, 'd')
	if p.amp.AI.Slot != 1 || !p.muted {
		t.Fatal(p.View().Content)
	}
}
