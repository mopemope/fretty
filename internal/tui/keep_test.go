package tui

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/assetcredit"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func testCapture(t *testing.T, root string) (string, []byte) {
	t.Helper()
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "Full Rig.nam")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path, data
}

func TestLocalAuditionKeep(t *testing.T) {
	path, original := testCapture(t, t.TempDir())
	dir := t.TempDir()
	p := ampPanel(dir)
	field := func(text string) tea.Cmd {
		applyPackMessage(&p, tea.PasteMsg{Content: text})
		return sendLibrary(&p, tea.KeyEnter)
	}
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Enter Load muted", "Path")
	deliverAmp(t, &p, field(path))
	next := p.amp.Next
	if next == nil || next.Audition.Path != path || len(next.Audition.Hash) != 64 || !next.Mono.Muted() {
		t.Fatal(next)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	p = ampPanel(dir)
	p.amp.Audition = next.Audition
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	panelView(t, p, "k Keep in My Tones")
	deliverAmp(t, &p, sendLibrary(&p, 'k'))
	field("")
	panelView(t, p, "valid author")
	field("Creator")
	field("")
	panelView(t, p, "Public TONE3000")
	field("https://tone3000.com/tones/demo")
	field("Personal use")
	field("") // role
	panelView(t, p, "Confirm and save")
	sendLibrary(&p, tea.KeyEnd)
	panelView(t, p, "Personal use")
	testCapture(t, dir) // add a collision after confirmation
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "Name changed")
	for _, cancel := range []bool{true, false} {
		deliverAmp(t, &p, sendLibrary(&p, 'k'))
		panelView(t, p, "Full Rig-2.nam")
		field("Creator")
		field("https://tone3000.com/tones/demo")
		field("Personal use")
		field("")
		cmd := sendLibrary(&p, tea.KeyEnter)
		if sendLibrary(&p, tea.KeyEnter) != nil {
			t.Fatal("duplicate write")
		}
		if cancel {
			sendLibrary(&p, tea.KeyEsc)
		}
		deliverAmp(t, &p, cmd)
	}
	c := p.chooser
	if !p.muted || p.amp.Next != nil || len(c.entries) != 1 || c.selected.hash != next.Audition.Hash || filepath.Base(c.selected.path) != "Full Rig-2.nam" {
		t.Fatal(p.View().Content)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(original, data) {
		t.Fatal("source changed")
	}
	p = ampPanel(dir)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	e := p.chooser.info[p.chooser.selected]
	if e.Author != "Creator" || e.License != "Personal use" || e.Hash != next.Audition.Hash {
		t.Fatal(e)
	}
	sendLibrary(&p, 'a')
	panelView(t, p, "Verified import", "Unknown")
	sendLibrary(&p, '2')
	panelView(t, p, "Creator")
}

func TestNewRigGuide(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	testCapture(t, dir)
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff7f")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.wav"), wav, 0600); err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, dir)
	p.width, p.height = 38, 10
	b := p.browser
	checkLibraryView(t, p, "1 Full Rig", "2 Head + Cab")
	sendLibrary(&p, '2')
	checkLibraryView(t, p, "Head NAM", "Role Unknown")
	sendLibrary(&p, tea.KeyEnter)
	checkLibraryView(t, p, "Cab IR", "h Head only")
	sendLibrary(&p, tea.KeyEsc)
	if b.unsaved() {
		t.Fatal("canceled guide changed draft")
	}
	for _, kind := range []string{"full", "pair", "head"} {
		key := '2'
		if kind == "full" {
			key = '1'
		}
		sendLibrary(&p, key)
		if kind != "full" {
			sendLibrary(&p, tea.KeyEnter)
		}
		action := rune(tea.KeyEnter)
		if kind == "head" {
			action = 'h'
		}
		deliverAmp(t, &p, sendLibrary(&p, action))
		r := b.draft.Preset.Rig
		if len(r.Blocks) == 0 || r.Blocks[0].Kind != "nam" || b.draft.Preset.DoubleCab() {
			t.Fatal(p.View().Content)
		}
		switch kind {
		case "full":
			if len(r.Blocks) != 1 || r.Blocks[0].Role != "amp_cab" {
				t.Fatal(r)
			}
		case "head":
			if len(r.Blocks) != 1 || r.Blocks[0].Role != "amp_head" {
				t.Fatal(r)
			}
			checkLibraryView(t, p, "Cab IR missing")
		case "pair":
			if len(r.Blocks) != 2 || r.Blocks[0].Role != "amp_head" || r.Blocks[1].Kind != "ir" || r.Blocks[1].Role != "cab" {
				t.Fatal(r)
			}
		}
		sendLibrary(&p, '1')
		if b.starter != nil {
			t.Fatal("guide reopened over draft")
		}
		sendLibrary(&p, tea.KeyF8)
		checkLibraryView(t, p, "Unsaved draft", "Global", "Stages")
		sendLibrary(&p, tea.KeyEsc)
		sendLibrary(&p, 'u')
		if b.unsaved() {
			t.Fatal("not one undo")
		}
	}
	if assetRole(library.Entry{Kind: "nam", Gear: "amp", Name: "Full Rig"}) != "Unknown" {
		t.Fatal("guessed role")
	}
}

