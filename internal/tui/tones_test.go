package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

func TestTonesTabsAndSearch(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Clean.nam"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{38, 10}, {38, 11}, {80, 24}} {
		p := ampPanel(root)
		p.width, p.height = size[0], size[1]
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		panelView(t, p, "[My Tones]", "Get NAM", "Edit Rig", "Loaded: Dry", "Muted", "› Clean.nam", "Enter Load muted", "Esc Back")
		if p.width == 80 {
			panelView(t, p, "Selected", "SHA256", " │ ")
		}
		sendLibrary(&p, tea.KeyTab)
		sendLibrary(&p, tea.KeyTab)
		panelView(t, p, "[Get NAM]", "tone3000.com", "Open local .nam")
		sendLibrary(&p, tea.KeyTab)
		sendLibrary(&p, tea.KeyEnter)
		panelView(t, p, "[Edit Rig]", "No Rig Library", "fretty tui --library")
		if p.browser != nil {
			t.Fatal("attached Library")
		}
		sendLibrary(&p, tea.KeyTab)
		for _, k := range "/none" {
			sendLibrary(&p, k)
		}
		for range 2 {
			if sendLibrary(&p, tea.KeyEnter) != nil {
				t.Fatal("loaded an empty search")
			}
		}
		panelView(t, p, "No matches", "Open local .nam…", "Use dry input")
		sendLibrary(&p, '/')
		for range 4 {
			sendLibrary(&p, tea.KeyBackspace)
		}
		for _, k := range []rune{'c', 'e', tea.KeyLeft, 'l'} {
			sendLibrary(&p, k)
		}
		if sendLibrary(&p, tea.KeyEnter) != nil || p.chooser.query != "cle" || p.chooser.selected.hash == "" {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyEsc)
		if p.chooser != nil || p.quitting || p.amp.Next != nil {
			t.Fatal("leaked child key")
		}
	}
}

func TestTonesPermissionDenied(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(root, 0700)
	if _, err := os.ReadDir(root); !os.IsPermission(err) {
		t.Skip("test process can read mode 000 directories")
	}
	p := ampPanel(root)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	panelView(t, p, "model_dir unavailable", "Open local .nam…", "Use dry input", "Esc Back")
}

func TestTonesSinglePreparationAndLateSave(t *testing.T) {
	p := ampPanel("")
	calls := 0
	p.amp.Prepare = func(config.Preset, string) (*dsp.Mono, error) { calls++; return &dsp.Mono{}, nil }
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyDown)
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil || sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("duplicate preparation")
	}
	p.recorder = &testRecorder{recording.Status{Saving: true}}
	deliverAmp(t, &p, cmd)
	if calls != 1 || p.amp.Next != nil || p.quitting || !p.muted {
		t.Fatal("saved over a pending take")
	}
	panelView(t, p, "Stop recording and wait for save")
}

func TestRigTonesChooseStage(t *testing.T) {
	p, s := testLibrary(t)
	original := p.rig
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyF1)
	sendLibrary(&p, tea.KeyUp)
	panelView(t, p, "› Tones")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "Live", "sample.nam", "Enter Choose stage")
	if sendLibrary(&p, tea.KeyEnter) != nil || p.browser.pack == nil || s.Next != nil || p.rig != original || !p.muted {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Folder Variants", "Target 1 amp", "sample.nam", "/ Search")
	for _, k := range "/missing" {
		sendLibrary(&p, k)
	}
	if sendLibrary(&p, tea.KeyEnter) != nil || sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("search triggered preview")
	}
	panelView(t, p, "No matches")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyEsc)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, tea.KeyEnter)
	if !p.browser.visible || p.browser.pack != nil || p.chooser != nil || p.rig != original || s.Next != nil {
		t.Fatal(p.View().Content)
	}
}

func TestRigTonesRejectChangedSnapshot(t *testing.T) {
	p, s := testLibrary(t)
	if err := os.WriteFile(s.Entries[0].Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'u')
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	if sendLibrary(&p, tea.KeyEnter) != nil || p.muted || p.browser.visible || s.Next != nil {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Refresh Library first", "Live")
}

func TestTonesDisabled(t *testing.T) {
	p := ampPanel("")
	p.amp.Disabled = "Diagnostics"
	if sendLibrary(&p, 'o') != nil || sendLibrary(&p, tea.KeyF5) != nil || sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("scanned or loaded in fixed session")
	}
	panelView(t, p, "Switching unavailable", "Diagnostics", "Esc Back")
}

