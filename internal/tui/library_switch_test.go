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
	checkLibraryView(t, p, "適用を準備中", `新規\n🎸`, "Esc 取消", "m 消音")
	stale := first().(libraryResult)
	sendLibrary(&p, 'v')
	checkLibraryView(t, p, "試聴を準備中")
	m, latest := p.Update(stale)
	p = m.(panel)
	if latest == nil || stale.request.ID == 0 || p.browser.request.ID == stale.request.ID {
		t.Fatal("request not replaced")
	}
	stale.err = errors.New("stale")
	m, _ = p.Update(stale)
	if view := checkLibraryView(t, m.(panel), "試聴を準備中"); strings.Contains(view, "stale") {
		t.Fatal(view)
	}
	result := latest()
	m, _ = m.Update(result)
	m, _ = m.Update(result)
	p = m.(panel)
	if view := checkLibraryView(t, p, "試聴 切替中", "Esc 取消", "m 消音"); strings.Contains(view, "完了") || p.controls != old || s.Return != nil {
		t.Fatal(view)
	}
	m, _ = p.Update(meterTick{})
	p = m.(panel)
	checkLibraryView(t, p, "試聴完了", "y 確定 / n 元に戻す", "新規")
	back := sendLibrary(&p, 'n')
	checkLibraryView(t, p, "復帰を準備中", "original")
	m, _ = p.Update(back())
	checkLibraryView(t, m.(panel), "復帰 切替中")
	m, _ = m.Update(meterTick{})
	checkLibraryView(t, m.(panel), "復帰完了", "original")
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
		view := checkLibraryView(t, p, "適用完了", "消音中", "Confirmed", "MUTED")
		if strings.Contains(view, "取り消し") || !p.muted || !p.controls.Muted() || s.Next != nil {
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
		checkLibraryView(t, m.(panel), "切替を取り消しました")
		if s.Next != nil || s.Return != nil {
			t.Fatal("canceled preview committed")
		}
	}
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	s.PreparePlayback = func(context.Context, config.Preset) (*library.Ready, error) { return nil, errors.New("bad\nrig") }
	cmd := sendLibrary(&p, 'p')
	if view := checkLibraryView(t, p, "適用を準備中", "MUTED", "Esc 取消"); strings.Contains(view, "m 消音") {
		t.Fatal(view)
	}
	m, _ := p.Update(cmd())
	checkLibraryView(t, m.(panel), "切替失敗・元のRigを維持", `bad\nrig`, "MUTED")
}

func TestSwitchFeedbackFallback(t *testing.T) {
	p, s := livePanel(t, false)
	cmd := sendLibrary(&p, 'p')
	m, _ := p.Update(cmd())
	m, _ = m.Update(meterTick{})
	view := checkLibraryView(t, m.(panel), "停止式で切替", "MUTED")
	if strings.Contains(view, "完了") || strings.Contains(view, "切替済み") || s.RestartNotice == nil || s.RestartNotice.Action != "適用" || !s.Next.Mono.Muted() {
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
	s.RestartNotice = &library.SwitchRequest{ID: 3}
	p.browser.consumeRestartNotice()
	if s.RestartNotice != nil {
		t.Fatal("notice not consumed")
	}
	checkLibraryView(t, p, "切替済み・消音中 / u で発音", "MUTED")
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
		checkLibraryView(t, p, "適用を準備中", "Esc 取消", "m 消音")
	}
	sendLibrary(&p, tea.KeyEsc)
	m, _ := p.Update(<-done)
	checkLibraryView(t, m.(panel), "切替を取り消しました")
	if s.Next != nil || p.controls.Muted() {
		t.Fatal("unexpected change during preparation")
	}
}