func TestRigSignalFlow(t *testing.T) {
	r := &dsp.Rig{Gate: dsp.Gate{Enabled: true}, Mixer: &dsp.Mixer{}, Blocks: []dsp.Block{
		{Kind: "nam", Role: "pedal"}, {Kind: "nam", Branch: "right", Role: "amp_head"}, {Kind: "nam", Branch: "left", Role: "amp_cab", Bypass: true}, {Kind: "ir", Branch: "right", Role: "cab"}, {Kind: "ir", Branch: "post", Role: "room"},
	}}
	flow := strings.Join(rigRoute(config.Preset{Rig: r}), "\n")
	rest := flow
	for _, part := range []string{"Input", "Gate", "Stages", "pedal", "Split", "Left", "BYP Amp+Cab NAM", "Right", "Head NAM", "Cab IR", "Branch mixer", "room", "Global", "Output"} {
		var ok bool
		_, rest, ok = strings.Cut(rest, part)
		if !ok {
			t.Fatalf("missing %s in %s", part, flow)
		}
	}
}

func TestKeepAfterCanceledFirstScan(t *testing.T) {
	p := ampPanel(t.TempDir())
	scan := sendLibrary(&p, 'o')
	sendLibrary(&p, 'm')
	deliverAmp(t, &p, scan)
	c := p.chooser
	form := &keepForm{saving: true}
	c.keep = form
	entry := library.Entry{Path: filepath.Join(p.amp.Dir, "kept.nam"), Hash: strings.Repeat("a", 64), Kind: "nam"}
	applyPackMessage(&p, keepResult{form: form, saved: entry})
	if c.info[c.selected].Path != entry.Path || p.amp.Next != nil || !p.muted {
		t.Fatal(p.View().Content)
	}
}

func TestRigMapShowsSavedDraftBeforeApply(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, 'i')
	b := p.browser
	q := library.Clone(b.original)
	q.Name = "Another"
	q.Rig.Blocks[0].File = "different.nam"
	b.draft.Change(q)
	b.savedPreset = q
	sendLibrary(&p, tea.KeyF8)
	text := strings.Join(b.paths.text, "\n")
	if !strings.Contains(text, "Playing \"original\"") || !strings.Contains(text, "Draft Rig \"Another\"") || !strings.Contains(text, "different.nam") || strings.Contains(text, "Unsaved") {
		t.Fatal(text)
	}
}

func TestHeadGuideRejectsExplicitCombinedCapture(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	testCapture(t, dir)
	p := openOfflineLibrary(t, dir)
	for _, gear := range []string{"amp-cab", "Full-Rig", "Amp + Cab"} {
		p.browser.session.Entries[0].Gear = gear
		sendLibrary(&p, '2')
		sendLibrary(&p, tea.KeyEnter)
		checkLibraryView(t, p, "Role conflict", "Choose Head")
		sendLibrary(&p, tea.KeyEsc)
		if p.browser.unsaved() {
			t.Fatal("added second cabinet")
		}
	}
}

// keepPanel loads a synthetic capture with the given metadata muted, then
// opens Tones with the trial still staged, ready for k.
func keepPanel(t *testing.T, meta map[string]any) (p panel, dir, hash string) {
	t.Helper()
	path, data := testCapture(t, t.TempDir())
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["metadata"] = meta
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	p = ampPanel(dir)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, tea.PasteMsg{Content: path})
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	audition := p.amp.Next.Audition
	p = ampPanel(dir)
	p.amp.Audition = audition
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	deliverAmp(t, &p, sendLibrary(&p, 'k'))
	return p, dir, audition.Hash
}

func TestKeepPrefillAndRole(t *testing.T) {
	p, dir, hash := keepPanel(t, map[string]any{"modeled_by": "Test Author", "license": "CC BY 4.0", "gear_type": "Full Rig"})
	panelView(t, p, "Test Author")
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Source")
	applyPackMessage(&p, tea.PasteMsg{Content: "https://www.tone3000.com/tones/test-1"})
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "CC BY 4.0")
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Role", "> 1 Amp+Cab", "2 Head", "3 Unknown")
	sendLibrary(&p, 'x')
	applyPackMessage(&p, tea.PasteMsg{Content: "zzz"})
	sendLibrary(&p, '2')
	panelView(t, p, "> 2 Head")
	sendLibrary(&p, '1')
	panelView(t, p, "> 1 Amp+Cab")
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, tea.KeyEnd)
	panelView(t, p, "Role Amp+Cab", "Confirm and save")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	dest := p.chooser.selected.path
	r, state := assetcredit.ReadReceipt(dest, hash)
	if state != assetcredit.Verified || r.Role != "amp_cab" || r.Author != "Test Author" || r.License != "CC BY 4.0" {
		t.Fatal(r, state)
	}
	if filepath.Dir(dest) != dir {
		t.Fatal(dest)
	}
}

func TestKeepRoleUnknownAndCancel(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		p, dir, hash := keepPanel(t, map[string]any{"modeled_by": "Test Author", "license": "Personal use", "gear_type": "amp"})
		sendLibrary(&p, tea.KeyEnter)
		applyPackMessage(&p, tea.PasteMsg{Content: "https://www.tone3000.com/tones/test-1"})
		sendLibrary(&p, tea.KeyEnter)
		sendLibrary(&p, tea.KeyEnter)
		panelView(t, p, "Role", "> 3 Unknown")
		if cancel {
			sendLibrary(&p, tea.KeyEsc)
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatal(files, err)
			}
			continue
		}
		sendLibrary(&p, tea.KeyEnter)
		sendLibrary(&p, tea.KeyEnd)
		panelView(t, p, "Role Unknown")
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		r, state := assetcredit.ReadReceipt(p.chooser.selected.path, hash)
		if state != assetcredit.Verified || r.Role != "" {
			t.Fatal(r, state)
		}
	}
}
