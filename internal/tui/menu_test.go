package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/recording"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func choosePanel(t *testing.T, p *panel, index int) {
	t.Helper()
	panelView(t, *p, "F1 Go to")
	sendLibrary(p, tea.KeyF1)
	if !p.menuOpen || p.menuIndex != p.page {
		t.Fatal("initial selection")
	}
	for i := p.page; i < index; i++ {
		sendLibrary(p, tea.KeyDown)
	}
	for i := p.page; i > index; i-- {
		sendLibrary(p, tea.KeyUp)
	}
	if p.menuIndex != index {
		t.Fatal(p.View().Content)
	}
}

func TestMenuActions(t *testing.T) {
	for index, shortcut := range map[int]string{3: "eee", menuTuner: "t", menuLibrary: "i"} {
		setup := func() panel {
			p, _ := testLibrary(t)
			p.latest = func() tuner.Reading { return tuner.Reading{} }
			if index != menuLibrary {
				p.browser = nil
				p.recorder = &testRecorder{}
			}
			for _, key := range "ukv" {
				sendLibrary(&p, key)
			}
			return p
		}
		p, want := setup(), setup()
		before := p.controls.Settings()
		choosePanel(t, &p, index)
		for _, key := range []rune{'u', 'v', 's', 't', 'i', 'g', 'e', '?', tea.KeyLeft, tea.KeyRight} {
			if sendLibrary(&p, key) != nil {
				t.Fatal(key)
			}
		}
		for _, key := range []rune{tea.KeyEnter, tea.KeyEsc, tea.KeyF1} {
			next, _ := p.Update(tea.KeyPressMsg{Code: key, IsRepeat: true})
			p = next.(panel)
		}
		if !p.menuOpen || p.page != 0 || p.tuning() || p.controls.Muted() || !p.clicking || p.take != want.take || p.controls.Settings() != before || p.browser != nil && p.browser.visible {
			t.Fatal(p.View().Content)
		}
		if sendLibrary(&p, tea.KeyEnter) != nil {
			t.Fatal("unexpected command")
		}
		for _, key := range shortcut {
			sendLibrary(&want, key)
		}
		if p.menuOpen || p.page != want.page || p.field != want.field || p.generation != want.generation || p.controls.Generation() != want.controls.Generation() || p.controls.Muted() != want.controls.Muted() || p.clicking != want.clicking || p.take != want.take || p.controls.Settings() != want.controls.Settings() {
			t.Fatal(p.View().Content)
		}
		if index == menuLibrary {
			if !p.browser.visible || !p.controls.Muted() || p.browser.unsaved() || p.browser.session.Next != nil {
				t.Fatal(p.View().Content)
			}
		} else if !p.take.Saving {
			t.Fatal(p.take)
		}
		if index == 3 {
			panelView(t, p, "EQ 3/4")
			sendLibrary(&p, tea.KeyDown)
			choosePanel(t, &p, 3)
			sendLibrary(&p, tea.KeyEnter)
			if p.field != 1 {
				t.Fatal("same page reset")
			}
			choosePanel(t, &p, 0)
			sendLibrary(&p, tea.KeyEsc)
			if p.page != 3 || p.menuOpen || p.quitting {
				t.Fatal("leaked Esc")
			}
			choosePanel(t, &p, 0)
			sendLibrary(&p, tea.KeyEnter)
			if p.page != 0 || p.quitting {
				t.Fatal("Amp")
			}
		}
	}
}

func TestMenuDisabledAndRecheck(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	choosePanel(t, &p, 1)
	panelView(t, p, "no Rig", "no real input", "unavailable")
	for i := 1; i <= menuLibrary; i++ {
		sendLibrary(&p, tea.KeyEnter)
		if !p.menuOpen || !p.controls.Muted() || p.page != 0 || p.tuning() {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyDown)
	}
	for _, change := range []func(*panel){
		func(p *panel) { p.browser.busy = true }, func(p *panel) { p.browser.switching = true },
		func(p *panel) { p.browser.session.Return = &library.Ready{} }, func(p *panel) { p.browser.exitAction = "back" },
		func(p *panel) { p.latest = nil }, func(p *panel) { p.browser.prompt = "Filter" },
	} {
		p, _ = testLibrary(t)
		p.latest = func() tuner.Reading { return tuner.Reading{} }
		choosePanel(t, &p, menuTuner)
		change(&p)
		if sendLibrary(&p, tea.KeyEnter) != nil || p.tuning() || !p.controls.Muted() || p.browser.session.Next != nil {
			t.Fatal("stale destination")
		}
	}
}

func TestMenuSmallAndSafety(t *testing.T) {
	for _, msg := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}, tea.KeyPressMsg{Code: 'm'}, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}} {
		p, _ := testLibrary(t)
		p.browser = nil
		p.recorder = &testRecorder{}
		p.held.Input = 1
		p.take = recording.Status{Path: "/録音/保存先  v Stop/テスト.wav"}
		sendLibrary(&p, 'u')
		choosePanel(t, &p, menuLibrary)
		view := panelView(t, p, "› Library", "Esc Close", "Live", "m Mute", "CLIP", "保存先  v Stop", "テスト.wav")
		if strings.Contains(view, "Edit: Rig") {
			t.Fatal(view)
		}
		next, cmd := p.Update(msg)
		p = next.(panel)
		if !p.controls.Muted() || (p.blurred || p.small()) && p.menuOpen || msg == (tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}) && (!p.quitting || cmd == nil) {
			t.Fatal(msg)
		}
	}
}

func TestMenuPriority(t *testing.T) {
	for _, keys := range []string{"?", "t", "i", "i/", "id" + string(tea.KeyEsc), "preview", "compare"} {
		p, s := testLibrary(t)
		p.latest = func() tuner.Reading { return tuner.Reading{} }
		switch keys {
		case "preview":
			s.Return = &library.Ready{}
		case "compare":
			p.comparison = &Comparison{}
		default:
			for _, c := range keys {
				sendLibrary(&p, c)
			}
		}
		sendLibrary(&p, tea.KeyF1)
		if p.menuOpen || strings.Contains(p.View().Content, "F1 Go to") && !p.help {
			t.Fatal(keys)
		}
	}
}

func TestMenuRecordingChanges(t *testing.T) {
	p, _ := testLibrary(t)
	p.browser = nil
	rec := &testRecorder{}
	p.recorder = rec
	sendLibrary(&p, 'u')
	choosePanel(t, &p, menuLibrary)
	for _, key := range []rune{'v', 's', tea.KeyEnter} {
		if sendLibrary(&p, key) != nil || !p.menuOpen || rec.event.Generation != 0 || p.controls.Muted() {
			t.Fatal("disabled action")
		}
	}
	rec.event = recording.Status{Generation: 1, Active: true}
	next, _ := p.Update(meterTick{})
	p = next.(panel)
	sendLibrary(&p, tea.KeyEnter)
	if !rec.event.Active || !p.menuOpen {
		t.Fatal("disabled item stopped recording")
	}
	for i := menuLibrary; i > 3; i-- {
		sendLibrary(&p, tea.KeyUp)
	}
	if strings.Contains(panelView(t, p, "REC", "› Edit: EQ (stops recording)"), "v Stop") {
		t.Fatal("inactive key")
	}
	sendLibrary(&p, tea.KeyEnter)
	if !p.take.Saving || p.page != 3 || p.menuOpen || p.controls.Muted() {
		t.Fatal(p.View().Content)
	}
}
