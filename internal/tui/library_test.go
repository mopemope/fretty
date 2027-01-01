package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func testLibrary(t *testing.T) (panel, *library.Session) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample.nam"), data, 0600); err != nil {
		t.Fatal(err)
	}
	cat, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	q := config.Preset{Name: "original", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{cat.Entries[0].Block("amp")}}}
	ready, err := library.Prepare(q)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: cat}
	return sessionPanel(ready, s), s
}
func sessionPanel(r *library.Ready, s *library.Session) panel {
	p := newPanel(&r.Mono.Controls, "RIG", r.Preset)
	p.attachLibrary(s, r.Preset)
	p.width, p.height = 38, 10
	return p
}
func sendLibrary(p *panel, code rune) tea.Cmd {
	m, cmd := p.Update(tea.KeyPressMsg{Code: code, Text: string(code)})
	*p = m.(panel)
	return cmd
}
func TestLibraryPreview(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'i')
	if !p.muted || !p.browser.visible {
		t.Fatal("not muted")
	}
	sendLibrary(&p, 'd')
	sendLibrary(&p, 'u')
	if !p.muted || len(p.browser.draft.Preset.Rig.Blocks) != 1 {
		t.Fatal("undo")
	}
	sendLibrary(&p, 'd')
	for _, line := range strings.Split(p.View().Content, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	cmd := sendLibrary(&p, 'v')
	if cmd == nil || s.Next != nil {
		t.Fatal("switched before preparation")
	}
	m, quit := p.Update(cmd())
	if quit == nil || !m.(panel).quitting || s.Next == nil || s.Return == nil {
		t.Fatal(m.(panel).browser.status)
	}
	if len(s.Next.Preset.Rig.Blocks) != 2 || len(s.Return.Preset.Rig.Blocks) != 1 {
		t.Fatal("preview")
	}
	x := []float32{1}
	if !s.Next.Mono.Process(x, x) || x[0] != 0 {
		t.Fatal("unmuted preview")
	}
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'u')
	if err := os.Remove(s.Entries[0].Path); err != nil {
		t.Fatal(err)
	}
	if sendLibrary(&p, 'n') == nil || !p.muted || s.Return != nil || len(s.Next.Preset.Rig.Blocks) != 1 {
		t.Fatal("cancel")
	}
	x[0] = 1
	if !s.Next.Mono.Process(x, x) || x[0] != 0 {
		t.Fatal("unmuted return")
	}
}
func TestLibraryBadCandidate(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	old := p.controls
	cmd := sendLibrary(&p, 'z')
	if cmd == nil || !p.browser.busy {
		t.Fatal("missing validation")
	}
	m, quit := p.Update(cmd())
	p = m.(panel)
	if quit != nil || s.Next != nil || p.controls != old || !p.muted || !strings.Contains(p.browser.status, "Fixed-size") {
		t.Fatal(p.browser.status)
	}
	if p.browser.draft.Preset.Rig.Blocks[0].Size != "" || p.browser.busy {
		t.Fatal("invalid size committed")
	}
	cmd = sendLibrary(&p, 'p')
	m, _ = p.Update(tea.BlurMsg{})
	m, quit = m.Update(cmd())
	if quit != nil || s.Next != nil || !m.(panel).muted {
		t.Fatal("blurred switch")
	}
}
func TestLibrarySaveOffline(t *testing.T) {
	for _, name := range []string{"jazz", "jazz.toml"} {
		t.Run(name, func(t *testing.T) {
			testLibrarySaveOffline(t, name)
		})
	}
}

func testLibrarySaveOffline(t *testing.T, name string) {
	p, s := testLibrary(t)
	s.Offline = true
	p.browser.visible = true
	for _, k := range "rJazz" {
		sendLibrary(&p, k)
	}
	sendLibrary(&p, tea.KeyEnter)
	for _, k := range "j+24 1" {
		sendLibrary(&p, k)
	}
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, ']')
	for _, k := range "s" + name {
		sendLibrary(&p, k)
	}
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil {
		t.Fatal("missing save")
	}
	m, _ := p.Update(cmd())
	p = m.(panel)
	if p.browser.unsaved() {
		t.Fatal("saved rig still dirty")
	}
	sendLibrary(&p, 'u')
	if !p.browser.unsaved() {
		t.Fatal("undo away from saved rig")
	}
	m, _ = p.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	if m.(panel).browser.unsaved() {
		t.Fatal("redo to saved rig")
	}
	if name == "jazz" {
		name += ".json"
	}
	q, err := config.LoadRig(filepath.Join(s.Dir, name))
	if err != nil || q.Name != "Jazz" || q.Rig.FineTrimDB != .5 || q.Rig.Pitch != (dsp.Pitch{Semitones: 24, Mix: 1}) || s.Next != nil {
		t.Fatal(err, m.(panel).browser.status)
	}
}

func TestPreviewCancelRestoresBypass(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'b')
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, 'a')
	p.click.BPM = 96
	sendLibrary(&p, 'i')
	cmd := sendLibrary(&p, 'v')
	if _, quit := p.Update(cmd()); quit == nil {
		t.Fatal("preview failed")
	}
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'n')
	if !s.Next.Mono.Bypassed() {
		t.Fatal("cancel lost manual bypass")
	}
	p = sessionPanel(s.Next, s)
	if !p.memoryB || p.otherInput != -1 || p.click.BPM != 96 || !p.muted || p.clicking {
		t.Fatal("lost performance state")
	}
}

func TestPendingSwitchInterrupted(t *testing.T) {
	for _, interrupt := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 20, Height: 10}, tea.KeyPressMsg{Code: tea.KeyEsc}} {
		p, s := testLibrary(t)
		sendLibrary(&p, 'i')
		cmd := sendLibrary(&p, 'p')
		var m tea.Model = p
		for _, msg := range []tea.Msg{interrupt, tea.FocusMsg{}, tea.WindowSizeMsg{Width: 80, Height: 24}} {
			m, _ = m.Update(msg)
		}
		m, quit := m.Update(cmd())
		if quit != nil || s.Next != nil || !m.(panel).muted {
			t.Errorf("switch after %T", interrupt)
		}
	}
}

// Deterministic handoff without using a wall-clock performance threshold.
func livePanel(t *testing.T, applied bool) (panel, *library.Session) {
	p, s := testLibrary(t)
	s.Evaluate = func(ctx context.Context, from config.Preset, next *library.Ready) (*library.Fade, error) {
		if ctx.Err() != nil || from.Rig == nil || !next.Mono.Muted() {
			t.Fatal("preparation")
		}
		live, err := next.Preset.Rig.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		return &library.Fade{Mono: live, Start: func() library.PollFade {
			if ctx.Err() != nil {
				t.Fatal("stale start")
			}
			live.SetMuted(false)
			return func() (bool, bool) { return true, applied }
		}}, nil
	}
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'g')
	if p.muted || !strings.Contains(p.View().Content, "Live") {
		t.Fatal("live editor")
	}
	return p, s
}

func TestLibraryLive(t *testing.T) {
	p, s := livePanel(t, true)
	p.setTuning = func(bool) {}
	marks := 0
	p.markGap = func() { marks++ }
	old := p.controls
	sendLibrary(&p, 'd')
	cmd := sendLibrary(&p, 'p')
	sendLibrary(&p, 'v')
	m, cmd := p.Update(cmd())
	if cmd == nil || s.Next != nil || m.(panel).browser.poll != nil {
		t.Fatal("superseded request applied")
	}
	m, _ = m.Update(cmd())
	if m.(panel).controls != old || m.(panel).browser.poll == nil {
		t.Fatal("ownership changed before ack")
	}
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	if p.controls == old || p.controls.Muted() || p.muted || s.Next != nil || s.Return == nil || len(p.rig.Blocks) != 2 {
		t.Fatal("preview handoff")
	}
	cmd = sendLibrary(&p, 'n')
	m, _ = p.Update(cmd())
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	if p.muted || p.controls.Muted() || s.Return != nil || s.Next != nil || len(p.rig.Blocks) != 1 {
		t.Fatal("live return")
	}
	if p.setTuning == nil {
		t.Fatal("lost tuner worker after live handoff")
	}
	p.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if marks != 1 {
		t.Fatal("lost audible marker after live handoff")
	}
}

func TestLibraryLiveFallback(t *testing.T) {
	for _, evaluated := range []bool{false, true} {
		p, s := livePanel(t, false)
		if !evaluated {
			s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) { return nil, nil }
		}
		cmd := sendLibrary(&p, 'p')
		m, quit := p.Update(cmd())
		if evaluated {
			m, quit = m.Update(meterTick{})
		}
		if quit == nil || !m.(panel).quitting || !p.controls.Muted() || s.Next == nil || !s.Next.Mono.Muted() {
			t.Fatal("missing muted restart")
		}
	}
}

func TestLibraryLiveInterrupt(t *testing.T) {
	for _, msg := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 10, Height: 5}, tea.KeyPressMsg{Code: 'm'}, tea.KeyPressMsg{Code: tea.KeyEsc}} {
		p, s := livePanel(t, false)
		cmd := sendLibrary(&p, 'p')
		m, _ := p.Update(cmd())
		next := m.(panel).browser.pending.fade
		m, _ = m.Update(msg)
		if !p.controls.Muted() || !next.Mono.Muted() {
			t.Fatal("not silenced")
		}
		m, _ = m.Update(meterTick{})
		if !m.(panel).muted || s.Next != nil || m.(panel).browser.busy {
			t.Fatal("restart after interrupt")
		}
	}
}

func TestLibraryLiveProbeError(t *testing.T) {
	p, s := livePanel(t, true)
	old := p.controls
	s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) {
		return nil, errors.New("probe failed")
	}
	cmd := sendLibrary(&p, 'p')
	m, quit := p.Update(cmd())
	p = m.(panel)
	if quit != nil || s.Next != nil || p.controls != old || old.Muted() || p.browser.busy || !strings.Contains(p.View().Content, "probe failed") {
		t.Fatal("probe failure must preserve the current Rig")
	}
}

func TestLibrarySplit(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	p.browser.visible = true
	for _, key := range "wdw" {
		sendLibrary(&p, key)
	}
	branch := func() string { return p.browser.draft.Preset.Rig.Blocks[p.browser.draft.Index].Branch }
	if branch() != "right" || !strings.Contains(p.View().Content, "› 2/2 R") {
		t.Fatal("branch selection")
	}
	sendLibrary(&p, 'u')
	if branch() != "left" {
		t.Fatal("undo")
	}
	sendLibrary(&p, 'w')
	sendLibrary(&p, tea.KeyEnter)
	if branch() != "right" {
		t.Fatal("lost branch on replace")
	}
	sendLibrary(&p, '+')
	if branch() != "right" {
		t.Fatal("lost branch on append")
	}
	sendLibrary(&p, 'x')
	if err := library.SaveAs(s.Dir, "split.json", p.browser.draft.Preset); err != nil {
		t.Fatal(err)
	}
	q, err := config.LoadRig(filepath.Join(s.Dir, "split.json"))
	if err != nil || q.Rig.Blocks[0].Branch != "left" || q.Rig.Blocks[1].Branch != "right" || q.Rig.Blocks[1].SHA256 == "" {
		t.Fatal("round trip", err)
	}
}

