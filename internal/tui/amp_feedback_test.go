package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestAmpMuteFeedback(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	panelView(t, p, "Muted", "Startup")
	sendLibrary(&p, 'u')
	panelView(t, p, "Save mutes")
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	if p.muted || p.muteReason != "" {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'm')
	panelView(t, p, "Muted", "Manual")
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyRight)
	p.width, p.height = 38, 10
	sendLibrary(&p, 'o')
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	applyPackMessage(&p, meterTick{})
	panelView(t, p, "Focus lost", "Muted", "Unsaved", "u Unmute", "POST")
	sendLibrary(&p, 'u')
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 37, Height: 10})
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
	panelView(t, p, "Window too small", "Muted", "Unsaved", "u Unmute")
	sendLibrary(&p, 'u')
	if p.muteReason != "" || p.muted {
		t.Fatal(p.View().Content)
	}
}

func TestTunerMuteFeedback(t *testing.T) {
	p := ampPanel(t.TempDir())
	sendLibrary(&p, 'u')
	sendLibrary(&p, 't')
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	panelView(t, p, "Focus lost", "TUNER", "Muted")
	sendLibrary(&p, 'u')
	panelView(t, p, "Play one string", "Live")
}

func TestAmpResultFeedback(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, 's')
	sendLibrary(&p, tea.KeyEsc)
	applyPackMessage(&p, meterTick{})
	panelView(t, p, "Save canceled", "Muted", "Unsaved", "u Unmute")
	sendLibrary(&p, 'o')
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, 'd')
	view := panelView(t, p, "Loaded NAM", "Ember 45", "Muted", "u Unmute")
	if strings.Contains(view, "Save canceled") || strings.Contains(view, "Unsaved") {
		t.Fatal(view)
	}
	sendLibrary(&p, 'u')
	if strings.Contains(p.View().Content, "Loaded NAM") {
		t.Fatal(p.View().Content)
	}
}

func TestAmpLoadInterrupted(t *testing.T) {
	for _, failed := range []bool{false, true} {
		p := ampPanel(t.TempDir())
		sendLibrary(&p, 'u')
		p.chooser = &chooser{}
		result := p.beginCapture()
		want := "Load canceled"
		if failed {
			result.err = errors.New("invalid model")
			applyPackMessage(&p, result)
			panelView(t, p, "invalid model")
			want = "Load failed"
		}
		sendLibrary(&p, tea.KeyEsc)
		applyPackMessage(&p, result)
		panelView(t, p, want, "previous tone kept", "Muted", "u Unmute")
		if p.amp.Next != nil {
			t.Fatal("late load accepted")
		}
	}
}
