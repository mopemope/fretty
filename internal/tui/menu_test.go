package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/tuner"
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
		for _, key := range []rune{'u', 's', 't', 'i', 'g', 'e', '?', tea.KeyLeft, tea.KeyRight} {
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
	p := newPanel(&dsp.Controls{}, "Dry", config.Preset{})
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
	panelView(t, p, "REC", "› Edit: EQ (stops recording)", "v Stop")
	sendLibrary(&p, tea.KeyEnter)
	if !p.take.Saving || p.page != 3 || p.menuOpen || p.controls.Muted() {
		t.Fatal(p.View().Content)
	}
}

func ampPanel(dir string) panel {
	p := newPanel(&dsp.Controls{}, "BYPASS", config.Preset{})
	p.width, p.height = 38, 10
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	p.amp = &AmpPort{Dir: dir, Prepare: func(q config.Preset, hash string) (*dsp.Mono, error) {
		if q.ModelFile == "" {
			return &dsp.Mono{}, nil
		}
		return dsp.LoadSessionNAM(q.ModelFile, hash, true)
	}}
	return p
}

func deliverAmp(t *testing.T, p *panel, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal(p.View().Content)
	}
	next, _ := p.Update(cmd())
	*p = next.(panel)
}

func TestChooseNAM(t *testing.T) {
	root := t.TempDir()
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"one", "two", "zz"} {
		folder := filepath.Join(root, dir)
		if err := os.Mkdir(folder, 0700); err != nil {
			t.Fatal(err)
		}
		name := "Clean amp.nam"
		if dir == "zz" {
			name = strings.Repeat("長", 45) + "\x1b.nam"
		}
		if err := os.WriteFile(filepath.Join(folder, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range [][2]int{{38, 10}, {38, 11}, {80, 24}} {
		p := ampPanel(root)
		p.width, p.height = size[0], size[1]
		panelView(t, p, "Muted", "Dry", "o Tones", "u Unmute")
		sendLibrary(&p, 'u')
		sendLibrary(&p, 'k')
		sendLibrary(&p, tea.KeyF1)
		panelView(t, p, "› Tones")
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		panelView(t, p, "Loaded: Dry", "› Clean amp.nam", "one", "two", "Enter Load muted", "Esc Back")
		sendLibrary(&p, tea.KeyDown)
		sendLibrary(&p, '/')
		if p.muted || !p.clicking || p.browser != nil {
			t.Fatal("browse affected audio")
		}
		panelView(t, p, "m Mute before typing")
		if sendLibrary(&p, tea.KeyEnter) != nil || p.muted {
			t.Fatal("Enter after rejected search loaded a NAM")
		}
		cmd := sendLibrary(&p, tea.KeyEnter)
		if !p.muted || p.clicking || p.amp.Next != nil || sendLibrary(&p, tea.KeyEnter) != nil {
			t.Fatal("early or duplicate restart")
		}
		panelView(t, p, "Preparing", "Loaded: Dry")
		deliverAmp(t, &p, cmd)
		if !p.quitting || p.amp.Next == nil || p.amp.Next.Preset.ModelFile != filepath.Join(root, "two", "Clean amp.nam") || !p.amp.Next.Mono.Muted() {
			t.Fatal(p.View().Content)
		}
	}
	p := ampPanel(root)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	target := p.chooser.selected.path
	if err := os.WriteFile(target, append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "Muted", "F5 Rescan", "Changed")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
	if p.chooser.selected.path != "" || sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("replaced selection")
	}
	sendLibrary(&p, tea.KeyDown)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
	panelView(t, p, "Selection changed")
	sendLibrary(&p, '/')
	for _, key := range "two" {
		sendLibrary(&p, key)
	}
	sendLibrary(&p, tea.KeyEnter)
	if len(p.chooser.visible) != 3 || !strings.Contains(p.chooser.selected.path, "/two/") {
		t.Fatal(p.View().Content)
	}
}

func TestChooseNAMCancel(t *testing.T) {
	for _, msg := range []tea.Msg{tea.KeyPressMsg{Code: 'm'}, tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}, tea.KeyPressMsg{Code: tea.KeyEsc}, tea.KeyPressMsg{Code: 'q'}, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}} {
		p := ampPanel("")
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		sendLibrary(&p, tea.KeyDown)
		late := sendLibrary(&p, tea.KeyEnter)
		m, _ := p.Update(msg)
		p = m.(panel)
		if p.chooser != nil {
			sendLibrary(&p, tea.KeyEnter)
		}
		deliverAmp(t, &p, late)
		if !p.muted || p.amp.Next != nil {
			t.Fatal(msg)
		}
	}
}

