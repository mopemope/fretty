package tui

import (
	"fmt"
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

func TestLibraryPanes(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	write := func(file, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(`{"metadata":{"name":"`+name+`","modeled_by":"作者\n","license":"CC","source":"site"}}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.nam", "Clean")
	write("b.nam", "歪み")
	p := openOfflineLibrary(t, dir)
	preview := func() string {
		t.Helper()
		var right []string
		lines := strings.Split(p.View().Content, "\n")
		if len(lines) > p.height {
			t.Fatal(lines)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > p.width {
				t.Fatal(line)
			}
			if _, value, ok := strings.Cut(line, " │ "); ok {
				right = append(right, value)
			}
		}
		return strings.Join(right, "\n")
	}
	for _, size := range [][2]int{{74, 10}, {80, 24}, {160, 40}} {
		p.width, p.height = size[0], size[1]
		got := preview()
		for _, want := range []string{"Clean", "a.nam", "Author", "CC", "site", "SHA256"} {
			if !strings.Contains(got, want) {
				t.Fatal(got)
			}
		}
	}
	sendLibrary(&p, tea.KeyDown)
	if got := preview(); !strings.Contains(got, "歪み") || strings.Contains(got, "Clean") {
		t.Fatal(got)
	}
	write("b.nam", "Updated")
	if strings.Contains(preview(), "Updated") {
		t.Fatal("reread on render")
	}
	rescanLibrary(t, &p)
	if !strings.Contains(preview(), "Updated") {
		t.Fatal(preview())
	}
	sendLibrary(&p, 'g')
	if !strings.Contains(preview(), "No selection") {
		t.Fatal(preview())
	}
	sendLibrary(&p, 'g')
	sendLibrary(&p, 'a')
	if preview() != "" {
		t.Fatal("modal should have full width")
	}
	sendLibrary(&p, tea.KeyEsc)
	p.width = 73
	if preview() != "" {
		t.Fatal("narrow layout")
	}
	p.width = 80
	if !strings.Contains(preview(), "Updated") {
		t.Fatal(preview())
	}
}

func TestLibraryReferenceWarnings(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.toml", "schema_version=1\nname='clean'\ninput_db=0\noutput_db=-12\nmodel_file='sample.nam'")
	p := openOfflineLibrary(t, dir)
	p.width, p.height = 74, 10
	for range 3 {
		sendLibrary(&p, tea.KeyTab)
	}
	if !strings.Contains(p.View().Content, "! Stage 1 NAM Missing") {
		t.Fatal(p.View().Content)
	}
	write("sample.nam", "{}")
	if !strings.Contains(p.View().Content, "Missing") {
		t.Fatal("changed before F5")
	}
	rescanLibrary(t, &p)
	if strings.Contains(p.View().Content, "Missing") {
		t.Fatal(p.View().Content)
	}
	b := p.browser
	e := b.entry()
	e.Kind = "rig"
	e.Stages[0].SHA256 = strings.Repeat("a", 64)
	stage := e.Stages[0]
	stage.Path = filepath.Join(dir, "gone.wav")
	stage.Kind = "ir"
	e.Stages = append(e.Stages, stage)
	got := strings.Join(b.filePreview(e, 8), "\n")
	if !strings.Contains(got, "Stage 1 NAM SHA256 mismatch") || !strings.Contains(got, "1 more  a Details") || !strings.Contains(b.referenceWarnings(e)[1], "Stage 2 IR Missing") {
		t.Fatal(got)
	}
}

func TestLibraryDraftRows(t *testing.T) {
	p, s := testLibrary(t)
	b := p.browser
	b.visible = true
	long := strings.Repeat("長い和名", 25)
	blocks := []dsp.Block{
		{Kind: "nam", Role: "pedal", File: "one.nam"},
		{Kind: "nam", Role: "preamp", File: "two.nam"},
		{Kind: "nam", Branch: "left", Role: "amp_head", File: "three.nam"},
		{Kind: "ir", Branch: "left", Role: "cab", Bypass: true, File: long + ".wav"},
		{Kind: "nam", Branch: "right", Role: "amp_head", File: "five.nam"},
		{Kind: "ir", Branch: "right", Role: "cab", File: "six.wav"},
		{Kind: "nam", Branch: "post", Role: "eq", File: "seven.nam"},
		{Kind: "ir", Branch: "post", Role: "room", File: "eight.wav"},
	}
	for _, size := range [][2]int{{38, 10}, {73, 24}, {74, 10}, {74, 24}, {80, 24}} {
		p.width, p.height = size[0], size[1]
		b.draft.Preset.Rig = &dsp.Rig{}
		b.draft.Index = 0
		checkLibraryView(t, p, "↑↓ Selected", "←→ Unsaved draft", "Empty", "Enter Add to draft", "Unsaved draft")
		b.draft.Preset.Rig.Blocks = blocks[:1]
		checkLibraryView(t, p, "› 1/1 All NAM pedal ON", "one.nam", "Enter Replace stage")
		b.draft.Preset.Rig.Blocks = blocks
		b.draft.Index = 3
		view := checkLibraryView(t, p, "3/8 L NAM amp_head", "› 4/8 L IR cab BYP", "長い和名", "5/8 R NAM amp_head", "Unsaved draft")
		if p.width >= 74 && p.height == 24 {
			for _, name := range []string{"one.nam", "two.", "three.", "長い和名", "five.", "six.wav", "7/8 POST NAM eq", "8/8 POST IR room"} {
				_, tail, ok := strings.Cut(view, name)
				if !ok {
					t.Fatalf("missing or unordered %s\n%s", name, p.View().Content)
				}
				view = tail
			}
		} else {
			checkLibraryView(t, p, "…↑2", "…↓3")
			if strings.Contains(view, "one.nam") || strings.Contains(view, "eight.wav") {
				t.Fatal(view)
			}
			b.draft.Index = 7
			checkLibraryView(t, p, "…↑6", "7/8 POST", "› 8/8 POST")
		}
	}
	p.muted = false
	b.draft.Index = 4
	blocks[4].Role = "amp_cab"
	s.Entries[0] = library.Entry{
		Kind: "rig", Path: filepath.Join(s.Dir, "candidate.json"),
		Stages: []library.SavedStage{{Kind: "nam", Path: filepath.Join(s.Dir, "missing.nam")}},
	}
	b.filter()
	for _, size := range [][2]int{{38, 10}, {74, 10}, {80, 24}} {
		p.width, p.height = size[0], size[1]
		checkLibraryView(t, p, "Live m Mute", "Unsaved draft", "Warn: amp_cab + cab IR 5→6 R", "! Stage 1 NAM Missing", "Enter Load stages into draft")
	}
}

func TestLibraryNoCandidateActions(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'g')
	for _, size := range [][2]int{{38, 10}, {74, 10}, {80, 24}} {
		p.width, p.height = size[0], size[1]
		view := checkLibraryView(t, p, "None", "g clear ★", "Tab Next tab", "Esc Back", "› 1/1")
		if strings.Contains(view, "Replace stage") || strings.Contains(view, "+ Add stage") {
			t.Fatal(view)
		}
	}
	sendLibrary(&p, 'g')
	checkLibraryView(t, p, "Enter Replace stage in draft", "+ Add")
	empty := openOfflineLibrary(t, t.TempDir())
	empty.width, empty.height = 38, 10
	if view := checkLibraryView(t, empty, "No usable NAM files", "Empty", "Tab Next tab"); strings.Contains(view, "+ Add stage") {
		t.Fatal(view)
	}
}

func TestLibraryRouteAndPriority(t *testing.T) {
	p, s := livePanel(t, true)
	b := p.browser
	old := p.controls
	b.original.Name = "現行\n音色"
	b.draft.Preset.Name = strings.Repeat("下書き🎸", 60)
	for _, key := range []rune{tea.KeyDown, tea.KeyUp, tea.KeyEnter} {
		sendLibrary(&p, key)
		checkLibraryView(t, p, `Playing "現行\n音色"`, "下書き", "v Preview", "p Apply", "Esc Back")
	}
	rescanLibrary(t, &p)
	checkLibraryView(t, p, `Playing "現行\n音色"`)
	if p.controls != old || p.muted || old.Muted() || s.Next != nil {
		t.Fatal("route changed")
	}
	b.draft.Preset.Rig.Blocks = nil
	for range 4 {
		b.draft.Preset.Rig.Blocks = append(b.draft.Preset.Rig.Blocks, dsp.Block{Kind: "nam", Role: "amp_cab"}, dsp.Block{Kind: "ir", Role: "cab"})
	}
	b.draft.Index = 4
	s.Entries[0] = library.Entry{Kind: "rig", Name: "candidate", Path: filepath.Join(s.Dir, "a.json"), Stages: []library.SavedStage{{Kind: "nam", Path: "/missing.nam"}, {Kind: "ir", Path: "/missing.wav"}}}
	b.filter()
	for _, size := range [][2]int{{38, 10}, {73, 10}, {74, 10}, {74, 24}, {160, 32}} {
		p.width, p.height = size[0], size[1]
		checkLibraryView(t, p, "Selected", "Unsaved draft", "› 5/8", "Playing", "m Mute", "Warn: amp_cab", " +3", "Stage 1 NAM Missing", "Info", "?", "Enter Load stages into draft", "v Preview", "p Apply", "Esc Back")
		sendLibrary(&p, 'g')
		view := checkLibraryView(t, p, "None", "g clear ★", "› 5/8", "Playing", "Esc Back")
		if strings.Contains(view, "Load stages into draft") {
			t.Fatal(view)
		}
		sendLibrary(&p, 'g')
	}
	sendLibrary(&p, 'm')
	checkLibraryView(t, p, "Muted")
	s.Offline = true
	if view := checkLibraryView(t, p, "Offline"); strings.Contains(view, "Preview") || strings.Contains(view, "Apply") {
		t.Fatal(view)
	}
}

func TestLibraryRouteHandoff(t *testing.T) {
	p, _ := livePanel(t, true)
	p.browser.draft.Preset.Name = "準備先"
	checkPreparing := func() {
		t.Helper()
		view := checkLibraryView(t, p)
		if strings.Contains(view, "Playing") || strings.Contains(view, " done") ||
			(!strings.Contains(view, "preparing") && !strings.Contains(view, "Switching")) {
			t.Fatal(view)
		}
	}
	cmd := sendLibrary(&p, 'v')
	checkPreparing()
	m, _ := p.Update(cmd())
	if view := checkLibraryView(t, m.(panel), "Switching"); strings.Contains(view, "Playing") {
		t.Fatal(view)
	}
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	checkLibraryView(t, p, "y Keep / n Revert")
	cmd = sendLibrary(&p, 'n')
	checkPreparing()
	sendLibrary(&p, tea.KeyEsc)
	m, _ = p.Update(cmd())
	checkLibraryView(t, m.(panel), "y Keep / n Revert", "Switch canceled")
}

func TestLibraryAssetLabels(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	first, second := "a\n.nam", "b.nam"
	for _, file := range []string{first, second} {
		data := `{"metadata":{"name":"音🎸\u001b\n` + strings.Repeat("長い名前🎸", 30) + `","gear_type":"amp"} }`
		if file == second {
			data = strings.Replace(data, `"amp"`, `"amp","gear_make":"社\t名","gear_model":"JCM800\n","modeled_by":"Aya"`, 1)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, dir)
	b := p.browser
	check := func(file, label string) {
		t.Helper()
		if b.entry().Path != filepath.Join(dir, file) {
			t.Fatal(b.entry())
		}
		for _, size := range [][2]int{{38, 10}, {73, 18}, {74, 18}, {160, 24}} {
			p.width, p.height = size[0], size[1]
			view := checkLibraryView(t, p, "Selected "+label)
			view = withoutFrame(view)
			_, body, _ := strings.Cut(view, "Selected")
			if strings.Contains(view, dir) || strings.ContainsAny(body, "\x1b\t") {
				t.Fatal(view)
			}
			if p.height > 10 {
				found := false
				for _, line := range strings.Split(view, "\n") {
					left, _, _ := strings.Cut(line, " │ ")
					if strings.HasPrefix(strings.TrimSpace(left), "›") && strings.Contains(left, label) {
						found = true
						if p.width == 160 && file == second && !strings.Contains(left, `JCM800\n`) {
							t.Fatal(left)
						}
					}
				}
				if !found {
					t.Fatal(view)
				}
			}
		}
		p.width, p.height = 38, 10
	}
	check(first, `[a\n.nam]`)
	sendLibrary(&p, 'a')
	sendLibrary(&p, '7')
	checkLibraryView(t, p, "Model", "Unknown")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyPgDown)
	check(second, "[b.nam]")
	sendLibrary(&p, tea.KeyEnter)
	if blocks := b.draft.Preset.Rig.Blocks; len(blocks) != 1 || blocks[0].File != filepath.Join(dir, second) {
		t.Fatal(blocks)
	}
	sendLibrary(&p, 'o')
	if b.cursor != 0 {
		t.Fatal(b.cursor)
	}
	check(second, "[b.nam]")
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'g')
	check(second, "[b.nam]")
	sendLibrary(&p, 'g')
	for _, key := range "/model:jcm800 author:aya" {
		sendLibrary(&p, key)
	}
	sendLibrary(&p, tea.KeyEnter)
	if len(b.ids) != 1 {
		t.Fatal(b.ids)
	}
	check(second, "[b.nam]")
	sendLibrary(&p, 'a')
	sendLibrary(&p, '6')
	checkLibraryView(t, p, "Make", `社\t名`, `音🎸\x1b\n`)
	sendLibrary(&p, tea.KeyRight)
	checkLibraryView(t, p, "Model", `JCM800\n`)
	sendLibrary(&p, tea.KeyEsc)
	p.width, p.height = 160, 24
	checkLibraryView(t, p, "Model", "Make", "SHA256", "Source", "Terms")
	if err := os.WriteFile(filepath.Join(dir, first), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	check(second, "[b.nam]")
	rescanLibrary(t, &p)
	if strings.Contains(p.View().Content, "[b.nam]") || b.entry().Path != filepath.Join(dir, second) {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryLabelRoots(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, dir := range []string{a, b} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "same.nam"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := library.ScanConfig(config.Config{RigDir: b, AssetDirs: config.AssetDirs{ModelDir: a}})
	if err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, root)
	p.browser = newBrowser(&library.Session{Catalog: c, Offline: true}, p.browser.original)
	for i, dir := range []string{a, b} {
		if p.browser.entry().Path != filepath.Join(dir, "same.nam") || c.RelativePath(p.browser.entry().Path) != "same.nam" {
			t.Fatal(p.browser.entry())
		}
		label := []string{"[#1]", "[#2]"}[i]
		for _, size := range [][2]int{{38, 10}, {73, 18}, {74, 18}, {160, 24}} {
			p.width, p.height = size[0], size[1]
			view := checkLibraryView(t, p, "Selected "+label)
			if strings.Contains(view, root) {
				t.Fatal(view)
			}
			if p.height > 10 {
				checkLibraryView(t, p, "[#1]", "[#2]")
			}
		}
		sendLibrary(&p, tea.KeyDown)
	}

	// Moving a candidate to the top of RECENT must not retarget the draft.
	p.width, p.height = 38, 10
	sendLibrary(&p, 'o')
	for i, dir := range []string{b, a} {
		sendLibrary(&p, '+')
		br := p.browser
		blocks := br.draft.Preset.Rig.Blocks
		if br.cursor != 0 || br.entry().Path != filepath.Join(dir, "same.nam") ||
			len(blocks) != i+1 || br.draft.Index != i || blocks[i].File != br.entry().Path {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyPgDown)
	}
	sendLibrary(&p, tea.KeyLeft)
	checkLibraryView(t, p, "Selected [#2]", "› 1/2")
	sendLibrary(&p, tea.KeyRight)
	checkLibraryView(t, p, "Selected [#2]", "› 2/2")
	if p.browser.entry().Path != filepath.Join(b, "same.nam") {
		t.Fatal(p.browser.entry())
	}
}

func TestAssetLabelsOnlyForCollisions(t *testing.T) {
	c := &library.Catalog{Dir: "/root", Entries: []library.Entry{
		{Kind: "ir", Path: "/root/live/x.wav", Name: "x"},
		{Kind: "ir", Path: "/root/studio/x.wav", Name: "x"},
		{Kind: "nam", Path: "/root/x.nam", Name: "x"},
		{Kind: "nam", Path: "/root/y.nam", Name: "x", Gear: "amp"},
		{Kind: "rig", Path: "/root/one.json", Name: "x"},
		{Kind: "rig", Path: "/root/two.json", Name: "x"},
	}}
	got := assetLabels(c)
	if len(got) != 2 || got[c.Entries[0].Path] != "[live] " || got[c.Entries[1].Path] != "[studio] " {
		t.Fatal(got)
	}
}

func TestLibraryFullCatalogSelection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := openOfflineLibrary(t, t.TempDir())
	s := p.browser.session
	c := &library.Catalog{Dir: s.Dir}
	for i := range library.MaxEntries {
		file := fmt.Sprintf("%08d.nam", i)
		c.Entries = append(c.Entries, library.Entry{Kind: "nam", Name: "Clean", Path: filepath.Join(s.Dir, file), Favorite: true})
	}
	s.Catalog = c
	p.browser = newBrowser(s, p.browser.original)
	sendLibrary(&p, tea.KeyEnd)
	for _, width := range []int{38, 73, 74, 160} {
		p.width, p.height = width, 10
		view := checkLibraryView(t, p, "Selected")
		_, rest, _ := strings.Cut(view, "Selected")
		line, _, _ := strings.Cut(rest, "\n")
		left, _, _ := strings.Cut(line, " │ ")
		for _, want := range []string{"[00004095.nam]", "4096/4096", "★"} {
			if !strings.Contains(left, want) {
				t.Fatal(view)
			}
		}
	}
}

func TestLibraryPlayingAndDraftSameName(t *testing.T) {
	p, s := testLibrary(t)
	p.width, p.height = 80, 24
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'g')
	if !p.browser.visible {
		sendLibrary(&p, 'i')
	}
	sendLibrary(&p, 'd')
	checkLibraryView(t, p, "Playing \"original\"", "Unsaved draft", "Selected", "Enter Replace stage in draft")
	sendLibrary(&p, 'u')
	if p.browser.unsaved() {
		t.Fatal("undo")
	}
	s.Offline = true
	for _, k := range "snew.toml" {
		sendLibrary(&p, k)
	}
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil {
		t.Fatal(p.View().Content)
	}
	m, _ := p.Update(cmd())
	checkLibraryView(t, m.(panel), "Saved new.toml")
}

func TestLibraryKeyRows(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	for _, s.Offline = range []bool{false, true} {
		for _, size := range [][2]int{{38, 10}, {74, 10}, {80, 24}, {140, 35}} {
			p.width, p.height = size[0], size[1]
			view := checkLibraryView(t, p, "Enter Replace stage in draft", "+ Add", "n Role", "z Size", "s Save As")
			for _, line := range strings.Split(view, "\n") {
				left, _, _ := strings.Cut(line, " │ ")
				if strings.Contains(left, "n Role") && strings.Contains(left, "…") {
					t.Fatal(view)
				}
			}
			if strings.Contains(view, "c Mix") || strings.Contains(view, "v Preview") == s.Offline || strings.Contains(view, "p Apply") == s.Offline {
				t.Fatal(view)
			}
			if p.height >= 24 {
				checkLibraryView(t, p, "w Branch", "? / role")
			}
		}
	}
	sendLibrary(&p, 's')
	if p.browser.prompt != "Save As" {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, '?')
	for _, k := range "/role" {
		sendLibrary(&p, k)
	}
	checkLibraryView(t, p, "NAM role")
}

func TestLibraryUnavailableKeys(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	p.width, p.height = 80, 24
	b := p.browser
	b.reselect = true
	if v := checkLibraryView(t, p, "↑↓ to select"); strings.Contains(v, "Enter Replace") || strings.Contains(v, "+ Add") {
		t.Fatal(v)
	}
	sendLibrary(&p, tea.KeyDown)
	checkLibraryView(t, p, "Enter Replace")
	for range 7 {
		sendLibrary(&p, 'd')
	}
	if v := checkLibraryView(t, p, "Enter Replace"); strings.Contains(v, "+ Add") || strings.Contains(v, "d Copy") {
		t.Fatal(v)
	}
	s.Dir = ""
	if v := checkLibraryView(t, p, "F2 Paths"); strings.Contains(v, "s Save") {
		t.Fatal(v)
	}
	b.draft.Preset.Rig.Blocks = []dsp.Block{{Kind: "ir"}}
	b.draft.Index = 0
	if v := checkLibraryView(t, p, "z Role"); strings.Contains(v, "n Role") || strings.Contains(v, "z Size") {
		t.Fatal(v)
	}
	b.draft.Preset.Rig.Blocks = nil
	if v := checkLibraryView(t, p, "Enter Add to draft"); strings.Contains(v, "x Del") || strings.Contains(v, "w Branch") || strings.Contains(v, "n Role") {
		t.Fatal(v)
	}
}
