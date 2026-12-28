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
	"github.com/mopemope/fretty/internal/assetcredit"
	"github.com/mopemope/fretty/internal/library"
)

func detailScreen(t *testing.T, p panel) []string {
	t.Helper()
	rows := strings.Split(p.View().Content, "\n")
	if len(rows) > p.height {
		t.Fatalf("height %d", len(rows))
	}
	for i, row := range rows {
		rows[i] = withoutFrame(row)
		if ansi.StringWidth(row) > p.width || strings.ContainsAny(rows[i], "\r\t\x1b") {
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
	license := "Terms\n\x1b[31m" + strings.Repeat("日本語 ", 51) + "末尾"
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
	if !strings.Contains(p.View().Content, "a Info") {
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
	if p.quitting || !p.browser.visible || p.browser.details != nil || p.browser.cursor != 1 || p.browser.view().Query != "kind:nam" || !reflect.DeepEqual(before, s.Entries) {
		t.Fatal("changed selection/catalog")
	}
}

func TestLibraryDetailsLive(t *testing.T) {
	p, s := livePanel(t, true)
	sendLibrary(&p, 'd')
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'a')
	sendLibrary(&p, '5')
	if !strings.Contains(p.View().Content, "SHA256") || !strings.Contains(p.View().Content, "m Mute") {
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
	if !p.controls.Muted() || !strings.Contains(p.View().Content, "Muted") {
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
	if !strings.Contains(p.View().Content, "Unknown") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	p.browser.ids = nil
	sendLibrary(&p, 'a')
	if p.browser.details != nil || !strings.Contains(p.View().Content, "None") {
		t.Fatal("empty catalog")
	}
}

func TestLibraryDetailsResize(t *testing.T) {
	p, s := testLibrary(t)
	s.Entries[0].Source = strings.Repeat("Source", 100) + "END"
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
		if !strings.Contains(p.View().Content, "SourceSource") {
			t.Fatal("home")
		}
	}
	sendLibrary(&p, tea.KeyLeft)
	if !strings.Contains(p.View().Content, "2/9 Author") {
		t.Fatal(p.View().Content)
	}
	for range 7 {
		sendLibrary(&p, tea.KeyRight)
	}
	panelView(t, p, "9/9 Sample rate", "48000 Hz")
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

func TestLibraryDetailsRigStages(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	dir := t.TempDir()
	write := func(path string, data []byte) {
		t.Helper()
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := []byte("{}")
	hash := fmt.Sprintf("%X", sha256.Sum256(data))
	write("A/same.nam", data)
	write("B/same.nam", []byte("{} "))
	source := "https://example.invalid/" + strings.Repeat("abc/", 100) + "end"
	license := "条件\n\x1b[31m"
	rig, err := json.Marshal(map[string]any{
		"schema_version": 1, "name": "R", "input_db": 0, "output_db": -18,
		"blocks": []map[string]string{
			{"id": "l", "kind": "nam", "branch": "left", "file": "../A/same.nam", "author": "作者A", "source": source, "license": license, "sha256": hash},
			{"id": "r", "kind": "nam", "branch": "right", "file": "../B/same.nam", "author": "作者B", "sha256": hash},
			{"id": "cab", "kind": "ir", "branch": "post", "file": "missing.wav", "sha256": hash},
			{"id": "room", "kind": "ir", "branch": "post", "file": "room.wav"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	write("rigs/test.json", rig)
	s.Catalog, err = library.Scan(dir)
	if err != nil || len(s.Entries) != 3 {
		t.Fatal(err)
	}
	// No re-reading either the Rig or its assets on the interactive path.
	write("rigs/test.json", nil)
	write("A/same.nam", nil)
	p.browser = newBrowser(s, p.browser.original)
	for _, k := range "/kind:rig" {
		sendLibrary(&p, k)
	}
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, 'a')
	check := func(parts ...string) {
		t.Helper()
		screen := strings.Join(detailScreen(t, p), "\n")
		if strings.Contains(screen, dir) {
			t.Fatal(screen)
		}
		for _, part := range parts {
			if !strings.Contains(screen, part) {
				t.Fatalf("missing %q in %s", part, screen)
			}
		}
	}
	check("rigs/test.json", "[] Stage")
	sendLibrary(&p, ']')
	check("Stage 1/4 L NAM", "SHA OK", "../A/same.nam")
	sendLibrary(&p, '2')
	check("作者A")
	sendLibrary(&p, '3')
	check("https://example.invalid/")
	sendLibrary(&p, tea.KeyEnd)
	check("end")
	sendLibrary(&p, ']')
	check("Stage 2/4 R NAM", "SHA mismatch", "Source", "Unknown")
	sendLibrary(&p, '1')
	check("../B/same.nam")
	sendLibrary(&p, '2')
	check("作者B")
	sendLibrary(&p, '[')
	check("作者A")
	sendLibrary(&p, '4')
	check(strconv.Quote(license))
	sendLibrary(&p, '5')
	check("Saved SHA256", hash[:32]+"\n "+hash[32:])
	sendLibrary(&p, ']')
	check("SHA mismatch", hash[:32])
	sendLibrary(&p, ']')
	check("Stage 3/4 POST IR", "Missing", hash[32:])
	sendLibrary(&p, ']')
	check("Stage 4/4 POST IR", "No SHA", "Unknown")
	sendLibrary(&p, ']')
	check("Details 1/1 rig", fmt.Sprintf("%x", sha256.Sum256(rig))[:32])
	sendLibrary(&p, '[')
	check("Stage 4/4 POST IR")
	sendLibrary(&p, tea.KeyEsc)
	if p.browser.details != nil || p.browser.view().Query != "kind:rig" || len(p.browser.draft.Preset.Rig.Blocks) != 1 {
		t.Fatal("changed editor")
	}
}

func TestLibraryDetailsRigLive(t *testing.T) {
	p, s := livePanel(t, true)
	e := &s.Entries[0]
	e.Kind = "rig"
	e.Stages = []library.SavedStage{{Kind: "nam", Path: filepath.Join(s.Dir, "amp.nam")}}
	for _, k := range "a]" {
		if sendLibrary(&p, k) != nil {
			t.Fatal("unexpected command")
		}
	}
	if p.controls.Muted() || !strings.Contains(p.View().Content, "m Mute") || !strings.Contains(p.View().Content, "Stage 1/1") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'm')
	if !p.controls.Muted() || s.Next != nil || p.browser.details.page != 1 {
		t.Fatal("mute or stage")
	}
}

func TestLibraryDetailsRigPaths(t *testing.T) {
	dir := t.TempDir()
	hash := strings.Repeat("f", 64)
	asset := filepath.Join(dir, "amp.nam")
	rig := filepath.Join(dir, "rigs", "test.json")
	c := &library.Catalog{Dir: dir, Entries: []library.Entry{{Path: asset, Kind: "nam", Hash: hash}}}
	for _, tc := range []struct{ path, want, status string }{
		{asset, "../amp.nam", "SHA OK"},
		{filepath.Dir(rig) + "/../amp.nam", "../amp.nam", "SHA OK"},
		{asset + "/", "../amp.nam/", "Unchecked"},
		{asset + "/.", "../amp.nam/.", "Unchecked"},
		{dir + "/absent/../amp.nam", "../absent/../amp.nam", "Unchecked"},
		{filepath.Dir(rig) + "/../amp.nam/", "../amp.nam/", "Unchecked"},
		{filepath.Dir(rig) + "/../absent/../amp.nam", "../absent/../amp.nam", "Unchecked"},
	} {
		d := newEntryDetails(c, library.Entry{Kind: "rig", Path: rig, Stages: []library.SavedStage{{Kind: "nam", Path: tc.path, SHA256: hash}}})
		if got := d.pages[1]; got.fields[0].value != tc.want || !strings.Contains(got.heading, tc.status) {
			t.Fatal(got)
		}
		if sameStageFile(rig, tc.path, strings.ToUpper(hash), c.Entries[0]) != (tc.status == "SHA OK") {
			t.Errorf("inconsistent current file label for %q", tc.path)
		}
	}
	if sameStageFile(rig, asset, strings.Repeat("a", 64), c.Entries[0]) {
		t.Fatal("changed asset labeled as the current file")
	}
}

func TestCreditDetails(t *testing.T) {
	p, s := testLibrary(t)
	b := p.browser
	for state, want := range map[assetcredit.State]string{assetcredit.Verified: "Verified import", assetcredit.Missing: "Embedded", assetcredit.Invalid: "Credit could not be verified"} {
		e := library.Entry{Path: "test.nam", Kind: "nam", Author: "Test", CreditState: state}
		for _, d := range []*entryDetails{newEntryDetails(s.Catalog, e), packDetails(s.Catalog, e)} {
			b.details = d
			if lines := b.detailLines("Library", 36, 10); !strings.Contains(strings.Join(lines, "\n"), want) {
				t.Fatal(lines)
			}
		}
	}
}
