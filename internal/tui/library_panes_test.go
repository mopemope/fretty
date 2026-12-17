package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
		for _, want := range []string{"Clean", "a.nam", "作者", "CC", "site", "SHA256"} {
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
	if !strings.Contains(preview(), "選択なし") {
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
	if !strings.Contains(p.View().Content, "! 1段 NAM 一覧なし") {
		t.Fatal(p.View().Content)
	}
	write("sample.nam", "{}")
	if !strings.Contains(p.View().Content, "一覧なし") {
		t.Fatal("changed before F5")
	}
	rescanLibrary(t, &p)
	if strings.Contains(p.View().Content, "一覧なし") {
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
	if !strings.Contains(got, "1段 NAM SHA256 不一致") || !strings.Contains(got, "ほか 1 件の警告  a 詳細") || !strings.Contains(b.referenceWarnings(e)[1], "2段 IR 一覧なし") {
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
		checkLibraryView(t, p, "↑↓ 素材候補", "←→ 編集中のRigの段", "空", "Enter/+ 追加", "*未保存")
		b.draft.Preset.Rig.Blocks = blocks[:1]
		checkLibraryView(t, p, "› 1/1 共通 NAM pedal ON", "one.nam", "Enter 1段置換")
		b.draft.Preset.Rig.Blocks = blocks
		b.draft.Index = 3
		view := checkLibraryView(t, p, "3/8 L NAM amp_head", "› 4/8 L IR cab BYP", "長い和名", "5/8 R NAM amp_head", "*未保存")
		if p.width >= 74 && p.height == 24 {
			for _, name := range []string{"one.nam", "two.", "three.", "長い和名", "five.", "six.wav", "7/8 POST NAM eq", "8/8 POST IR room"} {
				_, tail, ok := strings.Cut(view, name)
				if !ok {
					t.Fatalf("missing or unordered %s\n%s", name, p.View().Content)
				}
				view = tail
			}
		} else {
			checkLibraryView(t, p, "…前2", "…後3")
			if strings.Contains(view, "one.nam") || strings.Contains(view, "eight.wav") {
				t.Fatal(view)
			}
			b.draft.Index = 7
			checkLibraryView(t, p, "…前6", "7/8 POST", "› 8/8 POST")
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
		checkLibraryView(t, p, "LIVE   m 消音", "*未保存", "警告: amp_cab + cab IR 5→6 R", "! 1段 NAM 一覧なし", "Enter/+ 全段読込")
	}
}

func TestLibraryNoCandidateActions(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'g')
	for _, size := range [][2]int{{38, 10}, {74, 10}, {80, 24}} {
		p.width, p.height = size[0], size[1]
		view := checkLibraryView(t, p, "候補なし", "g ★解除", "Tab 切替", "Esc戻る", "› 1/1")
		if strings.Contains(view, "1段置換") || strings.Contains(view, "+ 追加") {
			t.Fatal(view)
		}
	}
	sendLibrary(&p, 'g')
	checkLibraryView(t, p, "Enter 1段置換", "+ 追加")
	empty := openOfflineLibrary(t, t.TempDir())
	empty.width, empty.height = 38, 10
	if view := checkLibraryView(t, empty, "素材なし", "空", "Tab 切替"); strings.Contains(view, "+ 追加") {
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
		checkLibraryView(t, p, `発音中 "現行\n音色"`, "下書き", "v 試聴", "p 適用", "Esc戻る")
	}
	rescanLibrary(t, &p)
	checkLibraryView(t, p, `発音中 "現行\n音色"`)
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
		checkLibraryView(t, p, "素材候補", "編集中", "› 5/8", "発音中", "m 消音", "警告: amp_cab", " +3", "1段 NAM 一覧なし", "詳細", "?", "下書き Enter/+ 全段読込", "v 試聴", "p 適用", "Esc戻る")
		sendLibrary(&p, 'g')
		view := checkLibraryView(t, p, "候補なし", "g ★解除", "› 5/8", "発音中", "Esc戻る")
		if strings.Contains(view, "全段読込") {
			t.Fatal(view)
		}
		sendLibrary(&p, 'g')
	}
	sendLibrary(&p, 'm')
	checkLibraryView(t, p, "消音中")
	s.Offline = true
	if view := checkLibraryView(t, p, "音声なし"); strings.Contains(view, "試聴") || strings.Contains(view, "適用") {
		t.Fatal(view)
	}
}

func TestLibraryRouteHandoff(t *testing.T) {
	p, _ := livePanel(t, true)
	p.browser.draft.Preset.Name = "準備先"
	cmd := sendLibrary(&p, 'v')
	checkLibraryView(t, p, "切替中")
	m, _ := p.Update(cmd())
	if view := checkLibraryView(t, m.(panel), "切替中"); strings.Contains(view, "発音中") {
		t.Fatal(view)
	}
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	checkLibraryView(t, p, "y 確定 / n 元に戻す")
	cmd = sendLibrary(&p, 'n')
	checkLibraryView(t, p, "切替中")
	sendLibrary(&p, tea.KeyEsc)
	m, _ = p.Update(cmd())
	checkLibraryView(t, m.(panel), "y 確定 / n 元に戻す", "切替を取り消しました")
}
