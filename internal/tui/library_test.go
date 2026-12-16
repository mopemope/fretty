package tui

import (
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
	sendLibrary(&p, 'z')
	old := p.controls
	cmd := sendLibrary(&p, 'p')
	m, quit := p.Update(cmd())
	p = m.(panel)
	if quit != nil || s.Next != nil || p.controls != old || !p.muted || !strings.Contains(p.browser.status, "固定サイズ") {
		t.Fatal(p.browser.status)
	}
	sendLibrary(&p, 'u')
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
	for _, k := range "sjazz" {
		sendLibrary(&p, k)
	}
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil {
		t.Fatal("missing save")
	}
	m, _ := p.Update(cmd())
	q, err := config.LoadRig(filepath.Join(s.Dir, "jazz.json"))
	if err != nil || q.Name != "Jazz" || s.Next != nil {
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
