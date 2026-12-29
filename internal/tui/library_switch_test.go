package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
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

func TestPreviewRevertPreservesAmpEdits(t *testing.T) {
	for _, mode := range []string{"live", "restart", "fallback"} {
		t.Run(mode, func(t *testing.T) {
			p, s := livePanel(t, mode != "fallback")
			showKeys(&p, tea.KeyEsc, 'm', tea.KeyLeft, 'a', '3', tea.KeyRight, tea.KeyUp)
			want := p.ampState()
			changes := p.saveChanges()
			if !p.ampUnsaved() || !p.memoryB || want.edit.Master.Bass != 1 {
				t.Fatal("missing initial changes", changes)
			}
			if mode == "restart" {
				sendLibrary(&p, 'i')
			} else {
				showKeys(&p, 'u', 'g')
			}
			sendLibrary(&p, 'd')
			for _, key := range []rune{'v', 'n'} {
				cmd := sendLibrary(&p, key)
				if cmd != nil && !p.quitting {
					applyPackMessage(&p, cmd())
				}
				if p.browser.poll != nil {
					applyPackMessage(&p, meterTick{})
				}
				if mode != "live" {
					if !p.quitting || s.Next == nil || !s.Next.Mono.Muted() {
						t.Fatal("missing muted restart", p.View().Content)
					}
					p = sessionPanel(s.Next, s)
					s.Next = nil
				}
				if key == 'v' && (s.Return == nil || len(p.rig.Blocks) != 2 || p.ampUnsaved()) {
					t.Fatal("preview inherited original edits")
				}
			}
			if p.ampState() != want || s.BeforePreview != nil || s.Return != nil || !reflect.DeepEqual(p.saveChanges(), changes) {
				t.Fatalf("lost pre-preview changes: got %v, want %v", p.saveChanges(), changes)
			}
			sendLibrary(&p, 'q')
			panelView(t, p, "Unsaved changes", "Gain A/B", "Gate / EQ")
			showKeys(&p, tea.KeyEsc, 'a', tea.KeyRight, '3', tea.KeyLeft)
			if p.ampUnsaved() {
				t.Fatal("returning to the original values did not clear the marker", p.saveChanges())
			}
		})
	}
}

func TestQuitDuringDirtyPreview(t *testing.T) {
	p, s := testLibrary(t)
	showKeys(&p, tea.KeyRight, 'i', 'd')
	applyPackMessage(&p, sendLibrary(&p, 'v')())
	p = sessionPanel(s.Next, s)
	showKeys(&p, 'u', 'q')
	if p.quitting || !p.controls.Muted() || s.Return == nil {
		t.Fatal("quit discarded the original Amp changes")
	}
	panelView(t, p, "Unsaved Amp", "Revert")
	sendLibrary(&p, 'n')
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'q')
	panelView(t, p, "Unsaved changes", "Input")
}

func TestPreviewKeepClearsBaseline(t *testing.T) {
	p, s := testLibrary(t)
	showKeys(&p, tea.KeyRight, 'i', 'd')
	applyPackMessage(&p, sendLibrary(&p, 'v')())
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'y')
	if s.Return != nil || s.BeforePreview != nil || p.ampUnsaved() || len(p.rig.Blocks) != 2 {
		t.Fatal("kept preview inherited old comparison point")
	}
}

func TestLibraryPreviewPedal(t *testing.T) {
	for _, pack := range []bool{false, true} {
		p, s := showPanel(t)
		s.Show.Bindings = []library.Binding{{Action: "Delay", CC: 30}}
		applyPackMessage(&p, midiEvent{number: 30, value: 127})
		sendLibrary(&p, 'i')
		key := 'v'
		if pack {
			sendLibrary(&p, tea.KeyF6)
			key = tea.KeyEnter
		}
		if cmd := sendLibrary(&p, key); cmd != nil || p.browser.busy {
			t.Fatal("started a preview with a held effect")
		}
		panelView(t, p, "Release MIDI pedal")
		applyPackMessage(&p, midiEvent{number: 30})
		cmd := sendLibrary(&p, key)
		if cmd == nil {
			t.Fatal("preview after release", p.View().Content)
		}
		applyPackMessage(&p, cmd())
		if s.Return == nil || s.Return.Mono.Settings().FX.Delay.Enabled {
			t.Fatal("revert would reactivate a released pedal")
		}
		if s.Next.Mono.Settings().FX.Delay.Enabled {
			t.Fatal("preview reactivated a released pedal")
		}
		p = sessionPanel(s.Next, s)
		sendLibrary(&p, 'y')
		if p.browser.draft.Preset.Rig.FX.Delay.Enabled {
			t.Fatal("kept a held pedal in the draft")
		}
	}
}

