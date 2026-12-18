package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestSwitchFeedbackRequest(t *testing.T) {
	p, s := livePanel(t, true)
	old := p.controls
	p.browser.draft.Preset.Name = "新規\n🎸" + strings.Repeat("音", 100)
	first := sendLibrary(&p, 'p')
	sendLibrary(&p, '?')
	if p.help || p.browser.helpPage != 0 {
		t.Fatal("help during preparation")
	}
	checkLibraryView(t, p, "Apply preparing", `新規\n🎸`, "Esc Back", "m Mute")
	stale := first().(libraryResult)
	sendLibrary(&p, 'v')
	checkLibraryView(t, p, "Preview preparing")
	m, latest := p.Update(stale)
	p = m.(panel)
	if latest == nil || stale.request.ID == 0 || p.browser.request.ID == stale.request.ID {
		t.Fatal("request not replaced")
	}
	stale.err = errors.New("stale")
	m, _ = p.Update(stale)
	if view := checkLibraryView(t, m.(panel), "Preview preparing"); strings.Contains(view, "stale") {
		t.Fatal(view)
	}
	result := latest()
	m, _ = m.Update(result)
	m, _ = m.Update(result)
	p = m.(panel)
	sendLibrary(&p, '?')
	if p.help || p.browser.helpPage != 0 {
		t.Fatal("help during fade")
	}
	if view := checkLibraryView(t, p, "Preview Switching", "Esc Back", "m Mute"); strings.Contains(view, " done") || p.controls != old || s.Return != nil {
		t.Fatal(view)
	}
	m, _ = p.Update(meterTick{})
	p = m.(panel)
	checkLibraryView(t, p, "Preview done", "y Keep / n Revert", "新規")
	back := sendLibrary(&p, 'n')
	checkLibraryView(t, p, "Revert preparing", "original")
	m, _ = p.Update(back())
	checkLibraryView(t, m.(panel), "Revert Switching")
	m, _ = m.Update(meterTick{})
	checkLibraryView(t, m.(panel), "Revert done", "original")
}

func TestSwitchFeedbackLateMute(t *testing.T) {
	for _, event := range []tea.Msg{tea.KeyPressMsg{Code: 'm'}, tea.KeyPressMsg{Code: tea.KeyEsc}, tea.BlurMsg{}, tea.WindowSizeMsg{Width: 30, Height: 9}} {
		p, s := livePanel(t, true)
		p.browser.draft.Preset.Name = "Confirmed"
		cmd := sendLibrary(&p, 'p')
		m, _ := p.Update(cmd())
		m, _ = m.Update(event)
		m, _ = m.Update(meterTick{})
		m, _ = m.Update(tea.WindowSizeMsg{Width: 38, Height: 10})
		p = m.(panel)
		view := checkLibraryView(t, p, "Apply done", "Muted", "Confirmed", "Muted")
		if strings.Contains(view, "canceled") || !p.muted || !p.controls.Muted() || s.Next != nil {
			t.Fatal(view)
		}
	}
}

func TestSwitchFeedbackCancelAndError(t *testing.T) {
	for _, event := range []tea.Msg{tea.KeyPressMsg{Code: tea.KeyEsc}, tea.BlurMsg{}} {
		p, s := livePanel(t, true)
		cmd := sendLibrary(&p, 'v')
		m, _ := p.Update(event)
		m, _ = m.Update(cmd())
		checkLibraryView(t, m.(panel), "Switch canceled")
		if s.Next != nil || s.Return != nil {
			t.Fatal("canceled preview committed")
		}
	}
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	s.PreparePlayback = func(context.Context, config.Preset) (*library.Ready, error) { return nil, errors.New("bad\nrig") }
	cmd := sendLibrary(&p, 'p')
	if view := checkLibraryView(t, p, "Apply preparing", "Muted", "Esc Back"); strings.Contains(view, "m Mute") {
		t.Fatal(view)
	}
	m, _ := p.Update(cmd())
	checkLibraryView(t, m.(panel), "Switch failed, kept previous Rig", `bad\nrig`, "Muted")
}

func TestSwitchFeedbackFallback(t *testing.T) {
	p, s := livePanel(t, false)
	cmd := sendLibrary(&p, 'p')
	m, _ := p.Update(cmd())
	m, _ = m.Update(meterTick{})
	view := checkLibraryView(t, m.(panel), "Restart", "Muted")
	if strings.Contains(view, " done") || strings.Contains(view, "Switched") || s.RestartNotice == nil || s.RestartNotice.Action != "Apply" || !s.Next.Mono.Muted() {
		t.Fatal(view)
	}
}

func TestSwitchRestartNoticeOnce(t *testing.T) {
	p, s := testLibrary(t)
	s.SwitchID = 3
	s.RestartNotice = &library.SwitchRequest{ID: 2}
	p.browser.consumeRestartNotice()
	if s.RestartNotice != nil || p.browser.notice != "" {
		t.Fatal("stale restart notice")
	}
	s.RestartNotice = &library.SwitchRequest{ID: 3, Target: "音色"}
	p.browser.consumeRestartNotice()
	if s.RestartNotice != nil {
		t.Fatal("notice not consumed")
	}
	for _, closeKey := range []rune{'?', tea.KeyEsc} {
		sendLibrary(&p, '?')
		checkLibraryView(t, p, "Help / Amp")
		sendLibrary(&p, 'u')
		sendLibrary(&p, closeKey)
		if p.quitting || !p.controls.Muted() {
			t.Fatal("help leaked a key")
		}
		checkLibraryView(t, p, "Switched, Muted / u Unmute", "音色")
	}
	sendLibrary(&p, 'u')
	p.browser.consumeRestartNotice()
	if p.browser.notice != "" || p.muted {
		t.Fatal(p.View().Content)
	}
}

func TestSwitchFeedbackSlowPreparation(t *testing.T) {
	p, s := livePanel(t, true)
	started := make(chan struct{})
	s.PreparePlayback = func(ctx context.Context, _ config.Preset) (*library.Ready, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	cmd := sendLibrary(&p, 'p')
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	<-started
	for range 3 {
		m, _ := p.Update(meterTick{})
		p = m.(panel)
		checkLibraryView(t, p, "Apply preparing", "Esc Back", "m Mute")
	}
	sendLibrary(&p, tea.KeyEsc)
	m, _ := p.Update(<-done)
	checkLibraryView(t, m.(panel), "Switch canceled")
	if s.Next != nil || p.controls.Muted() {
		t.Fatal("unexpected change during preparation")
	}
}
