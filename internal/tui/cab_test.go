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
	"github.com/mopemope/fretty.go/internal/recording"
)

func TestCabChooser(t *testing.T) {
	dir := t.TempDir()
	model, _ := testCapture(t, dir)
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff7f")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Open.wav")
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, wav)
	write(filepath.Join(dir, "bad.wav"), []byte("bad"))
	m, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(model); err != nil {
		t.Fatal(err)
	}
	start := func(m *dsp.Mono) panel {
		p := newPanel(&m.Controls, "amp", config.Preset{ModelFile: model})
		p.amp = &AmpPort{ModelFile: model, IRDir: dir, CabFile: m.SessionCabFile(), PrepareCab: m.WithCabIR, Audition: Audition{model, m.SessionNAMHash()}}
		p.width, p.height = 38, 10
		return p
	}
	p := start(m)
	panelView(t, p, "c Cab IR")
	sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, 'u')
	deliverAmp(t, &p, sendLibrary(&p, 'c'))
	if view := panelView(t, p, "CAB IR", "Open.wav", "Enter Load muted"); strings.Contains(view, "bad.wav") || strings.Contains(view, "Remove Cab") {
		t.Fatal(view)
	}
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, 'a')
	panelView(t, p, "Selected Cab IR")
	sendLibrary(&p, tea.KeyEsc)
	p.take = recording.Status{Saving: true}
	if sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("loaded during save")
	}
	p.take = recording.Status{}
	write(path, []byte("changed"))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "F5 Rescan", "Muted")
	if p.amp.Next != nil || !m.Muted() {
		t.Fatal("stale capture")
	}
	write(path, wav)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
	cmd := sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, tea.KeyEsc)
	deliverAmp(t, &p, cmd)
	if p.amp.Next != nil {
		t.Fatal("late load accepted")
	}
	deliverAmp(t, &p, sendLibrary(&p, 'c'))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	next := p.amp.Next
	if next == nil || !next.Mono.Muted() || next.Mono.Settings().Master.Bass != 1 || next.Mono.SessionCabFile() != path || next.Preset.ModelFile != model || next.Preset.OutputDB != -1 || next.Audition != p.amp.Audition {
		t.Fatal(next)
	}
	p = start(next.Mono)
	p.width, p.height = 80, 24
	panelView(t, p, "CAB / IR", "Open.wav", "Input → NAM → Cab IR → Output")
	deliverAmp(t, &p, sendLibrary(&p, 'c'))
	sendLibrary(&p, tea.KeyEnd)
	panelView(t, p, "Enter Remove muted")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil || p.amp.Next.Mono.SessionCabFile() != "" || p.amp.Next.Mono.SessionNAMHash() != m.SessionNAMHash() {
		t.Fatal("cab removal")
	}
	p = start(p.amp.Next.Mono)
	p.amp.IRDir = ""
	deliverAmp(t, &p, sendLibrary(&p, 'c'))
	panelView(t, p, "Open local .wav")
	sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, tea.PasteMsg{Content: path})
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil || p.amp.Next.Mono.SessionCabFile() != path {
		t.Fatal("local Cab without ir_dir")
	}
}