func TestChooseLocalNAM(t *testing.T) {
	empty := t.TempDir()
	for dir, want := range map[string]string{"": "model_dir unset", empty: "No usable NAM files", filepath.Join(empty, "missing"): "model_dir unavailable"} {
		p := ampPanel(dir)
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		panelView(t, p, want, "Open local .nam…", "Use dry input")
		for _, event := range []recording.Status{{Preparing: true}, {Active: true}, {Saving: true}} {
			p.recorder = &testRecorder{event}
			sendLibrary(&p, tea.KeyEnter)
			panelView(t, p, "Stop recording and wait for save")
			if p.recorder.Status() != event {
				t.Fatal("recording interrupted")
			}
		}
		p.recorder = &testRecorder{}
		sendLibrary(&p, tea.KeyEnter)
		for _, key := range "qm.nam" {
			sendLibrary(&p, key)
		}
		panelView(t, p, "qm.nam")
		sendLibrary(&p, tea.KeyEsc)
		sendLibrary(&p, tea.KeyEnter)
		m, _ := p.Update(tea.PasteMsg{Content: "../nam/testdata/synthetic.nam"})
		p = m.(panel)
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		if p.amp.Next == nil || !filepath.IsAbs(p.amp.Next.Preset.ModelFile) {
			t.Fatal(p.View().Content)
		}
	}
}

func TestChooseNAMScanLifetime(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Clean.NAM")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, msg := range []tea.Msg{tea.KeyPressMsg{Code: tea.KeyEsc}, tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}, tea.KeyPressMsg{Code: 'q'}, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}} {
		p := ampPanel(root)
		cmd := sendLibrary(&p, 'o')
		next, _ := p.Update(msg)
		if next.(panel).chooser != nil || cmd() != nil {
			t.Fatal("scan not canceled", msg)
		}
	}
	p := ampPanel(root)
	ctx, cancel := context.WithCancel(t.Context())
	p.scanCtx = ctx
	cmd := sendLibrary(&p, 'o')
	cancel()
	if cmd() != nil {
		t.Fatal("scan survived session")
	}
	p = ampPanel(root)
	late := sendLibrary(&p, 'o')()
	sendLibrary(&p, tea.KeyEsc)
	if err := os.WriteFile(path, []byte("{} "), 0600); err != nil {
		t.Fatal(err)
	}
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	current := p.chooser.selected
	next, _ := p.Update(late)
	p = next.(panel)
	if current.hash == "" || current == late.(scanResult).entries[0].choice || p.chooser.selected != current {
		t.Fatal("stale scan published")
	}
}

func TestDemoTonesMenu(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, tea.KeyF1)
	view := panelView(t, p, "1/4", "› Tones", "Amp", "F12 Play", "Session only", "Esc Close")
	if strings.Contains(view, "unavailable") {
		t.Fatal(view)
	}
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyDown)
	panelView(t, p, "3/4", "› F5 FX")
	sendLibrary(&p, tea.KeyDown)
	panelView(t, p, "4/4", "› F12 Play")
	sendLibrary(&p, tea.KeyUp)
	sendLibrary(&p, tea.KeyUp)
	panelView(t, p, "2/4", "› Amp")
	sendLibrary(&p, tea.KeyUp)
	if cmd := sendLibrary(&p, tea.KeyEnter); cmd != nil || p.menuOpen || p.chooser == nil || p.muted {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "DEMO", unsavedLoadWarning, "Ember 45")
	sendLibrary(&p, tea.KeyEsc)
	panelView(t, p, "Unsaved", "DEMO")
	sendLibrary(&p, 'o')
	panelView(t, p, "Ember 45", unsavedLoadWarning)
}

func TestEmptyTonesNextStep(t *testing.T) {
	dir := t.TempDir()
	p := ampPanel(dir)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	panelView(t, p, "No usable NAM files", "Tab twice", "Get NAM", "F5 Rescan", "Enter Type path", "Esc Back")
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyTab)
	if p.chooser.tab != tabGet {
		t.Fatal(p.View().Content)
	}

	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyTab)
	testCapture(t, dir)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
	view := panelView(t, p, "Full Rig.nam", "/ Search", "F5 Rescan")
	if strings.Contains(view, "Tab twice") {
		t.Fatal(view)
	}
}

func TestMenuQuickViews(t *testing.T) {
	p := ampPanel("")
	p.width, p.height = 80, 24
	sendLibrary(&p, tea.KeyF1)
	panelView(t, p, "F10 Rhythm", "F12 Play")
	sendLibrary(&p, tea.KeyF10)
	if p.menuOpen || p.rhythm == nil {
		t.Fatal("rhythm shortcut")
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyF1)
	sendLibrary(&p, tea.KeyF12)
	if p.menuOpen || !p.playingView() {
		t.Fatal("play shortcut")
	}
	sendLibrary(&p, tea.KeyEsc)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	for _, size := range [][2]int{{38, 10}, {80, 24}} {
		p.width, p.height = size[0], size[1]
		panelView(t, p, "model_dir unset", "config paths", "[audio]", "Open local .nam", "Use dry input")
	}
}
