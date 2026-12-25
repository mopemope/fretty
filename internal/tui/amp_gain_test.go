package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestAmpGainKnob(t *testing.T) {
	p := newDemo()
	p.width, p.height = 112, 28
	sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyRight)
	panelView(t, p, "› 2 GAIN", "+1 dB")
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Trim -0.5 dB", "Enter Off")
	sendLibrary(&p, 'a')
	panelView(t, p, "GAIN B")
	sendLibrary(&p, 'a')
	for _, p.width = range []int{38, 46, 55, 56, 68, 80, 100, 112} {
		for _, p.height = range []int{10, 13, 18, 24, 28} {
			view := ansi.Strip(panelView(t, p, "GAIN", "+1 dB", "Muted"))
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) >= p.width {
					t.Fatal(view)
				}
			}
			if p.width == 80 && p.height == 24 {
				checkFrame(t, p, view)
			}
		}
	}
}

func TestAmpGainSave(t *testing.T) {
	p := dirtyAmp(t)
	sendHistoryKey(&p, 'z')
	showKeys(&p, '2', '=', '3', tea.KeyEnter, tea.KeyEnter)
	a := dsp.AmpGain{DB: 3, Compensate: true}
	if got := p.controls.Settings().Blocks[0].AmpGain; got != a || !p.ampUnsaved() {
		t.Fatal(got, p.View().Content)
	}
	sendHistoryKey(&p, 'z')
	if p.controls.Settings().Blocks[0].AmpGain.Compensate {
		t.Fatal("undo")
	}
	sendHistoryKey(&p, 'y')
	showKeys(&p, 'a', tea.KeyLeft)
	b := a.Swapped()
	b.DB = -1
	if p.controls.Settings().Blocks[0].AmpGain != b {
		t.Fatal(p.View().Content)
	}
	changes := strings.Join(p.saveChanges(), " ")
	for _, label := range []string{"GAIN A", "Trim A", "GAIN B"} {
		if !strings.Contains(changes, label) {
			t.Fatal(changes)
		}
	}
	dir := p.amp.RigDir
	if err := library.SaveAs(dir, "gain.json", p.ampSnapshot()); err != nil {
		t.Fatal(err)
	}
	q, err := config.LoadRig(filepath.Join(dir, "gain.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := q.Rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	p = newPanel(&m.Controls, "saved", q)
	p.width, p.height = 80, 24
	if !p.memoryB || m.Settings().Blocks[0].AmpGain != b {
		t.Fatal(q)
	}
	sendLibrary(&p, 'a')
	if p.memoryB || m.Settings().Blocks[0].AmpGain != b.Swapped() {
		t.Fatal(m.Settings())
	}
	sendHistoryKey(&p, 'z')
	if !p.memoryB || m.Settings().Blocks[0].AmpGain != b {
		t.Fatal(m.Settings())
	}
}

func TestGainTargetsAmps(t *testing.T) {
	r := dsp.Rig{}
	for i, role := range []string{"pedal", "amp_head", "power_amp"} {
		r.Blocks = append(r.Blocks, dsp.Block{ID: role, Kind: "nam", File: "../nam/testdata/synthetic.nam", Role: role, Mix: 1, InDB: i})
	}
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "amps", config.Preset{Rig: &r})
	p.width, p.height = 80, 24
	showKeys(&p, '2', tea.KeyLeft, '2', tea.KeyRight)
	panelView(t, p, "› 2 GAIN 3")
	for i, want := range []int{0, -1, 1} {
		b := m.Settings().Blocks[i]
		if b.AmpGain.DB != want || b.InDB != i {
			t.Fatal(i, b)
		}
	}
	showKeys(&p, '2', '0')
	if m.Settings().Blocks[1].AmpGain.DB != 0 {
		t.Fatal("reset")
	}
	if p.applyNumber("13", 0) == "" || p.applyNumber("-13", 0) == "" {
		t.Fatal("invalid gain")
	}
	showKeys(&p, tea.KeyLeft, 'u', '0')
	if m.Settings().Blocks[1].AmpGain.DB != -1 {
		t.Fatal("unconfirmed gain increase")
	}
	sendLibrary(&p, '0')
	if m.Settings().Blocks[1].AmpGain.DB != 0 {
		t.Fatal("reset failed")
	}
}
