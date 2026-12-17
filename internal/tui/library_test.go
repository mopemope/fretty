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
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func testLibrary(t *testing.T) (panel, *library.Session) {
	t.Helper()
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
	if quit != nil || s.Next != nil || p.controls != old || !p.muted || !strings.Contains(p.browser.status, "固定サイズ") {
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
	for _, k := range "sjazz" {
		sendLibrary(&p, k)
	}
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil {
		t.Fatal("missing save")
	}
	m, _ := p.Update(cmd())
	q, err := config.LoadRig(filepath.Join(s.Dir, "jazz.json"))
	if err != nil || q.Name != "Jazz" || q.Rig.Pitch != (dsp.Pitch{Semitones: 24, Mix: 1}) || s.Next != nil {
		t.Fatal(err, m.(panel).browser.status)
	}
}

func TestPreviewCancelRestoresBypass(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'b')
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, 'a')
	p.bpm = 96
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
	if !p.memoryB || p.otherInput != -1 || p.bpm != 96 || !p.muted || p.clicking {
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
	if p.muted || !strings.Contains(p.View().Content, "LIVE") {
		t.Fatal("live editor")
	}
	return p, s
}

func TestLibraryLive(t *testing.T) {
	p, s := livePanel(t, true)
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
	if branch() != "right" || !strings.Contains(p.browser.lines(60, 10)[4], "2/2 R") {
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
	if !strings.Contains(p.browser.lines(60, 10)[4], "3/3 POST") {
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
	if !strings.Contains(p.View().Content, "固定サイズ") {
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
	cmd := sendLibrary(&p, tea.KeyEnter)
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
		t.Fatal(p.browser.query, p.browser.ids)
	}
	sendLibrary(&p, '/')
	sendLibrary(&p, tea.KeyEnter)
	if len(p.browser.ids) != 2 || !p.muted {
		t.Fatal(p.browser.ids, p.muted)
	}
}

func TestLibraryLiveFilter(t *testing.T) {
	p, _ := livePanel(t, true)
	sendLibrary(&p, '/')
	if !strings.Contains(p.View().Content, "kind:NAM") {
		t.Fatal(p.View().Content)
	}
	for _, r := range "kind:NAM" {
		sendLibrary(&p, r)
	}
	sendLibrary(&p, tea.KeyEnter)
	if p.muted || p.controls.Muted() || len(p.browser.ids) != 1 {
		t.Fatal(p.browser.query, p.muted, p.browser.ids)
	}
	sendLibrary(&p, '/')
	sendLibrary(&p, 'm')
	if !p.muted || !p.controls.Muted() || p.browser.text != "" {
		t.Fatal("mute must take priority")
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
	if p.browser.query != "" {
		t.Fatal(p.browser.query)
	}
}

func TestLibraryAssetStatus(t *testing.T) {
	for _, tc := range []struct{ op, kind, reason string }{
		{"save", "ir", "変更"},
		{"load", "nam", "見つかりません"},
		{"preview", "ir", "見つかりません"},
		{"size", "nam", "変更"},
		{"role", "ir", "変更"},
		{"namRole", "nam", "変更"},
		{"namRoleMissing", "nam", "見つかりません"},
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
			if tc.reason == "変更" {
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
			want := "2段目 " + strings.ToUpper(tc.kind) + " " + tc.reason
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
	if next != nil || s.Next != nil || s.Return != nil || got.controls != old || got.muted || got.browser.busy || !strings.Contains(got.View().Content, "復帰元 1段目 NAM 見つかりません") {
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
	if b.draft.Preset.Rig.Pitch != want || !strings.Contains(p.View().Content, "-7st 0.75") || !strings.Contains(p.View().Content, "s 保存") {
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
	for _, k := range "j-24 1" {
		sendLibrary(&p, k)
	}
	sendLibrary(&p, tea.KeyEnter)
	if p.muted || p.controls != old || p.currentPreset().Rig.Pitch != (dsp.Pitch{}) || s.Next != nil || p.browser.draft.Preset.Rig.Pitch.Semitones != -24 {
		t.Fatal("live pitch edit must only change the draft")
	}
	sendLibrary(&p, 'j')
	sendLibrary(&p, 'm')
	if !p.muted {
		t.Fatal("pitch prompt blocked mute")
	}
	if sendLibrary(&p, 'q') == nil || !p.quitting {
		t.Fatal("pitch prompt blocked quit")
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
		if !strings.Contains(view, "警告: amp_cab + cab IR "+want) || strings.Count(view, "\n") >= 10 {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
	}
	sendLibrary(&p, '/')
	if strings.Contains(p.View().Content, "警告:") {
		t.Fatal("warning obscures prompt")
	}
}