func TestTonesLiveSearch(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"Bright.nam", "Clean A.nam", "Clean B.nam", "Clean C.nam", "Clean D.nam", "Clean E.nam", "深夜 Clean.nam"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range [][2]int{{38, 10}, {80, 24}} {
		p := ampPanel(root)
		p.width, p.height = size[0], size[1]
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		sendLibrary(&p, '/')
		panelView(t, p, "Search 7/7", "Bright.nam", "Enter Apply filter", "Esc Cancel")
		for _, k := range "clean" {
			sendLibrary(&p, k)
		}
		view := panelView(t, p, "Search 6/7", "› Clean A.nam", "Ctrl+U Clear")
		if strings.Contains(view, "Bright.nam") || strings.Contains(view, "Use dry input") {
			t.Fatal(view)
		}
		sendLibrary(&p, tea.KeyPgDown)
		if p.width == 38 {
			panelView(t, p, "› Clean E.nam")
		}
		sendLibrary(&p, tea.KeyPgUp)
		sendLibrary(&p, tea.KeyDown)
		panelView(t, p, "› Clean B.nam")
		if sendLibrary(&p, tea.KeyEnter) != nil || p.amp.Next != nil {
			t.Fatal("search loaded a tone")
		}
		panelView(t, p, "Search 6/7", "› Clean B.nam", "Enter Load muted")
		sendLibrary(&p, '/')
		applyPackMessage(&p, tea.PasteMsg{Content: "  深夜"})
		panelView(t, p, "Search 1/7", "› 深夜 Clean.nam")
		sendLibrary(&p, 'q')
		panelView(t, p, "Search 0/7", "No matches")
		sendLibrary(&p, tea.KeyBackspace)
		panelView(t, p, "Search 1/7", "› 深夜 Clean.nam")
		sendLibrary(&p, tea.KeyLeft)
		applyPackMessage(&p, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		panelView(t, p, "Search 7/7", "› Bright.nam")
		sendLibrary(&p, tea.KeyEsc)
		panelView(t, p, "Search 6/7", "clean", "› Clean B.nam", "Enter Load muted")
	}
}

func TestTonesSearchMetadata(t *testing.T) {
	c := &chooser{}
	c.selectSaved(library.Entry{Path: "Studio/01.nam", Hash: "saved", Author: "春", Make: "Acme", Model: "Bright"})
	c.editing, c.text = "Search", "BRIGHT 春 studio acme"
	c.filter()
	if c.matches != 1 || c.selected.hash != "saved" {
		t.Fatal(c.visible)
	}
	c.text += " missing"
	c.filter()
	if c.matches != 0 || c.selected.path != "" {
		t.Fatal(c.visible)
	}
}

func TestToneExclusions(t *testing.T) {
	c := &chooser{editing: "Search"}
	for _, e := range []library.Entry{
		{Path: "Studio/Twin.nam", Author: "春"},
		{Path: "Live/Twin.nam", Model: "Bright"},
		{Path: "Studio/!Demo.nam"},
	} {
		c.entries = append(c.entries, newSearchableNAM(e))
	}
	for _, tc := range []struct {
		query string
		count int
		first string
	}{
		{"twin !BRIGHT !demo", 1, "Studio/Twin.nam"},
		{"!春 !studio", 1, "Live/Twin.nam"},
		{"!live", 2, "Studio/Twin.nam"},
		{"!", 1, "Studio/!Demo.nam"},
		{"!!demo", 1, "Studio/!Demo.nam"},
		{"twin !twin", 0, ""},
	} {
		c.text = tc.query
		c.filter()
		if c.matches != tc.count || c.matches > 0 && c.visible[0].path != tc.first {
			t.Errorf("%q: %v", tc.query, c.visible)
		}
	}
}

func TestToneVariantLabels(t *testing.T) {
	dir := t.TempDir()
	stem := strings.Repeat("春のライブ用アンプ", 4)
	for _, name := range []string{"Clean.nam", "Drive.nam"} {
		if err := os.WriteFile(filepath.Join(dir, stem+name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := ampPanel(dir)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	for _, w := range []int{38, 80} {
		p.width = w
		panelView(t, p, "Clean.nam", "Drive.nam", "#1", "#2")
	}
	sendLibrary(&p, '/')
	for _, k := range "drive" {
		sendLibrary(&p, k)
	}
	panelView(t, p, "#2", "Drive.nam")
	if !strings.HasSuffix(p.chooser.selected.path, "Drive.nam") {
		t.Fatal(p.chooser.selected)
	}
}

func TestDuplicateToneLabels(t *testing.T) {
	dir := t.TempDir()
	for _, root := range []string{"a", "b"} {
		folder := filepath.Join(dir, root, "shared")
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "Twin.nam"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := ampPanel(dir)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	p.width = 38
	panelView(t, p, "#1 Twin.nam", "#2 Twin.nam")
}

func TestSearchScanAndPaging(t *testing.T) {
	dir := t.TempDir()
	for _, letter := range "abcdefghij" {
		if err := os.WriteFile(filepath.Join(dir, string(letter)+".nam"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"clip", "recording", "pedal", "search", "both"} {
		p := ampPanel(dir)
		cmd := sendLibrary(&p, 'o')
		sendLibrary(&p, '/')
		sendLibrary(&p, 'b')
		deliverAmp(t, &p, cmd)
		sendLibrary(&p, tea.KeyEsc)
		c := p.chooser
		if c.selected != c.visible[0] {
			t.Fatal("initial selection lost")
		}
		switch mode {
		case "clip":
			p.held.Output = 1
		case "pedal":
			c.stage = pedalStage
		case "recording":
			p.recorder = &testRecorder{}
			p.take.Active = true
		case "search", "both":
			p.held.Output = 1
			if mode == "both" {
				p.take.Err = os.ErrPermission
			}
			sendLibrary(&p, '/')
		}
		shown := strings.Count(p.View().Content, ".nam")
		if shown < 2 || shown > 4 {
			t.Fatal(mode, p.View().Content)
		}
		sendLibrary(&p, tea.KeyPgDown)
		if c.selected != c.visible[shown] {
			t.Fatal(mode, shown, c.selected)
		}
		sendLibrary(&p, tea.KeyPgUp)
		if c.selected != c.visible[0] {
			t.Fatal(mode, c.selected)
		}
	}
}

func TestLibrarySearchPaste(t *testing.T) {
	for _, key := range []rune{'?', tea.KeyF6} {
		p, _ := testLibrary(t)
		for _, k := range []rune{'i', key, '/'} {
			sendLibrary(&p, k)
		}
		for _, text := range []string{"q\n", strings.Repeat("x", library.QueryInputLimit+1), "mix"} {
			applyPackMessage(&p, tea.PasteMsg{Content: text})
		}
		if key == '?' {
			if s := p.browser.helpSearch; s == nil || s.query != "mix" {
				t.Fatal(s)
			}
		} else if v := p.browser.pack; v == nil || v.text != "mix" || !v.editing {
			t.Fatal(v)
		}
		if !p.muted || p.quitting {
			t.Fatal("paste executed")
		}
	}
}

func TestRetryManualPath(t *testing.T) {
	p := ampPanel(t.TempDir())
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyEnter)
	path := filepath.Join(t.TempDir(), strings.Repeat("日本語", 5), "missing.nam")
	applyPackMessage(&p, tea.PasteMsg{Content: path})
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "File not found", "missing.nam")
	if p.chooser.text != path || !p.muted || p.amp.Next != nil {
		t.Fatal("lost retry")
	}
	sendLibrary(&p, tea.KeyBackspace)
	if p.chooser.text != path[:len(path)-1] || p.chooser.pathHint != "" {
		t.Fatal("cannot correct path")
	}
	sendLibrary(&p, tea.KeyEsc)
	if p.chooser.text != "" || p.chooser.editing != "" {
		t.Fatal("path retained")
	}
}

func TestTonesRateBeforeLoad(t *testing.T) {
	for _, tc := range []struct{ data, want string }{
		{`{"sample_rate":44100}`, "44100 Hz · need 48000 Hz"},
		{`{"sample_rate":48000}`, "48k"},
		{`{"sample_rate":null}`, "Rate unknown"},
		{`{"sample_rate":"48000"}`, "Rate unknown"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "test.nam"), []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		p := ampPanel(dir)
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		panelView(t, p, tc.want, "test.nam")
		if p.amp.Next != nil || p.chooser.loading {
			t.Fatal("started load")
		}
	}
}