func TestPackQuitWithDraft(t *testing.T) {
	p, s := packPanel(t, true)
	sendLibrary(&p, tea.KeyPgDown)
	applyPackMessage(&p, sendLibrary(&p, tea.KeyEnter)())
	applyPackMessage(&p, meterTick{})
	sendLibrary(&p, 'q')
	if p.quitting || !p.controls.Muted() || !p.browser.unsaved() {
		t.Fatal("quit discarded the Library draft")
	}
	panelView(t, p, "Unsaved edits", "Revert")
	applyPackMessage(&p, sendLibrary(&p, 'n')())
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'q')
	panelView(t, p, "Discard unsaved Rig", "Quit?")
	sendLibrary(&p, tea.KeyEsc)
	panelView(t, p, "Folder Variants")
	if !p.browser.unsaved() || p.quitting {
		t.Fatal("cancel discarded the Library draft")
	}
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
	s.PreparePlayback = func(context.Context, config.Preset, int) (*library.Ready, error) { return nil, errors.New("bad\nrig") }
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
	s.PreparePlayback = func(ctx context.Context, _ config.Preset, _ int) (*library.Ready, error) {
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

func packPanel(t *testing.T, applied bool) (panel, *library.Session) {
	t.Helper()
	p, s := livePanel(t, applied)
	folder := filepath.Join(s.Dir, "JCM800")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	const model = `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"metadata":{"name":"Mid","loudness":-20},"weights":[0.5]}`
	if err := os.WriteFile(filepath.Join(folder, "Mid.nam"), []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := library.ScanWithDirs(s.Dir, config.AssetDirs{ModelDir: s.Dir})
	if err != nil {
		t.Fatal(err)
	}
	s.Catalog = c
	q := library.Clone(p.browser.original)
	stage := c.TonePacks("nam")[1].Entries[0].Block("middle")
	stage.Normalize = true
	q.Rig.Blocks = append(q.Rig.Blocks, stage, stage)
	q.Rig.Blocks[2].ID = "last"
	ready, err := library.Prepare(q)
	if err != nil {
		t.Fatal(err)
	}
	p = sessionPanel(ready, s)
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'g')
	p.browser.draft.Index = 1
	p.browser.draft.Rename("Unsaved")
	p.browser.draft.Rename("Redo")
	p.browser.draft.Undo(false)
	sendLibrary(&p, tea.KeyF6)
	checkLibraryView(t, p, "Folder Variants", "Target 2 middle", "Esc Back")
	return p, s
}

func applyPackMessage(p *panel, msg tea.Msg) tea.Cmd {
	model, cmd := p.Update(msg)
	*p = model.(panel)
	return cmd
}

func TestLibraryPackCorrectionAndHistory(t *testing.T) {
	p, s := packPanel(t, true)
	draft := p.browser.draft.Preset
	original := p.currentPreset()
	if sendLibrary(&p, tea.KeyDown) != nil || sendLibrary(&p, tea.KeyPgDown) != nil {
		t.Fatal("moving the selection initiated audio")
	}
	// Select the original fixed file in the parent folder. It lacks loudness.
	sendLibrary(&p, tea.KeyPgUp)
	cmd := sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, cmd())
	checkLibraryView(t, p, "Missing loudness", "c Try without", "Esc / n Cancel")
	if s.Return != nil || p.browser.draft.Preset.Rig != draft.Rig || p.muted {
		t.Fatal("failed correction changed state")
	}
	sendLibrary(&p, tea.KeyEsc)
	cmd = sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, cmd())
	cmd = sendLibrary(&p, 'c')
	applyPackMessage(&p, cmd())
	applyPackMessage(&p, meterTick{})
	checkLibraryView(t, p, "Target 2 middle", "Audition Live", "Esc / n Revert")
	if p.rig.Blocks[1].Normalize || p.browser.draft.Preset.Rig != draft.Rig {
		t.Fatal("preview wrote draft or kept unsupported correction")
	}

	cmd = sendLibrary(&p, 'n')
	applyPackMessage(&p, cmd())
	applyPackMessage(&p, meterTick{})
	if !reflect.DeepEqual(p.rig, original.Rig) || p.browser.draft.Preset.Rig != draft.Rig || p.browser.draft.Index != 1 {
		t.Fatal("return lost the Rig, draft or stage")
	}
	p.browser.draft.Undo(true)
	if p.browser.draft.Preset.Name != "Redo" {
		t.Fatal("return lost redo")
	}
	p.browser.draft.Undo(false)
	sendLibrary(&p, tea.KeyPgDown)
	cmd = sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, cmd())
	applyPackMessage(&p, meterTick{})
	if !p.rig.Blocks[1].Normalize {
		t.Fatal("lost compatible correction")
	}
	sendLibrary(&p, 'y')
	if p.browser.draft.Preset.Name != "Unsaved" || s.Return != nil {
		t.Fatal("keep lost editor")
	}
	// The same candidate is a no-op. Try a changed stage and check one Undo.
	sendLibrary(&p, tea.KeyF6)
	cmd = sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, cmd())
	cmd = sendLibrary(&p, 'c')
	applyPackMessage(&p, cmd())
	applyPackMessage(&p, meterTick{})
	sendLibrary(&p, 'y')
	got := p.browser.draft.Preset.Rig.Blocks
	if got[1].File == original.Rig.Blocks[1].File || got[1].Normalize ||
		!reflect.DeepEqual(got[0], original.Rig.Blocks[0]) || !reflect.DeepEqual(got[2], original.Rig.Blocks[2]) {
		t.Fatal(got)
	}
	sendLibrary(&p, 'u')
	if !reflect.DeepEqual(p.browser.draft.Preset, draft) {
		t.Fatal("one Undo did not restore the draft")
	}
}