func TestLibraryMerge(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	p.browser.visible = true
	// Make left, duplicate to right, then duplicate right into POST.
	for _, key := range "wdwdw" {
		sendLibrary(&p, key)
	}
	if !strings.Contains(p.View().Content, "› 3/3 POST") {
		t.Fatal("missing POST")
	}
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, '+')
	q := p.browser.draft.Preset
	if len(q.Rig.Blocks) != 4 || q.Rig.Blocks[2].Branch != "right" || q.Rig.Blocks[3].Branch != "post" {
		t.Fatal("branch insertion")
	}
	if err := library.SaveAs(s.Dir, "merge.json", q); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.LoadRig(filepath.Join(s.Dir, "merge.json"))
	if err != nil || loaded.Rig.Blocks[3].Branch != "post" {
		t.Fatal("round trip", err)
	}
}

func TestLibrarySizeEdit(t *testing.T) {
	p, s := testLibrary(t)
	// The catalog cursor stays on a fixed model while the second stage
	// references a variable model outside the catalog.
	const linear = `{"version":"0.5.4","sample_rate":48000,"architecture":"Linear","config":{"receptive_field":1,"bias":false},"weights":[1]}`
	const variable = `{"version":"0.5.4","sample_rate":48000,"architecture":"SlimmableContainer","config":{"submodels":[{"max_value":0.5,"model":` + linear + `},{"max_value":1,"model":` + linear + `}]}}`
	path := filepath.Join(t.TempDir(), "variable.nam")
	if err := os.WriteFile(path, []byte(variable), 0600); err != nil {
		t.Fatal(err)
	}
	s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) {
		t.Fatal("editing started a switch")
		return nil, nil
	}
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'g')
	b := p.browser
	if err := b.draft.Apply("+", library.Entry{Kind: "nam", Path: path}); err != nil {
		t.Fatal(err)
	}
	cmd := sendLibrary(&p, 'z')
	if cmd == nil || !b.busy || p.muted || b.draft.Index != 1 {
		t.Fatal("validation")
	}
	sendLibrary(&p, 'm')
	if !p.controls.Muted() {
		t.Fatal("mute blocked")
	}
	result := cmd()
	if b.draft.Preset.Rig.Blocks[1].Size != "" {
		t.Fatal("worker edited live draft")
	}
	m, quit := p.Update(result)
	p = m.(panel)
	if quit != nil || b.busy || !p.muted || b.draft.Preset.Rig.Blocks[1].Size != "smallest" || s.Clock != 0 {
		t.Fatal("edit", b.status)
	}
	sendLibrary(&p, 'u')
	if b.draft.Preset.Rig.Blocks[1].Size != "" {
		t.Fatal("undo")
	}
	sendLibrary(&p, tea.KeyLeft)
	cmd = sendLibrary(&p, 'z')
	m, _ = p.Update(cmd())
	p = m.(panel)
	if !strings.Contains(p.View().Content, "Fixed-size") {
		t.Fatal("missing status", b.status)
	}
	b.draft.Undo(true)
	if b.draft.Preset.Rig.Blocks[1].Size != "smallest" {
		t.Fatal("redo lost")
	}
}

func TestLibraryLoadRigHistory(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	b := p.browser
	b.visible = true
	q := p.currentPreset()
	q.Name = "loaded"
	if err := library.SaveAs(s.Dir, "saved.json", q); err != nil {
		t.Fatal(err)
	}
	if err := s.IncludeSaved("saved.json"); err != nil {
		t.Fatal(err)
	}
	b.filter()
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, 'd')
	if sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("unconfirmed load")
	}
	cmd := sendLibrary(&p, 'y')
	if cmd == nil || !b.busy {
		t.Fatal("missing rig validation")
	}
	m, _ := p.Update(cmd())
	p = m.(panel)
	if b.draft.Index != 0 || b.draft.Preset.Name != "loaded" || s.Entries[1].Recent != 1 {
		t.Fatal(b.status)
	}
	sendLibrary(&p, 'u')
	if len(b.draft.Preset.Rig.Blocks) != 2 || b.draft.Preset.Name != "original" {
		t.Fatal("undo import")
	}
}

func TestLibraryCancelValidation(t *testing.T) {
	p, s := testLibrary(t)
	q := p.currentPreset()
	q.Name = "discarded"
	if err := library.SaveAs(s.Dir, "saved.json", q); err != nil {
		t.Fatal(err)
	}
	if err := s.IncludeSaved("saved.json"); err != nil {
		t.Fatal(err)
	}
	b := p.browser
	b.filter()
	sendLibrary(&p, 'i')
	sendLibrary(&p, tea.KeyDown)
	load := sendLibrary(&p, tea.KeyEnter)
	if load == nil {
		t.Fatal("missing load")
	}
	sendLibrary(&p, tea.KeyEsc)
	if b.visible || b.busy {
		t.Fatal("Esc did not close the editor during validation")
	}
	sendLibrary(&p, 'i')
	check := sendLibrary(&p, 'z')
	if check == nil {
		t.Fatal("new edit blocked")
	}
	m, _ := p.Update(load())
	p = m.(panel)
	if !b.busy || s.Clock != 0 || b.draft.Preset.Name != "original" {
		t.Fatal("stale Rig applied")
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'd')
	p.Update(check())
	if b.status != "" || b.busy || len(b.draft.Preset.Rig.Blocks) != 2 {
		t.Fatal("stale size error", b.status)
	}
}

func TestLibraryFieldFilter(t *testing.T) {
	p, s := testLibrary(t)
	s.Entries = append(s.Entries, library.Entry{Kind: "ir", Name: "sample.nam", Path: "sample.wav"})
	sendLibrary(&p, 'i')
	sendLibrary(&p, '/')
	if view := p.View().Content; !strings.Contains(view, "kind:NAM") || !strings.Contains(view, "tag:clean") {
		t.Fatal(view)
	}
	for _, r := range "kind:ir sample" {
		sendLibrary(&p, r)
	}
	sendLibrary(&p, tea.KeyEnter)
	if len(p.browser.ids) != 1 || p.browser.entry().Kind != "ir" {
		t.Fatal(p.browser.view().Query, p.browser.ids)
	}
	sendLibrary(&p, '/')
	sendLibrary(&p, tea.KeyEnter)
	if len(p.browser.ids) != 2 || !p.muted {
		t.Fatal(p.browser.ids, p.muted)
	}
}

