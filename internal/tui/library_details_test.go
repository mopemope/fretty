package tui

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
)

func detailScreen(t *testing.T, p panel) []string {
	t.Helper()
	rows := strings.Split(p.View().Content, "\n")
	if len(rows) > p.height {
		t.Fatalf("height %d", len(rows))
	}
	for _, row := range rows {
		if ansi.StringWidth(row) > p.width || strings.ContainsAny(row, "\r\t\x1b") {
			t.Fatalf("bad row %q", row)
		}
	}
	return rows
}

func TestLibraryDetailsSameName(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	dir := t.TempDir()
	var path, hash string
	source := "https://example.invalid/" + strings.Repeat("long-source/", 27) + "end"
	license := "利用条件\n\x1b[31m" + strings.Repeat("日本語 ", 51) + "末尾"
	for _, folder := range []string{"A", "B"} {
		path = filepath.Join(strings.Repeat("同じフォルダ", 12), folder, "same.nam")
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0700); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(map[string]any{"metadata": map[string]string{"name": "Clean", "modeled_by": "作者" + folder, "source": source, "license": license}})
		if err != nil {
			t.Fatal(err)
		}
		hash = fmt.Sprintf("%x", sha256.Sum256(data))
		if err := os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cat, err := library.Scan(dir)
	if err != nil || len(cat.Entries) != 2 {
		t.Fatal(err)
	}
	s.Catalog = cat
	p.browser = newBrowser(s, p.browser.original)
	before := append([]library.Entry(nil), s.Entries...)
	for _, key := range "/kind:nam" {
		sendLibrary(&p, key)
	}
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, tea.KeyDown)
	if !strings.Contains(p.View().Content, "a 詳細") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'a')
	for i, value := range []string{path, "作者B", source, license, hash} {
		if i != 0 {
			sendLibrary(&p, tea.KeyRight)
		}
		rows := detailScreen(t, p)
		if !strings.Contains(rows[1], "2/2 nam") || strings.Contains(p.View().Content, dir) {
			t.Fatal(rows)
		}
		// At 38x10 the value occupies rows 3..7 with one column of padding.
		got := ""
		for _, line := range rows[3:8] {
			got += strings.TrimPrefix(line, " ")
		}
		for range 32 {
			old := p.browser.details.top
			sendLibrary(&p, tea.KeyDown)
			rows = detailScreen(t, p)
			if old == p.browser.details.top {
				break
			}
			got += strings.TrimPrefix(rows[7], " ")
		}
		want := strconv.Quote(value)
		if i == 4 {
			want = value
		}
		if got != want {
			t.Fatalf("field %d: %q want %q", i, got, want)
		}
	}
	sendLibrary(&p, tea.KeyEsc)
	if p.quitting || !p.browser.visible || p.browser.details != nil || p.browser.cursor != 1 || p.browser.query != "kind:nam" || !reflect.DeepEqual(before, s.Entries) {
		t.Fatal("changed selection/catalog")
	}
}

func TestLibraryDetailsLive(t *testing.T) {
	p, s := livePanel(t, true)
	sendLibrary(&p, 'd')
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'a')
	sendLibrary(&p, '5')
	if !strings.Contains(p.View().Content, "SHA256") || !strings.Contains(p.View().Content, "m 消音") {
		t.Fatal(p.View().Content)
	}
	for _, key := range []rune{'d', 'f', 'u', 'p', 'v', 'x', '+', tea.KeyEnter} {
		if cmd := sendLibrary(&p, key); cmd != nil {
			t.Fatal("unexpected command")
		}
	}
	if p.controls.Muted() || s.Next != nil || s.Entries[0].Favorite || len(p.browser.draft.Preset.Rig.Blocks) != 1 {
		t.Fatal("changed playback or draft")
	}
	sendLibrary(&p, 'm')
	if !p.controls.Muted() || !strings.Contains(p.View().Content, "MUTED") {
		t.Fatal("mute")
	}
	sendLibrary(&p, 'a')
	p.browser.draft.Undo(true)
	if len(p.browser.draft.Preset.Rig.Blocks) != 2 {
		t.Fatal("lost redo")
	}
}

func TestLibraryDetailsMissing(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	s.Entries[0].License = ""
	sendLibrary(&p, 'a')
	sendLibrary(&p, '4')
	if !strings.Contains(p.View().Content, "不明") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	p.browser.ids = nil
	sendLibrary(&p, 'a')
	if p.browser.details != nil || !strings.Contains(p.View().Content, "候補なし") {
		t.Fatal("empty catalog")
	}
}

func TestLibraryDetailsResize(t *testing.T) {
	p, s := testLibrary(t)
	s.Entries[0].Source = strings.Repeat("配布元", 100) + "END"
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'a')
	sendLibrary(&p, '3')
	sendLibrary(&p, tea.KeyPgDown)
	if p.browser.details.top != 5 {
		t.Fatal("page down")
	}
	sendLibrary(&p, tea.KeyPgUp)
	if p.browser.details.top != 0 {
		t.Fatal("page up")
	}
	sendLibrary(&p, tea.KeyEnd)
	if !strings.Contains(strings.Join(detailScreen(t, p), ""), "END") {
		t.Fatal("end")
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 38, Height: 10}} {
		m, _ := p.Update(size)
		p = m.(panel)
		detailScreen(t, p)
		sendLibrary(&p, tea.KeyHome)
		if !strings.Contains(p.View().Content, "配布元配布元") {
			t.Fatal("home")
		}
	}
	sendLibrary(&p, tea.KeyLeft)
	if !strings.Contains(p.View().Content, "2/5 作者") {
		t.Fatal(p.View().Content)
	}
	if cmd := sendLibrary(&p, 'q'); cmd == nil || !p.quitting {
		t.Fatal("quit")
	}
}

func TestLibraryDetailsGraphemeWidth(t *testing.T) {
	p, s := testLibrary(t)
	s.Entries[0].License = strings.Repeat("1️⃣", 40)
	s.Entries[0].Name = s.Entries[0].License
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'a')
	sendLibrary(&p, '4')
	detailScreen(t, p)
	if got := strings.Join(p.browser.details.rows, ""); got != strconv.Quote(s.Entries[0].License) {
		t.Fatal("lost characters", got)
	}
}

func TestLibraryDetailsEscapeRepeat(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	p.browser.visible = true
	sendLibrary(&p, 'a')
	sendLibrary(&p, tea.KeyEsc)
	m, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEsc, IsRepeat: true})
	if cmd != nil || m.(panel).quitting {
		t.Fatal("holding Esc closed the offline editor")
	}
	if sendLibrary(&p, tea.KeyEsc) == nil || !p.quitting {
		t.Fatal("a new Esc should exit")
	}
}