func TestLibraryPackRestartPreservesMuteAndDraft(t *testing.T) {
	p, s := packPanel(t, true)
	// A measured pair without sufficient fade budget uses the fresh
	// restart processor instead of publishing a fade.
	s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) { return nil, nil }
	draft := p.browser.draft.Preset
	cmd := sendLibrary(&p, tea.KeyPgDown)
	if cmd != nil {
		t.Fatal("folder change started a worker")
	}
	cmd = sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, cmd())
	if !p.quitting || s.Next == nil || s.PackRestart == nil || !s.Next.Mono.Muted() {
		t.Fatal("missing muted restart")
	}
	checkLibraryView(t, p, "Muted · Switching")
	p = sessionPanel(s.Next, s)
	s.Next = nil
	checkLibraryView(t, p, "Muted restart", "Target 2 middle", "Esc / n Revert")
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	if !p.muted || !p.controls.Muted() || p.browser.draft.Preset.Rig != draft.Rig {
		t.Fatal("focus changed mute or draft")
	}
	cmd = sendLibrary(&p, tea.KeyEsc)
	applyPackMessage(&p, cmd())
	if s.Next == nil || !s.Next.Mono.Muted() {
		t.Fatal("return failed")
	}
	checkLibraryView(t, p, "Muted · Switching")
	p = sessionPanel(s.Next, s)
	checkLibraryView(t, p, "Muted restart", "Original Rig restored")
	if !p.muted || p.browser.draft.Preset.Rig != draft.Rig || p.browser.draft.Index != 1 {
		t.Fatal("restart lost draft or mute")
	}
}

func TestLibraryPackStaleAndMissingDraftStage(t *testing.T) {
	p, s := packPanel(t, true)
	sendLibrary(&p, tea.KeyPgDown)
	stale := sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyEnter, IsRepeat: true})
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 37, Height: 9})
	applyPackMessage(&p, stale())
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
	checkLibraryView(t, p, "Switch canceled")
	if !p.muted || s.Return != nil || s.Next != nil {
		t.Fatal("stale audition applied")
	}

	p, s = packPanel(t, true)
	if err := p.browser.draft.Apply("x", library.Entry{}); err != nil {
		t.Fatal(err)
	}
	draft := p.browser.draft.Preset
	sendLibrary(&p, tea.KeyPgDown)
	cmd := sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, cmd())
	applyPackMessage(&p, meterTick{})
	checkLibraryView(t, p, "Keep unavailable", "Esc / n Revert")
	sendLibrary(&p, 'y')
	if p.browser.draft.Preset.Rig != draft.Rig || s.Return == nil {
		t.Fatal("Keep edited a different stage")
	}
}