func TestLibraryLiveFilter(t *testing.T) {
	p, _ := livePanel(t, true)
	for _, key := range "/jrs" {
		sendLibrary(&p, key)
		if p.muted || p.browser.prompt != "" || p.pendingInput == nil || p.pendingInput.Code != key {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyEsc)
	}
	sendLibrary(&p, '/')
	sendLibrary(&p, 'm')
	for _, r := range "kind:NAM" {
		sendLibrary(&p, r)
	}
	sendLibrary(&p, tea.KeyEnter)
	if !p.muted || !p.controls.Muted() || p.browser.view().Query != "kind:NAM" || len(p.browser.ids) != 1 {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryLongFilter(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, 'i')
	sendLibrary(&p, '/')
	for _, r := range "name:春夏秋冬春夏秋冬春夏秋冬 author:aya tag:clean" {
		sendLibrary(&p, r)
	}
	if view := p.View().Content; !strings.Contains(view, "tag:clean▏") {
		t.Fatal(view)
	}
	sendLibrary(&p, tea.KeyEsc)
	if p.browser.view().Query != "" {
		t.Fatal(p.browser.view().Query)
	}
}

func TestLibraryAssetStatus(t *testing.T) {
	for _, tc := range []struct{ op, kind, reason string }{
		{"save", "ir", "Changed"},
		{"load", "nam", "Not found"},
		{"preview", "ir", "Not found"},
		{"size", "nam", "Changed"},
		{"role", "ir", "Changed"},
		{"namRole", "nam", "Changed"},
		{"namRoleMissing", "nam", "Not found"},
	} {
		t.Run(tc.op, func(t *testing.T) {
			p, s := testLibrary(t)
			sendLibrary(&p, 'i')
			b := p.browser
			path := filepath.Join(s.Dir, "second.nam")
			data, err := os.ReadFile(s.Entries[0].Path)
			if tc.kind == "ir" {
				path = filepath.Join(s.Dir, "second.wav")
				// One 48 kHz mono PCM16 tap.
				data = []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00" +
					"\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00" +
					"data\x02\x00\x00\x00\xff\x7f")
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			q := library.Clone(b.draft.Preset)
			q.Rig.Blocks = append(q.Rig.Blocks, dsp.Block{ID: strings.Repeat("長いID", 20), Kind: tc.kind, File: path, Mix: 1, EQ: dsp.DefaultEQ()})
			ready, err := library.Prepare(q)
			if err != nil {
				t.Fatal(err)
			}
			q = ready.Preset
			if tc.op == "load" {
				if err := library.SaveAs(s.Dir, "saved.json", q); err != nil {
					t.Fatal(err)
				}
				if err := s.IncludeSaved("saved.json"); err != nil {
					t.Fatal(err)
				}
				b.filter()
				sendLibrary(&p, tea.KeyDown)
			} else {
				b.draft.Change(q)
			}
			// Leave a pending redo to detect accidental history edits on failure.
			b.draft.Rename("pending redo")
			b.draft.Undo(false)
			if tc.reason == "Changed" {
				err = os.WriteFile(path, []byte("changed"), 0600)
			} else {
				err = os.Remove(path)
			}
			if err != nil {
				t.Fatal(err)
			}
			var cmd tea.Cmd
			switch tc.op {
			case "save":
				for _, r := range "snew" {
					sendLibrary(&p, r)
				}
				cmd = sendLibrary(&p, tea.KeyEnter)
			case "load":
				cmd = sendLibrary(&p, tea.KeyEnter)
			case "preview":
				cmd = sendLibrary(&p, 'v')
			case "namRole", "namRoleMissing":
				sendLibrary(&p, tea.KeyRight)
				sendLibrary(&p, 'n')
				cmd = sendLibrary(&p, '2')
			case "role":
				sendLibrary(&p, tea.KeyRight)
				sendLibrary(&p, 'z')
				cmd = sendLibrary(&p, '1')
			case "size":
				sendLibrary(&p, tea.KeyRight)
				cmd = sendLibrary(&p, 'z')
			}
			if cmd == nil {
				t.Fatal("missing operation")
			}
			before := b.draft.Preset.Rig
			m, next := p.Update(cmd())
			want := "Stage 2 " + strings.ToUpper(tc.kind) + " " + tc.reason
			if view := m.(panel).View().Content; !strings.Contains(view, want) {
				t.Fatalf("want %s in %s", want, view)
			}
			if next != nil || b.busy || s.Next != nil || s.Return != nil || s.Clock != 0 || b.draft.Preset.Rig != before || !m.(panel).muted {
				t.Fatal("failed operation changed state")
			}
			b.draft.Undo(true)
			if b.draft.Preset.Name != "pending redo" {
				t.Fatal("lost redo after asset failure")
			}
			if _, err := os.Stat(filepath.Join(s.Dir, "new.json")); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		})
	}
}

func TestLibraryPreviewMissingOriginal(t *testing.T) {
	p, s := livePanel(t, true)
	old := p.controls
	// The candidate remains readable, but the original cannot be rebuilt.
	p.browser.draft.Preset.Rig.Blocks[0].File = "../nam/testdata/synthetic.nam"
	if err := os.Remove(s.Entries[0].Path); err != nil {
		t.Fatal(err)
	}
	cmd := sendLibrary(&p, 'v')
	if cmd == nil {
		t.Fatal("missing preview")
	}
	m, next := p.Update(cmd())
	got := m.(panel)
	if next != nil || s.Next != nil || s.Return != nil || got.controls != old || got.muted || got.browser.busy || !strings.Contains(got.View().Content, "Revert Stage 1 NAM Not found") {
		t.Fatal(got.View().Content)
	}
}

func TestLibraryPitch(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	b := p.browser
	edit := func(value string, key rune) {
		t.Helper()
		for _, k := range "j" + value {
			sendLibrary(&p, k)
		}
		if !strings.Contains(p.View().Content, "-24") {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, key)
	}
	want := dsp.Pitch{Semitones: -7, Mix: .75}
	edit("-7 0.75", tea.KeyEnter)
	if b.draft.Preset.Rig.Pitch != want || !strings.Contains(p.View().Content, "-7st 0.75") || !strings.Contains(p.View().Content, "s Save") {
		t.Fatal(p.View().Content)
	}
	edit("-7 0.75", tea.KeyEnter)
	sendLibrary(&p, 'u')
	for _, bad := range []string{"1", "1 1 1", "0.5 1", "25 1", "-25 1", "1 -1", "1 1.1", "1 NaN", "1 abc", "1 1e-50", "1 -1e-500", "1 1.00000000000000001"} {
		edit(bad, tea.KeyEnter)
		if !strings.Contains(b.status, "Pitch") || b.draft.Preset.Rig.Pitch != (dsp.Pitch{}) {
			t.Fatal(bad, b.status)
		}
	}
	edit("+24 1", tea.KeyEsc)
	b.draft.Undo(true)
	if b.draft.Preset.Rig.Pitch != want || p.currentPreset().Rig.Pitch != (dsp.Pitch{}) || s.Next != nil {
		t.Fatal("pitch history or active rig changed")
	}
	edit("12 0", tea.KeyEnter)
	if b.draft.Preset.Rig.Pitch != (dsp.Pitch{Semitones: 12}) {
		t.Fatal("explicit zero mix must bypass pitch")
	}
	sendLibrary(&p, 'u')
	cmd := sendLibrary(&p, 'v')
	if cmd == nil {
		t.Fatal("missing preview")
	}
	p.Update(cmd())
	if s.Next == nil || s.Return == nil || s.Next.Preset.Rig.Pitch != want || s.Return.Preset.Rig.Pitch != (dsp.Pitch{}) {
		t.Fatal("preview pitch or backup")
	}
}

func TestLibraryLivePitch(t *testing.T) {
	p, s := livePanel(t, true)
	old := p.controls
	sendLibrary(&p, 'm')
	for _, k := range "j-24 1" {
		sendLibrary(&p, k)
	}
	sendLibrary(&p, tea.KeyEnter)
	if !p.muted || p.controls != old || p.currentPreset().Rig.Pitch != (dsp.Pitch{}) || s.Next != nil || p.browser.draft.Preset.Rig.Pitch.Semitones != -24 {
		t.Fatal("live pitch edit must only change the draft")
	}
	sendLibrary(&p, 'j')
	sendLibrary(&p, 'm')
	if !p.muted {
		t.Fatal("pitch prompt blocked mute")
	}
	if sendLibrary(&p, 'q') != nil || p.quitting || sendLibrary(&p, 'y') == nil || !p.quitting {
		t.Fatal("pitch prompt must confirm discard")
	}
}

func TestLibraryDoubleCabLocations(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	b := p.browser
	b.visible = true
	b.draft.Preset.Rig.Blocks = []dsp.Block{
		{Kind: "nam", Role: "amp_cab", Branch: "left"},
		{Kind: "nam", Role: "amp_cab", Branch: "right"},
		{Kind: "ir", Role: "cab", Branch: "post"},
		{Kind: "nam", Role: "amp_cab", Branch: "post"},
		{Kind: "ir", Role: "cab", Branch: "post"},
	}
	for i, want := range []string{"1→3 L +2", "2→3 R +2", "1→3 L +2", "4→5 POST +2", "4→5 POST +2"} {
		if i > 0 {
			sendLibrary(&p, tea.KeyRight)
		}
		view := p.View().Content
		if !strings.Contains(view, "Warn: amp_cab + cab IR "+want) || strings.Count(view, "\n") >= 10 {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
	}
	sendLibrary(&p, '/')
	if strings.Contains(p.View().Content, "Warn:") {
		t.Fatal("warning obscures prompt")
	}
}

func TestConfiguredLibrarySelection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p, s := testLibrary(t)
	cfg := config.Config{RigDir: t.TempDir(), PresetDir: t.TempDir(), AssetDirs: config.AssetDirs{ModelDir: s.Dir, IRDir: t.TempDir()}}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(cfg.IRDir, "cab.wav"), "placeholder")
	preset := filepath.Join(cfg.PresetDir, "clean.toml")
	const body = `schema_version = 1
name = "Clean"
model_file = "sample.nam"
input_db = -4
output_db = -12
`
	write(preset, body)
	write(filepath.Join(cfg.RigDir, "stack.json"), `{"schema_version":1,"name":"Stack","input_db":0,"output_db":-6,"blocks":[{"id":"amp","kind":"nam","file":"sample.nam"},{"id":"cab","kind":"ir","file":"cab.wav"}]}`)
	c, err := library.ScanConfig(cfg)
	if err != nil || len(c.Entries) != 4 || c.Dir != cfg.RigDir || c.Skipped != 0 {
		t.Fatal(c, err)
	}
	s.Catalog = c
	s.Offline = true
	p.browser = newBrowser(s, p.browser.original)
	p.width, p.height = 90, 16
	view := p.View().Content
	for _, kind := range []string{"nam", "ir", "preset", "rig"} {
		ids := c.Filter("kind:"+kind, false, false)
		if len(ids) != 1 || !strings.Contains(view, kind) {
			t.Fatal(kind, view)
		}
		e := c.Entries[ids[0]]
		if c.RelativePath(e.Path) != filepath.Base(e.Path) {
			t.Fatal(e)
		}
	}
	if !strings.Contains(view, "clean.toml") || !strings.Contains(view, "stack.json") {
		t.Fatal(view)
	}
	selectKind := func(kind string) {
		t.Helper()
		for range len(libraryKinds) {
			sendLibrary(&p, tea.KeyTab)
			if libraryKinds[p.browser.tab] == kind {
				break
			}
		}
		if len(p.browser.ids) != 1 || p.browser.entry().Kind != kind {
			t.Fatal(kind, p.View().Content)
		}
		cmd := sendLibrary(&p, tea.KeyEnter)
		if p.browser.prompt == "ReplaceRig" {
			cmd = sendLibrary(&p, 'y')
		}
		if cmd != nil {
			m, _ := p.Update(cmd())
			p = m.(panel)
		}
	}
	selectKind("ir")
	sendLibrary(&p, 'f')
	if p.browser.draft.Preset.Rig.Blocks[0].File != filepath.Join(cfg.IRDir, "cab.wav") {
		t.Fatal(p.View().Content)
	}
	selectKind("nam")
	if p.browser.draft.Preset.Rig.Blocks[0].File != filepath.Join(cfg.ModelDir, "sample.nam") {
		t.Fatal(p.View().Content)
	}
	selectKind("rig")
	q := p.browser.draft.Preset
	if q.Name != "Stack" || len(q.Rig.Blocks) != 2 || q.Rig.Blocks[1].File != filepath.Join(cfg.IRDir, "cab.wav") {
		t.Fatal(p.View().Content)
	}
	selectKind("preset")
	q = p.browser.draft.Preset
	if q.Name != "Clean" || q.InputDB != -4 || q.OutputDB != -12 || q.ModelFile != "" || len(q.Rig.Blocks) != 1 || len(q.Rig.Blocks[0].SHA256) != 64 || q.Rig.Blocks[0].File != filepath.Join(cfg.ModelDir, "sample.nam") {
		t.Fatal(q, p.View().Content)
	}
	if _, err := library.Prepare(q); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset.Name != "Stack" {
		t.Fatal("preset undo")
	}
	write(preset, body+"\n# changed")
	selectKind("preset")
	if !strings.Contains(p.browser.status, "changed") || p.browser.draft.Preset.Name != "Stack" {
		t.Fatal(p.View().Content)
	}
	if s.Clock != 4 {
		t.Fatal("failed import updated history")
	}
	// Read the state as saved by the successful selections, without exiting.
	fresh, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	next := &library.Session{Catalog: fresh, Offline: true}
	next.RestoreSelection()
	p.browser = newBrowser(next, p.browser.original)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, 'o')
	if len(p.browser.ids) != 4 {
		t.Fatal(p.browser.ids)
	}
	for i, want := range []string{"preset", "rig", "nam", "ir"} {
		if got := next.Entries[p.browser.ids[i]].Kind; got != want {
			t.Fatalf("recent %d: %s, want %s", i, got, want)
		}
	}
	sendLibrary(&p, 'g')
	if len(p.browser.ids) != 1 || p.browser.entry().Kind != "ir" || !p.browser.entry().Favorite {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryTabs(t *testing.T) {
	p, s := testLibrary(t)
	s.Entries = append(s.Entries, library.Entry{Kind: "nam", Name: "Blue", Path: "blue.nam", Recent: 2}, library.Entry{Kind: "preset", Name: "Blue preset", Path: "blue.toml"})
	p.browser.filter()
	sendLibrary(&p, 'i')
	b := p.browser
	original := b.draft.Preset.Rig
	back := func() {
		m, _ := p.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
		p = m.(panel)
	}
	check := func(label string, n int) {
		t.Helper()
		view := p.View().Content
		if len(b.ids) != n || !strings.Contains(view, "["+label+"]") || !strings.Contains(view, "Tab") || b.draft.Preset.Rig != original {
			t.Fatalf("%s: %v\n%s", label, b.ids, view)
		}
		lines := strings.Split(view, "\n")
		if len(lines) > p.height {
			t.Fatal(view)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > p.width {
				t.Fatal(view)
			}
		}
	}
	check("ALL", 3)
	back()
	check("RIG", 0)
	sendLibrary(&p, tea.KeyTab)
	check("ALL", 3)
	sendLibrary(&p, tea.KeyTab)
	check("NAM", 2)
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyTab)
	check("IR", 0)
	if !strings.Contains(p.View().Content, "None") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEnter)
	back()
	check("NAM", 2)
	if b.entry().Name != "Blue" {
		t.Fatal("lost NAM selection")
	}
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'g')
	check("NAM", 1)
	back()
	check("ALL", 3)
	sendLibrary(&p, 'g')
	check("ALL", 1)
	if b.entry().Name != "Blue" {
		t.Fatal(b.entry())
	}
	sendLibrary(&p, 'g')
	sendLibrary(&p, 'o')
	sendLibrary(&p, tea.KeyTab)
	if b.entry().Name != "Blue" {
		t.Fatal("recent order lost")
	}
	for _, key := range "/blue" {
		sendLibrary(&p, key)
	}
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyEnter)
	check("NAM", 1)
	p.width, p.height = 80, 18
	for _, label := range []string{"[NAM 1]", "[IR 0]", "[PRESET 1]", "[RIG 0]", "[ALL 3]"} {
		view := p.View().Content
		if !strings.Contains(view, label) || !strings.Contains(view, "Shift+Tab") {
			t.Fatal(label, view)
		}
		sendLibrary(&p, tea.KeyTab)
	}
}

