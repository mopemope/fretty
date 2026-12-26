package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/practice"
)

func TestPracticeUndoSectionsAndReset(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyRight, 'a', tea.KeyRight, 'b', '-', 'g', '1')
	applyPackMessage(&p, tea.PasteMsg{Content: strings.Repeat("曲", 33)})
	panelView(t, p, "max 96 bytes")
	showKeys(&p, 'A', tea.KeyEnter, 's', tea.KeyTab)
	m := p.practice
	saved := m.settings
	showKeys(&p, tea.KeyDelete, '1')
	panelView(t, p, "Ctrl+Z Undo", "1 +")
	sendLibrary(&p, 'r')
	panelView(t, p, "Loop reset", "Ctrl+Z Undo", "Esc Back")
	sendHistoryKey(&p, 'z')
	if m.settings != saved || m.frame != saved.A || m.sections[0] != nil || !p.practiceUnsaved() {
		t.Fatal("reset undo changed slots or lost cursor", m.settings, m.frame)
	}
	sendHistoryKey(&p, 'z')
	panelView(t, p, "1 A", "Ctrl+Y Redo")
	if p.practiceUnsaved() {
		t.Fatal("undo did not reach saved section")
	}
	sendHistoryKey(&p, 'y')
	sendHistoryKey(&p, 'y')
	if m.sections[0] != nil || m.settings.Loop || m.frame != 0 {
		t.Fatal("redo did not restore reset")
	}
	sendHistoryKey(&p, 'z')
	showKeys(&p, 'c')
	sendHistoryKey(&p, 'y')
	panelView(t, p, "Nothing to redo", "Practice *")
}

func TestPracticeUndoPlaybackAndReload(t *testing.T) {
	p, _ := practiceScreen(t)
	path := practiceWAV(t, 48000)
	openPracticeWAV(t, &p, path)
	m := p.practice
	showKeys(&p, 'u')
	applyPackMessage(&p, sendLibrary(&p, ' ')())
	m.player.Mix(make([]float32, 2048), make([]float32, 2048))
	frame := m.player.Status().Frame
	sendLibrary(&p, ',')
	for range 4 {
		applyPackMessage(&p, tea.KeyPressMsg{Code: ',', IsRepeat: true})
	}
	if m.settings.Volume != -23 {
		t.Fatal(m.settings.Volume)
	}
	sendHistoryKey(&p, 'z')
	if !p.muted || !p.controls.Muted() || m.player.Status().Playing || m.frame != frame || p.practiceUnsaved() {
		t.Fatal("undo must mute and restore one held-key edit", m.settings, m.frame)
	}
	showKeys(&p, tea.KeyRight, tea.KeyDown)
	out := p.output
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Nothing to undo")
	if p.output != out || m.frame != frame+practice.Rate {
		t.Fatal("gain or seek was treated as a Practice edit")
	}
	sendHistoryKey(&p, 'y')
	if m.settings.Volume != -23 || !p.muted || m.player.Status().Playing {
		t.Fatal("redo resumed playback or lost the edits")
	}
	loadPracticeWAV(t, &p, path, true)
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Nothing to undo")
	sendHistoryKey(&p, 'y')
	panelView(t, p, "Nothing to redo")
}

func TestPracticePitchHistoryAndPeakShortcut(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	p.width, p.height = 38, 10
	panelView(t, p, "OFF z/x +0st")
	showKeys(&p, 'l', 's')
	p.held.Output = 1
	sendLibrary(&p, 'x')
	panelView(t, p, "Practice *", "ON z/x +1st", "CLIP POST held", "Shift+X Clear peaks", "Esc Back")
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'x', Mod: tea.ModShift})
	if v := panelView(t, p, "ON z/x +1st", "Peaks cleared", "Esc Back"); strings.Contains(v, "CLIP") {
		t.Fatal(v)
	}
	sendLibrary(&p, tea.KeyTab)
	sendHistoryKey(&p, 'z')
	if p.practiceUnsaved() || p.practice.settings.Transpose != 0 {
		t.Fatal("undo did not restore the saved pitch")
	}
	sendHistoryKey(&p, 'y')
	panelView(t, p, "Practice *", "ON z/x +1st")
}

func TestPracticeTimeline(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, tea.KeyRight, 'a', tea.KeyRight, 'b')
	p.held.Input = 1
	for h := 10; h <= 16; h++ {
		p.width, p.height = 38, h
		v := panelView(t, p, "CLIP PRE", "Stopped", "u Live → Space", "m Mute", "Esc Back", "A 00:01.000", "B 00:02.000")
		if strings.Contains(v, "▼") != (h >= 14) {
			t.Fatal(v)
		}
		if h >= 14 {
			panelView(t, p, "·A━", "━B·", "Ctrl+Z Undo", "Ctrl+Y Redo")
		}
	}
	n := 600 * practice.Rate
	for _, a := range []int{0, n / 2, n - practice.MinLoop} {
		s := practice.Settings{A: a, B: a + practice.MinLoop}
		cursor, bar := practiceTimeline(68, n, n, s)
		if ansi.StringWidth(cursor) != 68 || ansi.StringWidth(bar) != 68 || !strings.Contains(bar, "AB") {
			t.Fatal(cursor, bar)
		}
		for pos, mark := range map[int]rune{s.A: 'A', s.B: 'B'} {
			cursor, _ := practiceTimeline(68, pos, n, s)
			if []rune(bar)[ansi.StringWidth(cursor)-1] != mark {
				t.Fatal("misaligned marker", cursor, bar)
			}
		}
	}
}