func TestLibraryTabsLive(t *testing.T) {
	p, s := livePanel(t, true)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, 'a')
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyEsc)
	if p.browser.tab != 1 || p.muted || p.controls.Muted() || s.Next != nil {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, 'm')
	if p.browser.tab != 2 || !p.muted || !p.controls.Muted() {
		t.Fatal(p.View().Content)
	}
}

func openOfflineLibrary(t *testing.T, root string) panel {
	t.Helper()
	c, err := library.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: c, Offline: true}
	s.RestoreSelection()
	p := newLibraryPreset()
	m := newPanel(&dsp.Controls{}, "Offline", p)
	m.width, m.height = 80, 24
	m.browser = newBrowser(s, p)
	return m
}

func TestLibrarySelectionAcrossSessions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"b", "c"} {
		write(name+".nam", "{}")
		write(name+".wav", "placeholder")
		write(name+".json", `{"schema_version":1,"name":"preset","input_db":0,"output_db":0,"model_file":"b.nam"}`)
		write(name+".rig", `{"schema_version":1,"name":"rig","input_db":0,"output_db":0,"blocks":[{"id":"amp","kind":"nam","file":"b.nam"}]}`)
	}
	p := openOfflineLibrary(t, root)
	var want [len(libraryKinds)]string
	for i := range libraryKinds {
		sendLibrary(&p, tea.KeyDown)
		want[i] = p.browser.entry().Path
		// Verify each move from disk without saving or closing this panel.
		saved := openOfflineLibrary(t, root)
		if saved.browser.tab != i || saved.browser.entry().Path != want[i] {
			t.Fatalf("cursor on tab %d was not persisted", i)
		}
		if i < len(libraryKinds)-1 {
			sendLibrary(&p, tea.KeyTab)
			if next := openOfflineLibrary(t, root); next.browser.tab != i+1 {
				t.Fatalf("switch to tab %d was not persisted", i+1)
			}
		}
	}
	write("a.nam", "{}")
	p = openOfflineLibrary(t, root)
	if p.browser.tab != 4 || len(p.browser.draft.Preset.Rig.Blocks) != 0 {
		t.Fatal(p.View().Content)
	}
	for range libraryKinds {
		b := p.browser
		if got := b.entry().Path; got != want[b.tab] {
			t.Fatalf("tab %d: %s, want %s", b.tab, got, want[b.tab])
		}
		sendLibrary(&p, tea.KeyTab)
	}
	// Restore ALL's search without changing the NAM selection.
	sendLibrary(&p, tea.KeyTab)
	for _, key := range "/b.wav" {
		sendLibrary(&p, key)
	}
	sendLibrary(&p, tea.KeyEnter)
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	p = openOfflineLibrary(t, root)
	if p.browser.view().Query != "b.wav" || len(p.browser.ids) != 1 || filepath.Base(p.browser.entry().Path) != "b.wav" {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyTab)
	if p.browser.entry().Path != want[1] {
		t.Fatal("filter erased another tab's selection")
	}
}

func TestLibraryTabViewsAcrossSessions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"a.nam", "b.nam", "c.nam"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	restart := func() {
		t.Helper()
		if err := p.browser.session.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		p = openOfflineLibrary(t, root)
	}
	keys := func(runes ...rune) {
		for _, key := range runes {
			sendLibrary(&p, key)
		}
	}
	check := func(kind string, favorites, recent bool, names string) {
		t.Helper()
		b := p.browser
		title := b.lines(p.width, p.height, p.muted)[0]
		var got []string
		for _, id := range b.ids {
			got = append(got, filepath.Base(b.session.Entries[id].Path))
		}
		if libraryKinds[b.tab] != kind || strings.Contains(title, "★") != favorites || strings.Contains(title, "RECENT") != recent || strings.Join(got, " ") != names {
			t.Fatalf("%s %v\n%s", kind, got, p.View().Content)
		}
	}
	keys('o', tea.KeyTab, 'g')
	check("nam", true, false, "")
	keys(tea.KeyTab, 'g', 'o', tea.KeyTab, tea.KeyTab, tea.KeyTab)
	check("all", false, true, "a.nam b.nam c.nam")
	// Changes in ALL also update the inactive NAM list.
	keys('f', tea.KeyDown, tea.KeyDown, 'f', tea.KeyTab)
	check("nam", true, false, "a.nam c.nam")
	keys(tea.KeyDown, tea.KeyEnter)
	restart()
	check("nam", true, false, "a.nam c.nam")
	if filepath.Base(p.browser.entry().Path) != "c.nam" {
		t.Fatal("lost filtered cursor")
	}
	keys(tea.KeyTab)
	check("ir", true, true, "")
	keys(tea.KeyTab)
	check("preset", false, false, "")
	keys(tea.KeyTab)
	check("rig", false, false, "")
	keys(tea.KeyTab)
	check("all", false, true, "c.nam a.nam b.nam")
	// Only a view flag changes, with no cursor or tab movement.
	restart()
	keys('o')
	p = openOfflineLibrary(t, root)
	check("all", false, false, "a.nam b.nam c.nam")
	keys(tea.KeyTab)
	check("nam", true, false, "a.nam c.nam")
}

func TestLibraryTabQueriesAcrossSessions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"春.nam", "秋.nam", "cab.wav"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	restart := func() {
		t.Helper()
		if err := p.browser.session.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		p = openOfflineLibrary(t, root)
	}
	search := func(query string, key rune) {
		for _, r := range "/" + query {
			sendLibrary(&p, r)
		}
		sendLibrary(&p, key)
	}
	queries := [...]string{"kind:ir", "kind:NAM 春", "冬", "name:preset", "name:rig"}
	for _, query := range queries {
		search(query, tea.KeyEnter)
		sendLibrary(&p, tea.KeyTab)
	}
	search("Back", tea.KeyEsc)
	restart()
	for i, query := range queries {
		b := p.browser
		if b.tab != i || b.view().Query != query || !strings.Contains(p.View().Content, query) {
			t.Fatalf("tab %d, want %q\n%s", i, query, p.View().Content)
		}
		if i < 2 {
			if len(b.ids) != 1 || filepath.Base(b.entry().Path) != []string{"cab.wav", "春.nam"}[i] {
				t.Fatal(p.View().Content)
			}
		} else if len(b.ids) != 0 {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyTab)
	}
	// Changing only the query must persist even when the same file stays selected.
	restart()
	search("path:cab.wav", tea.KeyEnter)
	restart()
	if p.browser.view().Query != "path:cab.wav" {
		t.Fatal(p.View().Content)
	}
	search("", tea.KeyEnter)
	restart()
	if p.browser.view().Query != "" || len(p.browser.ids) != 3 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyTab)
	if p.browser.view().Query != queries[1] || len(p.browser.ids) != 1 {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryQueryHistoryAcrossSessions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	p := openOfflineLibrary(t, root)
	restart := func() {
		t.Helper()
		if err := p.browser.session.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		p = openOfflineLibrary(t, root)
	}
	typeQuery := func(query string) {
		for _, r := range "/" + query {
			sendLibrary(&p, r)
		}
	}
	recall := func(key rune, want string) {
		t.Helper()
		sendLibrary(&p, key)
		if p.browser.text != want {
			t.Fatalf("tab %d: got %q, want %q", p.browser.tab, p.browser.text, want)
		}
	}
	for _, kind := range libraryKinds {
		typeQuery("春")
		recall(tea.KeyUp, "春")
		sendLibrary(&p, tea.KeyEnter)
		typeQuery("tag:" + kind)
		sendLibrary(&p, tea.KeyEnter)
		sendLibrary(&p, tea.KeyTab)
	}
	restart()
	for _, kind := range libraryKinds {
		typeQuery("")
		if !strings.Contains(p.View().Content, "↑↓ History") {
			t.Fatal(p.View().Content)
		}
		recall(tea.KeyUp, "tag:"+kind)
		recall(tea.KeyUp, "春")
		recall(tea.KeyUp, "春")
		recall(tea.KeyDown, "tag:"+kind)
		recall(tea.KeyDown, "")
		recall(tea.KeyDown, "")
		sendLibrary(&p, tea.KeyEsc)
		if p.browser.view().Query != "tag:"+kind {
			t.Fatal(p.browser.view())
		}
		sendLibrary(&p, tea.KeyTab)
	}
	typeQuery("")
	recall(tea.KeyUp, "tag:all")
	recall(tea.KeyUp, "春")
	sendLibrary(&p, tea.KeyEnter)
	typeQuery("")
	sendLibrary(&p, tea.KeyEnter)
	restart()
	if v := p.browser.view(); v.Query != "" || len(v.QueryHistory) != 2 {
		t.Fatal(v)
	}
	typeQuery("")
	recall(tea.KeyUp, "春")
	sendLibrary(&p, '風')
	sendLibrary(&p, tea.KeyEnter)
	restart()
	typeQuery("")
	recall(tea.KeyUp, "春風")
	recall(tea.KeyUp, "春")
	recall(tea.KeyUp, "tag:all")
}

func TestLibrarySearchHistoryList(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"春.nam", "秋.nam"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	sendLibrary(&p, '/')
	if !strings.Contains(p.View().Content, "No search history") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	for _, query := range []string{"春", "秋", strings.Repeat("日本語", 12), "kind:nam"} {
		for _, key := range "/" + query {
			sendLibrary(&p, key)
		}
		sendLibrary(&p, tea.KeyEnter)
	}
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	p = openOfflineLibrary(t, root)
	sendLibrary(&p, '/')
	view := p.View().Content
	if !strings.Contains(view, "Search history  4") || !strings.Contains(view, "  春") || !strings.Contains(view, "  秋") || strings.Index(view, "  春") > strings.Index(view, "  秋") {
		t.Fatal(view)
	}
	p.width, p.height = 38, 10
	check := func(key rune, want string) {
		t.Helper()
		sendLibrary(&p, key)
		view := p.View().Content
		lines := strings.Split(view, "\n")
		if len(lines) > p.height || !strings.Contains(view, "› "+want) || strings.Count(view, "› ") != 1 || !strings.Contains(view, "Enter Confirm") || p.browser.view().Query != "kind:nam" {
			t.Fatal(view)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > p.width {
				t.Fatal(view)
			}
		}
	}
	check(tea.KeyUp, "kind:nam")
	check(tea.KeyUp, "日本語")
	check(tea.KeyUp, "秋")
	check(tea.KeyUp, "春")
	check(tea.KeyDown, "秋")
	sendLibrary(&p, tea.KeyEnter)
	if p.browser.prompt != "" || p.browser.view().Query != "秋" || len(p.browser.ids) != 1 || filepath.Base(p.browser.entry().Path) != "秋.nam" {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryLiveQueryHistoryMatches(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := openOfflineLibrary(t, t.TempDir())
	typeText := func(text string) {
		for _, r := range text {
			sendLibrary(&p, r)
		}
	}
	for _, query := range []string{"春Clean", "Drive", "春CLEAN Boost", "秋"} {
		typeText("/" + query)
		sendLibrary(&p, tea.KeyEnter)
	}
	typeText("/cLe")
	check := func(text, heading string) {
		t.Helper()
		view := p.View().Content
		if !strings.Contains(view, heading) || p.browser.text != text || p.browser.view().Query != "秋" || strings.Contains(view, "Drive") {
			t.Fatalf("want %q, %q\n%s", text, heading, view)
		}
	}
	check("cLe", "Search history  2")
	sendLibrary(&p, tea.KeyUp)
	check("春CLEAN Boost", "› 春CLEAN Boost")
	sendLibrary(&p, tea.KeyUp)
	check("春Clean", "› 春Clean")
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyDown)
	check("cLe", "Search history  2")
	typeText("冬")
	sendLibrary(&p, tea.KeyUp)
	check("cLe冬", "No matching history")
	sendLibrary(&p, tea.KeyBackspace)
	check("cLe", "Search history  2")
	sendLibrary(&p, tea.KeyUp)
	sendLibrary(&p, tea.KeyBackspace)
	check("春CLEAN Boos", "Search history  1")
	sendLibrary(&p, tea.KeyUp)
	sendLibrary(&p, tea.KeyEnter)
	if p.browser.view().Query != "春CLEAN Boost" {
		t.Fatal(p.View().Content)
	}
	typeText("/春")
	sendLibrary(&p, tea.KeyBackspace)
	if !strings.Contains(p.View().Content, "Search history  4") {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryDeleteQueryHistory(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	p := openOfflineLibrary(t, root)
	restart := func() {
		t.Helper()
		if err := p.browser.session.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		p = openOfflineLibrary(t, root)
	}
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	search := func(q string) {
		keys([]rune("/" + q)...)
		keys(tea.KeyEnter)
	}
	search("春風")
	keys(tea.KeyTab)
	search("春風")
	search("秋")
	search("春雨")
	restart()
	keys('/', '春', tea.KeyDelete, tea.KeyUp, tea.KeyUp)
	if p.browser.text != "春風" || !strings.Contains(p.View().Content, "Del Delete") {
		t.Fatal(p.View().Content)
	}
	keys(tea.KeyDelete)
	b := p.browser
	if b.text != "春" || b.historyPos != 0 || len(b.historyMatches) != 1 || b.historyMatches[0] != "春雨" || strings.Contains(p.View().Content, "春風") {
		t.Fatal(p.View().Content)
	}
	keys(tea.KeyUp, tea.KeyDelete, tea.KeyEsc)
	restart()
	v := p.browser.view()
	if v.Query != "春雨" || len(v.QueryHistory) != 1 || v.QueryHistory[0] != "秋" {
		t.Fatal(v)
	}
	search("春雨")
	keys('/', tea.KeyUp, tea.KeyUp, tea.KeyDelete, tea.KeyUp, tea.KeyDelete, tea.KeyEsc)
	restart()
	if v := p.browser.view(); v.Query != "春雨" || len(v.QueryHistory) != 0 {
		t.Fatal(v)
	}
	keys('/', tea.KeyUp)
	if p.browser.text != "" || !strings.Contains(p.View().Content, "No search history") {
		t.Fatal(p.View().Content)
	}
	keys(tea.KeyEsc, tea.KeyTab, tea.KeyTab, tea.KeyTab, tea.KeyTab, '/', tea.KeyUp)
	if p.browser.text != "春風" {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryClearTabQueryHistory(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	p := openOfflineLibrary(t, root)
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	clearHistory := func() {
		m, _ := p.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
		p = m.(panel)
	}
	keys('/', '春', tea.KeyEnter, tea.KeyTab, '/', '春', '風', tea.KeyEnter, '/', '秋', tea.KeyEnter, 'g', 'o')
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	p = openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys('/', '春', tea.KeyUp)
	if !strings.Contains(p.View().Content, "Clear") {
		t.Fatal(p.View().Content)
	}
	for _, cancel := range []rune{'n', tea.KeyEsc} {
		clearHistory()
		keys(tea.KeyEnter)
		if !strings.Contains(p.View().Content, "NAM clear 2") {
			t.Fatal(p.View().Content)
		}
		keys(cancel)
		if b := p.browser; b.prompt != "Filter" || b.text != "春風" || b.historyPos != 1 || len(b.view().QueryHistory) != 2 {
			t.Fatal(p.View().Content)
		}
	}
	clearHistory()
	keys('y')
	if b := p.browser; b.text != "春" || b.historyPos != 0 || len(b.historyMatches) != 0 || !strings.Contains(p.View().Content, "No search history") {
		t.Fatal(p.View().Content)
	}
	clearHistory()
	keys('y')
	if p.browser.text != "春y" {
		t.Fatal(p.View().Content)
	}
	keys(tea.KeyEsc)
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	p = openOfflineLibrary(t, root)
	v := p.browser.view()
	if v.Query != "秋" || !v.RecentFirst || !v.FavoritesOnly || len(v.QueryHistory) != 0 {
		t.Fatal(v)
	}
	if other := p.browser.session.View("all").QueryHistory; len(other) != 1 || other[0] != "春" {
		t.Fatal(other)
	}
}

func TestLibraryClearAllQueryHistory(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	p := openOfflineLibrary(t, root)
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	clearAll := func() {
		m, _ := p.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
		p = m.(panel)
	}
	for i := range libraryKinds {
		keys('/', '春', tea.KeyEnter, '/', rune('a'+i), tea.KeyEnter, 'g', 'o', tea.KeyTab)
	}
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	p = openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys('/', '春', tea.KeyUp)
	if !strings.Contains(p.View().Content, "Ctrl+X all tabs") {
		t.Fatal(p.View().Content)
	}
	clearAll()
	keys(tea.KeyEnter)
	if !strings.Contains(p.View().Content, "All tabs clear 10") {
		t.Fatal(p.View().Content)
	}
	keys(tea.KeyEsc)
	if p.browser.historyPos != 1 || p.browser.text != "春" {
		t.Fatal(p.View().Content)
	}
	for _, kind := range libraryKinds {
		if len(p.browser.session.View(kind).QueryHistory) != 2 {
			t.Fatal(kind)
		}
	}
	clearAll()
	keys('y')
	if p.browser.text != "春" || p.browser.historyPos != 0 || len(p.browser.historyMatches) != 0 {
		t.Fatal(p.View().Content)
	}
	keys(tea.KeyEsc)
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	p = openOfflineLibrary(t, root)
	for i, kind := range libraryKinds {
		v := p.browser.session.View(kind)
		if len(v.QueryHistory) != 0 || v.Query != string(rune('a'+i)) || !v.FavoritesOnly || !v.RecentFirst {
			t.Fatal(kind, v)
		}
	}
	// An empty current tab must not hide history in another tab.
	keys(tea.KeyTab, '/', '夏', tea.KeyEnter, tea.KeyTab, '/')
	clearAll()
	if !strings.Contains(p.View().Content, "All tabs clear 1") {
		t.Fatal(p.View().Content)
	}
	keys('y')
	clearAll()
	if p.browser.prompt != "Filter" || !strings.Contains(p.View().Content, "No search history") {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryUndoRedoQueryDeletions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	ctrl := func(key rune) {
		m, _ := p.Update(tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl})
		p = m.(panel)
	}
	check := func(all, nam string) {
		t.Helper()
		s := p.browser.session
		if strings.Join(s.View("all").QueryHistory, ",") != all || strings.Join(s.View("nam").QueryHistory, ",") != nam {
			t.Fatal(s.View("all"), s.View("nam"))
		}
	}
	keys('/', '秋', tea.KeyEnter, tea.KeyTab, '/', '春', '風', tea.KeyEnter, '/', '夏', tea.KeyEnter, '/', '春', '雨', tea.KeyEnter)
	keys('/', '春', tea.KeyUp, tea.KeyUp, tea.KeyDelete)
	check("秋", "春雨,夏")
	ctrl('d')
	keys('y')
	ctrl('x')
	keys('y')
	check("", "")
	if !strings.Contains(p.View().Content, "Ctrl+Z") {
		t.Fatal(p.View().Content)
	}
	ctrl('z')
	check("秋", "")
	ctrl('z')
	check("秋", "春雨,夏")
	if b := p.browser; b.text != "春" || len(b.historyMatches) != 1 || b.historyMatches[0] != "春雨" {
		t.Fatal(p.View().Content)
	}
	keys(tea.KeyEsc, 'g', 'o', '/', '冬', tea.KeyEnter, '/')
	ctrl('d')
	keys('n')
	ctrl('z')
	check("秋", "冬,春雨,夏,春風")
	if v := p.browser.view(); v.Query != "冬" || !v.FavoritesOnly || !v.RecentFirst || p.browser.session.CanUndoQueryDeletion() {
		t.Fatal(v)
	}
	ctrl('z')
	check("秋", "冬,春雨,夏,春風")
	if !strings.Contains(p.View().Content, "Ctrl+Y") {
		t.Fatal(p.View().Content)
	}
	ctrl('y')
	check("秋", "冬,春雨,夏")
	if view := p.View().Content; !strings.Contains(view, "Ctrl+Z") || !strings.Contains(view, "Ctrl+Y") {
		t.Fatal(view)
	}
	restart := func() {
		t.Helper()
		if err := p.browser.session.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		p = openOfflineLibrary(t, root)
		keys('/')
	}
	restart()
	if !p.browser.session.CanUndoQueryDeletion() || !p.browser.session.CanRedoQueryDeletion() {
		t.Fatal("missing undo or redo after restart")
	}
	ctrl('z')
	check("秋", "冬,春雨,夏,春風")
	restart()
	ctrl('y')
	check("秋", "冬,春雨,夏")
	ctrl('y')
	check("秋", "冬")
	ctrl('y')
	check("", "冬")
	ctrl('y')
	check("", "冬")
	ctrl('z')
	check("秋", "冬")
	ctrl('y')
	check("", "冬")
	if v := p.browser.view(); v.Query != "冬" || !v.FavoritesOnly || !v.RecentFirst {
		t.Fatal(v)
	}
	restart()
	check("", "冬")
	ctrl('z')
	check("秋", "冬")
	restart()
	ctrl('y')
	check("", "冬")
	ctrl('z')
	ctrl('z')
	check("秋", "冬,春雨,夏")
	keys(tea.KeyUp, tea.KeyDelete)
	restart()
	if p.browser.session.CanRedoQueryDeletion() {
		t.Fatal("new deletion retained redo after restart")
	}
	check("秋", "春雨,夏")
}

func TestLibraryPurgeQueryHistory(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "amp.nam"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, root)
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	ctrl := func(key rune) {
		m, _ := p.Update(tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl})
		p = m.(panel)
	}
	restart := func() {
		t.Helper()
		if err := p.browser.session.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		p = openOfflineLibrary(t, root)
		p.width, p.height = 38, 10
	}
	keys('f', tea.KeyEnter, 'g', 'o', '/', '春', tea.KeyEnter, tea.KeyTab, '/', '夏', tea.KeyEnter, '/', '冬', tea.KeyEnter, '/', tea.KeyUp, tea.KeyDelete)
	ctrl('x')
	keys('y')
	ctrl('z')
	restart()
	keys('/', '夏', tea.KeyUp)
	if !strings.Contains(p.View().Content, "Ctrl+P") {
		t.Fatal(p.View().Content)
	}
	for _, cancel := range []rune{'n', tea.KeyEsc} {
		ctrl('p')
		keys(tea.KeyEnter)
		if view := p.View().Content; !strings.Contains(view, "Undo") || !strings.Contains(view, "Cannot undo") {
			t.Fatal(view)
		}
		keys(cancel)
		b := p.browser
		if b.historyPos != 1 || b.text != "夏" || !b.session.CanUndoQueryDeletion() || !b.session.CanRedoQueryDeletion() {
			t.Fatal(p.View().Content)
		}
	}
	ctrl('p')
	keys('y')
	check := func() {
		t.Helper()
		b := p.browser
		s := b.session
		if b.tab != 1 || len(b.ids) != 1 || b.text != "" || b.searchDraft != "" || b.historyPos != 0 || len(b.historyMatches) != 0 || s.CanUndoQueryDeletion() || s.CanRedoQueryDeletion() {
			t.Fatal(p.View().Content)
		}
		for _, tab := range libraryKinds {
			if v := s.View(tab); v.Query != "" || len(v.QueryHistory) != 0 {
				t.Fatal(tab, v)
			}
		}
		if v := s.View("all"); !v.FavoritesOnly || !v.RecentFirst || !s.Entries[0].Favorite || s.Entries[0].Recent == 0 {
			t.Fatal(v, s.Entries)
		}
	}
	check()
	ctrl('z')
	ctrl('y')
	check()
	// Reopen without calling SaveSelection or exiting the first panel.
	p = openOfflineLibrary(t, root)
	check()
}

func TestPurgeHistorySaveRetry(t *testing.T) {
	state, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	p := openOfflineLibrary(t, root)
	for _, key := range []rune{'/', '春', tea.KeyEnter, '/'} {
		sendLibrary(&p, key)
	}
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	purge := func() {
		m, _ := p.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
		p = m.(panel)
	}
	purge()
	sendLibrary(&p, 'n')
	if other := openOfflineLibrary(t, root); !other.browser.session.HasQueryData() {
		t.Fatal("cancel removed saved queries")
	}
	// Make XDG_STATE_HOME a regular file so the write fails even as root.
	blocked := filepath.Join(state, "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked)
	purge()
	sendLibrary(&p, 'y')
	if view := p.View().Content; !strings.Contains(view, "save failed") || !strings.Contains(view, "Retry") || p.browser.session.HasQueryData() {
		t.Fatal(view)
	}
	t.Setenv("XDG_STATE_HOME", state)
	sendLibrary(&p, 'r')
	if p.browser.prompt != "Filter" || openOfflineLibrary(t, root).browser.session.HasQueryData() {
		t.Fatal("retry did not persist purge")
	}
}

func TestLibraryHistoryImmediateSave(t *testing.T) {
	state, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	p := openOfflineLibrary(t, root)
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	ctrl := func(key rune) {
		m, _ := p.Update(tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl})
		p = m.(panel)
	}
	// Inspect a fresh session while the original is still open.
	check := func(all, nam string, undo, redo bool) {
		t.Helper()
		saved := openOfflineLibrary(t, root).browser.session
		if strings.Join(saved.View("all").QueryHistory, ",") != all || strings.Join(saved.View("nam").QueryHistory, ",") != nam || saved.CanUndoQueryDeletion() != undo || saved.CanRedoQueryDeletion() != redo {
			t.Fatalf("saved ALL=%v NAM=%v undo=%t redo=%t", saved.View("all"), saved.View("nam"), saved.CanUndoQueryDeletion(), saved.CanRedoQueryDeletion())
		}
	}
	keys('/', '秋', tea.KeyEnter, tea.KeyTab, '/', '冬', tea.KeyEnter, '/', '春', tea.KeyEnter, '/', tea.KeyDelete)
	ctrl('x')
	keys('n')
	ctrl('z')
	ctrl('y')
	check("秋", "春,冬", false, false)
	keys(tea.KeyUp, tea.KeyDelete)
	check("秋", "冬", true, false)
	ctrl('z')
	check("秋", "春,冬", false, true)
	ctrl('y')
	check("秋", "冬", true, false)
	ctrl('d')
	keys('y')
	check("秋", "", true, false)
	ctrl('x')
	keys('y')
	check("", "", true, false)
	ctrl('z')
	check("秋", "", true, true)
	// Retrying a failed write must not undo the next step.
	blocked := filepath.Join(state, "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked)
	ctrl('z')
	if !strings.Contains(p.View().Content, "save failed") {
		t.Fatal(p.View().Content)
	}
	t.Setenv("XDG_STATE_HOME", state)
	check("秋", "", true, true)
	keys('r')
	check("秋", "冬", true, true)
}

func TestLibraryQueryImmediateSave(t *testing.T) {
	state, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	p := openOfflineLibrary(t, root)
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	check := func(query, history string) {
		t.Helper()
		v := openOfflineLibrary(t, root).browser.session.View("nam")
		if v.Query != query || strings.Join(v.QueryHistory, ",") != history {
			t.Fatalf("saved %+v, want %q / %q", v, query, history)
		}
	}
	keys(tea.KeyTab, '/', '春', tea.KeyEnter)
	check("春", "春")
	keys('/', '冬')
	check("春", "春")
	keys(tea.KeyEsc)
	check("春", "春")
	keys('/', '夏', tea.KeyEnter)
	check("夏", "夏,春")
	keys('/', tea.KeyUp, tea.KeyUp, tea.KeyEnter)
	check("春", "春,夏")
	keys('/', tea.KeyEnter)
	check("", "春,夏")
	blocked := filepath.Join(state, "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked)
	keys('/', '秋', tea.KeyEnter)
	if !strings.Contains(p.View().Content, "save failed") {
		t.Fatal(p.View().Content)
	}
	t.Setenv("XDG_STATE_HOME", state)
	check("", "春,夏")
	keys('r')
	if p.browser.prompt != "" {
		t.Fatal(p.View().Content)
	}
	check("秋", "秋,春,夏")
}

func TestLibraryAssetImmediateSave(t *testing.T) {
	state, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	for _, name := range []string{"a.nam", "b.nam"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	check := func(favorite bool, recent string) {
		t.Helper()
		s := openOfflineLibrary(t, root).browser.session
		var names []string
		for _, i := range s.Filter("", false, true) {
			if s.Entries[i].Recent > 0 {
				names = append(names, filepath.Base(s.Entries[i].Path))
			}
		}
		if s.Entries[0].Favorite != favorite || strings.Join(names, ",") != recent {
			t.Fatalf("favorite=%v recent=%v", s.Entries[0].Favorite, names)
		}
	}
	keys('f')
	check(true, "")
	keys('g', 'f')
	check(false, "")
	keys('g', tea.KeyEnter)
	check(false, "a.nam")
	keys(tea.KeyDown)
	check(false, "a.nam")
	keys('+')
	check(false, "b.nam,a.nam")
	keys(tea.KeyUp, tea.KeyEnter)
	check(false, "a.nam,b.nam")
	blocked := filepath.Join(state, "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked)
	keys('f')
	if !strings.Contains(p.View().Content, "save failed") {
		t.Fatal(p.View().Content)
	}
	t.Setenv("XDG_STATE_HOME", state)
	keys('r')
	check(true, "a.nam,b.nam")
	keys(tea.KeyDown)
	t.Setenv("XDG_STATE_HOME", blocked)
	keys('+')
	if !strings.Contains(p.View().Content, "save failed") {
		t.Fatal(p.View().Content)
	}
	count := len(p.browser.draft.Preset.Rig.Blocks)
	t.Setenv("XDG_STATE_HOME", state)
	keys('r')
	check(true, "b.nam,a.nam")
	if len(p.browser.draft.Preset.Rig.Blocks) != count || p.browser.session.Clock != 4 {
		t.Fatal("retry repeated the selection")
	}
}

func TestLibraryNavigationImmediateSave(t *testing.T) {
	state, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	for _, name := range []string{"a.nam", "b.nam", "c.nam"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	check := func(tab string, row int) {
		t.Helper()
		b := openOfflineLibrary(t, root).browser
		if libraryKinds[b.tab] != tab || b.cursor != row || b.session.Clock != 0 {
			t.Fatalf("want %s row %d, got %s row %d clock %d", tab, row, libraryKinds[b.tab], b.cursor, b.session.Clock)
		}
	}
	update := func(k tea.KeyPressMsg) {
		m, _ := p.Update(k)
		p = m.(panel)
	}
	sendLibrary(&p, tea.KeyDown)
	check("all", 1)
	update(tea.KeyPressMsg{Code: tea.KeyDown, IsRepeat: true})
	check("all", 2)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyTab)
	check("ir", 0)
	update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	check("nam", 1)
	sendLibrary(&p, tea.KeyUp)
	check("nam", 0)
	// Even with an unwritable state path, a boundary key should be a no-op.
	blocked := filepath.Join(state, "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked)
	sendLibrary(&p, tea.KeyUp)
	if p.browser.prompt != "" {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyDown)
	if !strings.Contains(p.View().Content, "save failed") {
		t.Fatal(p.View().Content)
	}
	t.Setenv("XDG_STATE_HOME", state)
	check("nam", 0)
	sendLibrary(&p, 'r')
	check("nam", 1)
	update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	check("all", 2)
}

func TestLibraryDeleteRecentFile(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"a.nam", "b.nam", "c.nam"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	keys(tea.KeyEnter, tea.KeyDown, tea.KeyEnter, 'f', tea.KeyDown, tea.KeyEnter, 'o', tea.KeyTab, 'o', tea.KeyUp)
	b := p.browser
	if filepath.Base(b.entry().Path) != "b.nam" || !strings.Contains(p.View().Content, "Del") {
		t.Fatal(p.View().Content)
	}
	rig := b.draft.Preset.Rig
	keys(tea.KeyDelete)
	if b.entry().Recent != 0 || !b.entry().Favorite || b.cursor != 2 || b.draft.Preset.Rig != rig || b.session.Clock != 3 {
		t.Fatal(p.View().Content)
	}
	// A second Delete on the same file must not remove its neighbor.
	keys(tea.KeyDelete)
	saved := openOfflineLibrary(t, root).browser
	if saved.entry().Recent != 0 || !saved.entry().Favorite || len(saved.tabs[0].recentIDs) != 2 || !saved.session.CanUndoRecentDeletion() || saved.session.CanUndoQueryDeletion() {
		t.Fatal(saved.entry())
	}
	for _, i := range []int{0, 1} {
		var names []string
		for _, id := range saved.tabs[i].ids {
			names = append(names, filepath.Base(saved.session.Entries[id].Path))
		}
		if strings.Join(names, ",") != "c.nam,a.nam,b.nam" {
			t.Fatal(names)
		}
	}
	keys(tea.KeyEnter)
	if b.cursor != 0 || b.entry().Recent != 4 || filepath.Base(b.entry().Path) != "b.nam" {
		t.Fatal(p.View().Content)
	}
	keys('/', 'b', tea.KeyEnter, '/', tea.KeyUp, tea.KeyDelete, tea.KeyEsc)
	if b.entry().Recent != 4 || !b.session.CanUndoQueryDeletion() {
		t.Fatal("search deletion affected file history")
	}
	keys(tea.KeyDelete)
	if b.entry().Recent != 0 || !b.session.CanUndoQueryDeletion() {
		t.Fatal("file deletion affected search undo")
	}
	keys(tea.KeyTab, tea.KeyDelete)
	if len(b.ids) != 0 || b.session.Clock != 4 {
		t.Fatal("empty tab changed history")
	}
}

func TestLibraryClearTabRecentFiles(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"a.nam", "b.nam", "cab.wav"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	clearTab := func() {
		m, _ := p.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
		p = m.(panel)
	}
	check := func(want string) {
		t.Helper()
		s := openOfflineLibrary(t, root).browser.session
		var names []string
		for _, id := range s.Filter("", false, true) {
			if s.Entries[id].Recent > 0 {
				names = append(names, filepath.Base(s.Entries[id].Path))
			}
		}
		if strings.Join(names, ",") != want || len(s.Entries) != 3 || !s.Entries[0].Favorite {
			t.Fatal(names, s.Entries)
		}
	}
	keys(tea.KeyTab, tea.KeyEnter, 'f', tea.KeyDown, tea.KeyEnter, tea.KeyTab, tea.KeyEnter, tea.KeyTab, tea.KeyTab, tea.KeyTab, tea.KeyTab)
	keys('o', 'g', '/', 'z', tea.KeyEnter)
	b := p.browser
	rig := b.draft.Preset.Rig
	if len(b.ids) != 0 || !strings.Contains(p.View().Content, "Ctrl+D") {
		t.Fatal(p.View().Content)
	}
	for _, cancel := range []rune{'n', tea.KeyEsc} {
		clearTab()
		keys(tea.KeyEnter)
		if !strings.Contains(p.View().Content, "NAM recent selections: 2") {
			t.Fatal(p.View().Content)
		}
		keys(cancel)
		if p.quitting || b.prompt != "" {
			t.Fatal(p.View().Content)
		}
		check("cab.wav,b.nam,a.nam")
	}
	clearTab()
	keys('y')
	check("cab.wav")
	v := b.view()
	if b.draft.Preset.Rig != rig || !v.FavoritesOnly || !v.RecentFirst || v.Query != "z" || strings.Join(v.QueryHistory, ",") != "z" {
		t.Fatal(v)
	}
	clearTab()
	if b.prompt != "" {
		t.Fatal("empty recent history prompted for deletion")
	}
	keys(tea.KeyTab, tea.KeyTab, tea.KeyTab, tea.KeyTab)
	clearTab()
	if !strings.Contains(p.View().Content, "all types") {
		t.Fatal(p.View().Content)
	}
	keys('y')
	check("")
}

func TestLibraryClearAllRecentFiles(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"amp.nam", "cab.wav"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	clearAll := func() {
		m, _ := p.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
		p = m.(panel)
	}
	keys(tea.KeyTab, tea.KeyEnter, 'f', tea.KeyTab, tea.KeyEnter, tea.KeyTab, '/', 'z', tea.KeyEnter)
	b := p.browser
	rig := b.draft.Preset.Rig
	// Even an empty tab can clear the unfiltered catalog's recent files.
	for range libraryKinds {
		if !strings.Contains(p.View().Content, "Ctrl+X") {
			t.Fatal(p.View().Content)
		}
		clearAll()
		keys(tea.KeyEnter)
		if view := p.View().Content; !strings.Contains(view, "all types") || !strings.Contains(view, "recent selections: 2") {
			t.Fatal(view)
		}
		keys(tea.KeyEsc)
		if b.prompt != "" || p.quitting || len(b.tabs[0].recentIDs) != 2 {
			t.Fatal(p.View().Content)
		}
		keys(tea.KeyTab)
	}
	keys('/')
	clearAll()
	keys('n', tea.KeyEsc)
	if len(b.tabs[0].recentIDs) != 2 {
		t.Fatal("query prompt affected recent files")
	}
	clearAll()
	keys('y')
	saved := openOfflineLibrary(t, root).browser
	if b.draft.Preset.Rig != rig || b.tab != 3 || saved.tab != 3 || len(saved.session.Entries) != 2 || !saved.session.Entries[0].Favorite || saved.view().Query != "z" || strings.Join(saved.view().QueryHistory, ",") != "z" {
		t.Fatal(p.View().Content)
	}
	for i := range libraryKinds {
		if len(b.tabs[i].recentIDs) != 0 || len(saved.tabs[i].recentIDs) != 0 {
			t.Fatal(libraryKinds[i])
		}
	}
	clearAll()
	if b.prompt != "" || strings.Contains(p.View().Content, "Ctrl+X") {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryUndoRecentDeletions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"a.nam", "b.nam", "c.wav", "d.wav"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys := func(seq ...rune) {
		for _, key := range seq {
			sendLibrary(&p, key)
		}
	}
	ctrl := func(key rune) {
		m, _ := p.Update(tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl})
		p = m.(panel)
	}
	check := func(want string) {
		t.Helper()
		saved := openOfflineLibrary(t, root).browser.session
		var names []string
		for _, id := range saved.Filter("", false, true) {
			if saved.Entries[id].Recent > 0 {
				names = append(names, filepath.Base(saved.Entries[id].Path))
			}
		}
		if strings.Join(names, ",") != want || !saved.Entries[0].Favorite {
			t.Fatal(names, saved.Entries)
		}
	}
	keys(tea.KeyEnter, 'f', tea.KeyDown, tea.KeyEnter, tea.KeyDown, tea.KeyEnter, tea.KeyDown, tea.KeyEnter, 'o')
	keys(tea.KeyDelete)
	check("c.wav,b.nam,a.nam")
	keys(tea.KeyTab)
	ctrl('d')
	keys('y')
	check("c.wav")
	ctrl('x')
	keys('y')
	check("")
	b := p.browser
	rig := b.draft.Preset.Rig
	if !strings.Contains(p.View().Content, "Ctrl+U") {
		t.Fatal(p.View().Content)
	}
	ctrl('u')
	check("c.wav")
	ctrl('u')
	check("c.wav,b.nam,a.nam")
	ctrl('u')
	check("d.wav,c.wav,b.nam,a.nam")
	if b.draft.Preset.Rig != rig || b.tab != 1 || b.session.Clock != 4 || strings.Contains(p.View().Content, "Ctrl+U") {
		t.Fatal(p.View().Content)
	}
	reopen := func() {
		p = openOfflineLibrary(t, root)
		p.width, p.height = 38, 10
	}
	reopen()
	if !strings.Contains(p.View().Content, "Ctrl+R") {
		t.Fatal(p.View().Content)
	}
	ctrl('r')
	check("c.wav,b.nam,a.nam")
	reopen()
	ctrl('r')
	check("c.wav")
	ctrl('r')
	check("")
	reopen()
	for range 3 {
		ctrl('u')
	}
	check("d.wav,c.wav,b.nam,a.nam")
	ctrl('x')
	keys('y', tea.KeyEnter)
	ctrl('u')
	check("a.nam,d.wav,c.wav,b.nam")

	ctrl('p')
	keys('n')
	check("a.nam,d.wav,c.wav,b.nam")
	ctrl('r')
	check("a.nam")
	ctrl('p')
	keys('y')
	check("")
	reopen()
	if p.browser.hasRecentData() {
		t.Fatal("purged selection history survived restart")
	}
}

func TestLibraryKeyHelp(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	sendLibrary(&p, tea.KeyEnter)
	before := p.View().Content
	if !strings.Contains(before, "? Keys") {
		t.Fatal(before)
	}
	sendLibrary(&p, '?')
	for i, page := range libraryKeys {
		lines := strings.Split(p.View().Content, "\n")
		if len(lines) != 10 || !strings.Contains(lines[1], page.title) {
			t.Fatalf("page %d: %v", i+1, lines)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > p.width {
				t.Errorf("page %d: too wide: %q", i+1, line)
			}
		}
		sendLibrary(&p, tea.KeyPgDown)
	}
	for _, tc := range []struct {
		key  rune
		want string
	}{
		{'2', "Search history"}, {tea.KeyRight, "Ctrl+U / Ctrl+R"}, {tea.KeyUp, "Ctrl+Z / Ctrl+Y"}, {'3', "Recent selections"},
	} {
		sendLibrary(&p, tc.key)
		got := p.View().Content
		for _, want := range []string{tc.want, "Delete", "Ctrl+D", "Ctrl+X", "Ctrl+P"} {
			if !strings.Contains(got, want) {
				t.Fatal(got)
			}
		}
	}
	for _, key := range []rune{tea.KeyDelete, 'x', 'f', tea.KeyTab, 'v', 'p', tea.KeyEsc} {
		if cmd := sendLibrary(&p, key); cmd != nil {
			t.Fatal(key)
		}
	}
	if before != p.View().Content || s.CanUndoRecentDeletion() || s.Entries[0].Favorite {
		t.Fatal(p.View().Content)
	}
}

func TestOfflineLibraryHelpAndQuestionMark(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := openOfflineLibrary(t, t.TempDir())
	sendLibrary(&p, '/')
	sendLibrary(&p, '?')
	if p.browser.text != "?" || p.browser.helpPage != 0 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	for _, closeKey := range []rune{'?', tea.KeyEsc} {
		m, _ := p.Update(tea.KeyPressMsg{Code: '/', Mod: tea.ModShift, Text: "?"})
		p = m.(panel)
		if !strings.Contains(p.View().Content, "Key bindings") {
			t.Fatal(p.View().Content)
		}
		if cmd := sendLibrary(&p, closeKey); cmd != nil || p.browser.helpPage != 0 || p.quitting {
			t.Fatal(p.View().Content)
		}
	}
}

func TestLibraryHelpPagePersistence(t *testing.T) {
	state, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	open := func(root string, page int) panel {
		t.Helper()
		p := openOfflineLibrary(t, root)
		if p.browser.helpPage != 0 {
			t.Fatal("help opened on startup")
		}
		sendLibrary(&p, '?')
		if p.browser.helpPage != page || !strings.Contains(p.View().Content, libraryKeys[page-1].title) {
			t.Fatal(p.View().Content)
		}
		return p
	}
	p := open(root, 1)
	sendLibrary(&p, '3')
	open(root, 3) // Saved even before closing help.
	open(t.TempDir(), 1)
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, '?')
	if p.browser.helpPage != 3 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, '?')
	sendLibrary(&p, tea.KeyTab)
	p = open(root, 4)
	if p.browser.tab != 1 {
		t.Fatal("lost tab")
	}
	blocked := filepath.Join(state, "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked)
	sendLibrary(&p, '4')
	if p.browser.prompt != "" {
		t.Fatal("rewrote unchanged page")
	}
	sendLibrary(&p, tea.KeyHome)
	if !strings.Contains(p.View().Content, "save failed") {
		t.Fatal(p.View().Content)
	}
	t.Setenv("XDG_STATE_HOME", state)
	open(root, 4)
	sendLibrary(&p, 'r')
	if !strings.Contains(p.View().Content, libraryKeys[0].title) {
		t.Fatal(p.View().Content)
	}
	p = open(root, 1)
	p.browser.session.RememberHelpPage(len(libraryKeys) + 1)
	if err := p.browser.session.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	open(root, 1)
}

func TestLibraryHelpSearch(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	keys := func(text string) {
		t.Helper()
		for _, r := range text {
			if cmd := sendLibrary(&p, r); cmd != nil {
				t.Fatalf("unexpected command for %q", r)
			}
		}
	}
	keys("?4/ctrl+d")
	b := p.browser
	if len(b.helpSearch.hits) != 2 || !strings.Contains(p.View().Content, "Search history") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyDown)
	if !strings.Contains(p.View().Content, "Recent selections") {
		t.Fatal(p.View().Content)
	}
	// Moving the text cursor does not reset the selected hit.
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, tea.KeyRight)
	if b.helpSearch.cursor != 1 {
		t.Fatal(b.helpSearch.cursor, p.View().Content)
	}
	sendLibrary(&p, tea.KeyEnter)
	if b.helpSearch != nil || b.helpPage != 3 || openOfflineLibrary(t, root).browser.session.HelpPage() != 3 {
		t.Fatal(p.View().Content)
	}
	keys("/Search history deletex")
	sendLibrary(&p, tea.KeyEnter)
	if !strings.Contains(p.View().Content, "No matching keys") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyBackspace)
	if len(b.helpSearch.hits) == 0 || b.helpSearch.hits[0].page != 2 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	keys("/q?/" + strings.Repeat("音", 70))
	if !strings.HasPrefix(b.helpSearch.query, "q?/") || !strings.Contains(p.View().Content, "▏") {
		t.Fatal(p.View().Content)
	}
	for _, line := range strings.Split(p.View().Content, "\n") {
		if ansi.StringWidth(line) > p.width {
			t.Fatal(line)
		}
	}
	sendLibrary(&p, tea.KeyEsc)
	if b.helpPage != 3 || b.helpSearch != nil || b.session.HasQueryData() {
		t.Fatal(p.View().Content)
	}
	keys("/favorite")
	if !strings.Contains(p.View().Content, "Favorite") {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryPromptForwardDelete(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	p.browser.visible = true
	for _, k := range "rabc" {
		sendLibrary(&p, k)
	}
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, tea.KeyDelete)
	if p.browser.text != "ac" {
		t.Fatalf("Delete in Name: %q", p.browser.text)
	}
	m, _ := p.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	p = m.(panel)
	if p.browser.text != "a" {
		t.Fatalf("Ctrl+D in Name: %q", p.browser.text)
	}
	sendLibrary(&p, tea.KeyEnter)
	if p.browser.draft.Preset.Name != "a" {
		t.Fatal(p.browser.draft.Preset.Name)
	}
	// Without a selected search, Delete edits the Filter text too.
	for _, k := range "/xyz" {
		sendLibrary(&p, k)
	}
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, tea.KeyDelete)
	if p.browser.prompt != "Filter" || p.browser.text != "xy" {
		t.Fatalf("Delete in Filter: %q %q", p.browser.prompt, p.browser.text)
	}
}

func TestAdoptKeepsScanContext(t *testing.T) {
	p, _ := livePanel(t, true)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.scanCtx = ctx
	cmd := sendLibrary(&p, 'p')
	if cmd == nil {
		t.Fatal("no switch")
	}
	m, _ := p.Update(cmd())
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	if p.browser.poll != nil || p.browser.busy {
		t.Fatal("fade not adopted")
	}
	if p.scanCtx != ctx {
		t.Fatal("adopt dropped the program context")
	}
}

func TestLibraryRepeatSearchAfterUndo(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	p := openOfflineLibrary(t, root)
	s := p.browser.session
	for _, tab := range []string{"all", "nam"} {
		s.SetView(tab, library.TabView{QueryHistory: []string{"a", "b"}})
	}
	s.DeleteQueries([]string{"all", "nam"}, "")
	s.UndoQueryDeletion()
	for _, key := range []rune{'/', 'b', tea.KeyEnter} {
		sendLibrary(&p, key)
	}
	p = openOfflineLibrary(t, root)
	s = p.browser.session
	if !s.RedoQueryDeletion() || strings.Join(s.View("all").QueryHistory, ",") != "b" || len(s.View("nam").QueryHistory) != 0 {
		t.Fatalf("redo after reusing b: all=%+v nam=%+v", s.View("all"), s.View("nam"))
	}
	if !s.UndoQueryDeletion() || strings.Join(s.View("all").QueryHistory, ",") != "b,a" {
		t.Fatal(s.View("all"))
	}
}

func TestLibraryFilterPaste(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := openOfflineLibrary(t, t.TempDir())
	b := p.browser
	b.session.SetView("all", library.TabView{QueryHistory: []string{"春Clean", "Drive"}})
	sendLibrary(&p, '/')
	paste := func(text string) { applyPackMessage(&p, tea.PasteMsg{Content: text}) }
	paste("春")
	if b.text != "春" || b.searchDraft != "春" || len(b.historyMatches) != 1 || b.view().Query != "" {
		t.Fatalf("paste %q, draft %q, matches %v", b.text, b.searchDraft, b.historyMatches)
	}
	sendLibrary(&p, tea.KeyUp)
	paste("\n")
	paste(strings.Repeat("a", library.QueryInputLimit))
	if b.historyPos != 1 || b.text != "春Clean" {
		t.Fatal(b.text, b.historyPos)
	}
	paste(" Boost")
	if b.historyPos != 0 || b.text != "春Clean Boost" || len(b.historyMatches) != 0 {
		t.Fatal(b.text, b.historyMatches)
	}
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	paste("ignored")
	if b.clearHistoryTabs == nil || b.text != "春Clean Boost" {
		t.Fatal("paste changed a confirmation")
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyEnter)
	if b.view().Query != "春Clean Boost" {
		t.Fatal(b.view())
	}
}

func TestLibraryPasteRequiresActiveField(t *testing.T) {
	p, _ := livePanel(t, true)
	b := p.browser
	paste := func(text string) { applyPackMessage(&p, tea.PasteMsg{Content: text}) }
	sendLibrary(&p, '/')
	paste("ignored")
	if p.muted || p.pendingInput == nil || b.text != "" {
		t.Fatal("paste bypassed mute confirmation")
	}
	sendLibrary(&p, 'm')
	applyPackMessage(&p, tea.BlurMsg{})
	paste("blurred")
	applyPackMessage(&p, tea.FocusMsg{})
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 20, Height: 8})
	paste("small")
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 80, Height: 24})
	paste("clean")
	if !p.muted || b.text != "clean" {
		t.Fatal(b.text, p.muted)
	}
	sendLibrary(&p, tea.KeyEsc)
	for _, key := range "rjs" {
		sendLibrary(&p, key)
		paste("12")
		if b.text != "12" || b.prompt == "" {
			t.Fatalf("key %c: prompt %q text %q", key, b.prompt, b.text)
		}
		sendLibrary(&p, tea.KeyEsc)
	}
}
