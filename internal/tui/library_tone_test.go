package tui

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

func tonePanel(t *testing.T) (panel, *library.Session) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p, s := testLibrary(t)
	a := toneplan.Search(s.Catalog, toneplan.Query{}).Assets[0].Ref
	a.Role = "amp_cab"
	one := toneplan.PlanSpec{Version: 1, Amp: a}
	two := one
	two.Treble = -2
	r := toneplan.Evaluate(s.Catalog, []toneplan.PlanSpec{one, two}, true)
	if r.Code != "ok" || r.Batch == "" {
		t.Fatal(r)
	}
	c, err := s.Rescan()
	if err != nil || len(c.Entries) != 1 || c.Entries[0].Path != s.Entries[0].Path {
		t.Fatal(c, err)
	}
	sendLibrary(&p, 'i')
	return p, s
}
func finishTone(t *testing.T, p *panel, k rune) {
	t.Helper()
	cmd := sendLibrary(p, k)
	if cmd == nil {
		t.Fatal(k, p.browser.status)
	}
	m, _ := p.Update(cmd())
	*p = m.(panel)
}
func TestTonePreviewReturnSave(t *testing.T) {
	p, s := tonePanel(t)
	orig := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	if p.browser.paths == nil || p.browser.draft.Preset != orig {
		t.Fatal(p.browser.status)
	}
	finishTone(t, &p, '2')
	if !p.muted || s.Next != nil || p.browser.draft.Preset.Rig.Master.Treble != -2 {
		t.Fatal(p.browser.status)
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset != orig {
		t.Fatal("not one undo")
	}
	finishTone(t, &p, tea.KeyF4)
	finishTone(t, &p, '2')
	finishTone(t, &p, 'v')
	if s.Next == nil || s.Return == nil || s.Next.Preset.Rig.Master.Treble != -2 {
		t.Fatal(p.browser.status)
	}
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'n')
	if !p.muted || s.Next.Preset.Name != orig.Name || s.Next.Preset.Rig.Master.Treble != 0 {
		t.Fatal("return")
	}
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'i')
	finishTone(t, &p, tea.KeyF4)
	finishTone(t, &p, '2')
	for _, k := range "smetal" {
		sendLibrary(&p, k)
	}
	finishTone(t, &p, tea.KeyEnter)
	saved, err := config.LoadRig(filepath.Join(s.Dir, "metal.json"))
	if err != nil || saved.Rig.Master.Treble != -2 || saved.OutputDB != orig.OutputDB {
		t.Fatal(err, p.browser.status)
	}
	if library.SaveAs(s.Dir, "metal.json", orig) == nil {
		t.Fatal("overwrote")
	}
}
func TestToneCancelAndDrift(t *testing.T) {
	p, s := tonePanel(t)
	s.Offline = true
	orig := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	cmd := sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyEsc)
	next := sendLibrary(&p, tea.KeyF4)
	m, _ := p.Update(cmd())
	p = m.(panel)
	if !p.browser.busy || p.browser.draft.Preset != orig {
		t.Fatal("stale")
	}
	m, _ = p.Update(next())
	p = m.(panel)
	if err := os.WriteFile(s.Entries[0].Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	finishTone(t, &p, '2')
	if p.browser.draft.Preset != orig || p.browser.status == "" {
		t.Fatal("asset drift")
	}
}

func TestTonePreservesMIDIAndControls(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p, s := testLibrary(t)
	for _, name := range []string{"a.json", "z.json"} {
		if err := library.SaveAs(s.Dir, name, p.browser.draft.Preset); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	p.controls.SetBypass(true)
	p.input, p.output = -3, -8
	p.controls.SetGains(p.input, p.output)
	sendLibrary(&p, 'i')
	original := p.currentPreset()
	a := toneplan.Search(before, toneplan.Query{}).Assets[0].Ref
	a.Role = "amp_cab"
	r := toneplan.Evaluate(before, []toneplan.PlanSpec{{Version: 1, Amp: a, Bass: -2}}, true)
	if r.Code != "ok" {
		t.Fatal(r)
	}
	finishTone(t, &p, tea.KeyF4)
	if v := p.browser.paths; len(v.fixed) != 2 || !strings.Contains(v.fixed[1], "-2/+0/+0") || sendLibrary(&p, '2') != nil || p.browser.paths != v {
		t.Fatal(p.View().Content)
	}
	finishTone(t, &p, '1')
	if !p.controls.Muted() || !p.controls.Bypassed() || p.input != -3 || p.output != -8 || s.Next != nil || p.browser.draft.Preset.InputDB != -3 || p.browser.draft.Preset.OutputDB != -8 || p.currentPreset().Rig.Master != original.Rig.Master {
		t.Fatal("changed live controls")
	}
	after, err := s.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Entries) != len(after.Entries) {
		t.Fatal("library changed")
	}
	for i := range 2 {
		e := midiEvent{program: true, number: byte(i)}
		x, y := midiRig(before.Entries, "", e), midiRig(after.Entries, "", e)
		if x == nil || y == nil || x.Path != y.Path || x.Hash != y.Hash {
			t.Fatal("MIDI order or Rig changed")
		}
	}
}
func TestToneMissingAsset(t *testing.T) {
	p, s := tonePanel(t)
	original := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	if err := os.Remove(s.Entries[0].Path); err != nil {
		t.Fatal(err)
	}
	finishTone(t, &p, '1')
	if p.browser.draft.Preset != original || p.browser.status == "" || s.Next != nil {
		t.Fatal("missing asset accepted")
	}
}

func TestToneReplaceDirty(t *testing.T) {
	p, _ := tonePanel(t)
	sendLibrary(&p, 'd')
	dirty := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	for _, cancel := range []rune{'n', tea.KeyEsc} {
		if sendLibrary(&p, '2') != nil || p.browser.paths.proposal.confirm != 2 {
			t.Fatal("no confirmation")
		}
		sendLibrary(&p, cancel)
		if p.browser.draft.Preset != dirty || p.browser.paths == nil {
			t.Fatal("cancel")
		}
	}
	sendLibrary(&p, '2')
	finishTone(t, &p, 'y')
	if p.browser.draft.Preset.Rig.Master.Treble != -2 {
		t.Fatal("not applied")
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset != dirty {
		t.Fatal("undo")
	}
}

func TestToneLinkAfterAcceptance(t *testing.T) {
	p, s := tonePanel(t)
	finishTone(t, &p, tea.KeyF4)
	finishTone(t, &p, '2')
	path := s.Entries[0].Path
	other := filepath.Join(t.TempDir(), "copy.nam")
	if err := os.Rename(path, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if err := library.SaveAs(s.Dir, "escaped.json", p.browser.draft.Preset); err == nil {
		t.Error("saved a redirected proposal")
	}
	finishTone(t, &p, 'v')
	if s.Next != nil || !p.muted {
		t.Fatal("previewed a redirected proposal")
	}
}

func TestToneImportRescanAdopt(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p, s := testLibrary(t)
	s.EnableBackup()
	cfg := config.Config{AssetDirs: config.AssetDirs{ModelDir: s.Dir}}
	cr := toneplan.Credit{Author: "Fixture", Source: "https://tone3000.com/tones/test", License: "Test only"}
	r := toneplan.Import(cfg, "../nam/testdata/synthetic.nam", cr)
	if r.Code != "ok" {
		t.Fatal(r)
	}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	found := toneplan.Search(c, toneplan.Query{Query: "synthetic"})
	if found.Count != 1 || found.Assets[0].Credit != cr || found.Assets[0].Ref != r.Assets[0].Ref {
		t.Fatal(found)
	}
	ref := found.Assets[0].Ref
	ref.Role = "amp_cab"
	base := toneplan.PlanSpec{Version: 1, Amp: ref}
	low := base
	low.Bass = -2
	plans := toneplan.Plan(c, []toneplan.PlanSpec{base, low})
	result := toneplan.Evaluate(c, plans.Plans, true)
	if result.Count != 2 || result.Batch == "" || result.Measurements[1].Slot != 2 {
		t.Fatal(result)
	}
	sendLibrary(&p, 'i')
	rescanLibrary(t, &p)
	finishTone(t, &p, tea.KeyF4)
	finishTone(t, &p, '2')
	finishTone(t, &p, 'v')
	if s.Next == nil || s.Return == nil {
		t.Fatal(p.browser.status)
	}
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'y')
	if !p.muted || s.Return != nil || p.rig.Master.Bass != -2 {
		t.Fatal("adoption changed mute or lost EQ")
	}
	sendLibrary(&p, 'i')
	if p.browser.prompt == "Recover" {
		sendLibrary(&p, 'y')
	}
	for _, k := range "smetal" {
		sendLibrary(&p, k)
	}
	finishTone(t, &p, tea.KeyEnter)
	saved, err := config.LoadRig(filepath.Join(s.Dir, "metal.json"))
	if err != nil || saved.Rig.Master.Bass != -2 {
		t.Fatal(err, p.browser.status)
	}
	b := saved.Rig.Blocks[0]
	if b.Author != cr.Author || b.Source != cr.Source || b.License != cr.License || b.SHA256 != ref.SHA {
		t.Fatal(b)
	}
}

func TestToneShapedBatch(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p, s := testLibrary(t)
	a := toneplan.Search(s.Catalog, toneplan.Query{}).Assets[0].Ref
	a.Role = "amp_cab"
	one := toneplan.PlanSpec{Version: 1, Amp: a}
	two := toneplan.PlanSpec{Version: 2, Amp: a, Steps: []toneplan.Adjustment{{Field: "tighter", Delta: 2}}}
	r := toneplan.Evaluate(s.Catalog, []toneplan.PlanSpec{one, two}, true)
	if r.Code != "ok" || r.Batch == "" {
		t.Fatal(r)
	}
	sendLibrary(&p, 'i')
	finishTone(t, &p, tea.KeyF4)
	text := strings.Join(p.browser.paths.text, "\n")
	if !strings.Contains(text, "2 tighter 2 dB") || strings.Contains(text, "NAM input +2 dB") {
		t.Fatal(text)
	}
	finishTone(t, &p, '2')
	if got := p.browser.draft.Preset.Rig; got.Master.Bass != -2 || got.Master.Middle != 2 || got.Blocks[0].InDB != 0 {
		t.Fatal(got)
	}
	amp := ampPanel(filepath.Dir(s.Entries[0].Path))
	amp.width, amp.height = 80, 24
	openAI(t, &amp)
	panelView(t, amp, "2 tighter 2 dB IN+0 EQ-2/+2/+0 Goff")
}

func TestToneRefinedBatch(t *testing.T) {
	p, s := tonePanel(t)
	s.Offline = true
	batches, err := toneplan.Batches()
	if err != nil || len(batches) != 1 {
		t.Fatal(err, batches)
	}
	original := batches[0]
	r := toneplan.Refine(s.Catalog, toneplan.Refinement{Batch: &original.ID, Slot: new(2), Field: "middle_db", Deltas: []int{1, 2}})
	staged := toneplan.Evaluate(s.Catalog, r.Plans, true)
	if staged.Count != 3 || staged.Batch == "" || staged.Batch == original.ID {
		t.Fatal(staged)
	}
	finishTone(t, &p, tea.KeyF4)
	if p.browser.paths.proposal.batch.ID != staged.Batch {
		finishTone(t, &p, tea.KeyTab)
	}
	finishTone(t, &p, '3')
	m := p.browser.draft.Preset.Rig.Master
	if !p.muted || s.Next != nil || m.Treble != -2 || m.Middle != 2 || m.Bass != 0 {
		t.Fatal(m, p.browser.status)
	}
	for _, k := range "srefined" {
		sendLibrary(&p, k)
	}
	finishTone(t, &p, tea.KeyEnter)
	saved, err := config.LoadRig(filepath.Join(s.Dir, "refined.json"))
	if err != nil || saved.Rig.Master != m {
		t.Fatal(err, p.browser.status)
	}
	after, err := toneplan.Batches()
	if err != nil || len(after) != 2 {
		t.Fatal(err, after)
	}
	for _, b := range after {
		if b.ID == original.ID && reflect.DeepEqual(b, original) {
			return
		}
	}
	t.Fatal("original proposals changed")
}

func TestToneSummaryScrollAndSlots(t *testing.T) {
	p, s := tonePanel(t)
	batches, err := toneplan.Batches()
	if err != nil {
		t.Fatal(err)
	}
	one := batches[0].Plans[0]
	three := toneplan.PlanSpec{Version: 1, Amp: one.Amp, Gain: 3}
	staged := toneplan.Evaluate(s.Catalog, []toneplan.PlanSpec{one, batches[0].Plans[1], three}, true)
	if staged.Count != 3 {
		t.Fatal(staged)
	}
	// Only slot two refers to a missing asset.
	path := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "fretty-tone", staged.Batch+".plan")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var batch toneplan.Batch
	if err := toneplan.Decode(data, &batch); err != nil {
		t.Fatal(err)
	}
	batch.Plans[1].Amp.ID = strings.Repeat("0", 64)
	changed, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	author := strings.Repeat("長い出典", 20)
	s.Entries[0].Author = author
	base := p.browser.draft.Preset.Rig
	base.Blocks[0].InDB = -4
	base.Master.Middle = 2
	finishTone(t, &p, tea.KeyF4)
	if !strings.Contains(p.View().Content, "Set 1/2") {
		t.Fatal(p.View().Content)
	}
	if p.browser.paths.proposal.batch.ID != staged.Batch {
		finishTone(t, &p, tea.KeyTab)
		if !strings.Contains(p.View().Content, "Set 2/2") {
			t.Fatal(p.View().Content)
		}
	}
	v := p.browser.paths
	if len(v.fixed) != 4 || !strings.HasPrefix(v.fixed[1], "1 OK") || !strings.HasPrefix(v.fixed[2], "2 No") || !strings.Contains(v.fixed[2], "+0/-2/-2") || strings.Join(strings.Fields(v.fixed[3]), " ") != "3 OK Y Full +7 +0/-2/+0" {
		t.Fatal(v.fixed)
	}
	if sendLibrary(&p, '2') != nil || p.browser.paths != v || v.proposal.confirm != 0 {
		t.Fatal("invalid slot selected")
	}
	var detail strings.Builder
	for {
		lines := strings.Split(p.View().Content, "\n")
		if len(lines) != 10 {
			t.Fatal(lines)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
		for i, row := range v.fixed {
			if !strings.Contains(lines[i+2], row) {
				t.Fatal(lines)
			}
		}
		if v.top == 0 {
			detail.WriteString(strings.Join(lines[6:8], ""))
		}
		detail.WriteString(lines[8])
		top := v.top
		sendLibrary(&p, tea.KeyDown)
		if top == v.top {
			break
		}
	}
	got := strings.ReplaceAll(withoutFrame(detail.String()), " ", "")
	for _, want := range []string{staged.Batch, author, "Compare amp drive", "roles are self-reported", one.Amp.SHA} {
		if !strings.Contains(got, strings.ReplaceAll(want, " ", "")) {
			t.Fatal(want, got)
		}
	}
	if strings.Contains(got, "RMS") {
		t.Fatal("unexpected measurement")
	}
	finishTone(t, &p, '3')
	if p.browser.draft.Preset.Rig.Blocks[0].InDB != 3 {
		t.Fatal("slot renumbered")
	}
}

func TestToneLossConfirmation(t *testing.T) {
	p, s := tonePanel(t)
	orig := p.browser.draft.Preset
	orig.Rig.Gate.Enabled = true
	orig.Rig.Pitch = dsp.Pitch{Semitones: 3, Mix: 1}
	orig.Rig.Mixer = &dsp.Mixer{}
	orig.Rig.Master.DC = true
	orig.Rig.Blocks[0].EQ.Bands[0].Enabled = true
	orig.Rig.Blocks[0].Normalize = true
	orig.Rig.Blocks[0].Bypass = true
	orig.Rig.Blocks[0].Mix = 0.5
	orig.Rig.Blocks[0].OutDB = -3
	if p.browser.unsaved() {
		t.Fatal("expected saved Rig")
	}
	finishTone(t, &p, tea.KeyF4)
	sendLibrary(&p, tea.KeyPgDown)
	before := p.View().Content
	for _, key := range []rune{'n', tea.KeyEsc} {
		if sendLibrary(&p, '2') != nil {
			t.Fatal("missing confirmation")
		}
		screen := p.View().Content
		for _, line := range strings.Split(screen, "\n") {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
		if strings.Count(screen, "\n") >= 10 || !strings.Contains(screen, "Normalize / Bypass / Mix") || !strings.Contains(screen, "Stage gain") || !strings.Contains(screen, "y Load all stages  n / Esc Back") || !strings.Contains(screen, "Gate / Pitch / Mixer / DC / Stage EQ") || strings.Contains(screen, "unsaved") {
			t.Fatal(screen)
		}
		sendLibrary(&p, key)
		if p.View().Content != before || p.browser.draft.Preset != orig {
			t.Fatal("cancel")
		}
	}
	sendLibrary(&p, '2')
	if err := os.WriteFile(s.Entries[0].Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	finishTone(t, &p, 'y')
	if p.browser.draft.Preset != orig || !p.muted || s.Next != nil || p.browser.status == "" {
		t.Fatal("asset drift after confirmation")
	}
}

func TestToneAmpGainLoss(t *testing.T) {
	p, _ := tonePanel(t)
	orig := p.browser.draft.Preset
	old := dsp.AmpGain{DB: 4, Compensate: true, OtherDB: -2}
	orig.Rig.Blocks[0].AmpGain = old
	finishTone(t, &p, tea.KeyF4)
	v := p.browser.paths.proposal
	details := strings.Join(v.text, "\n")
	if !strings.Contains(details, "Amp Gain +4 dB  Level trim ON") || !strings.Contains(details, "Other Gain -2 dB  Level trim OFF") {
		t.Fatal(details)
	}
	for _, key := range []rune{'n', tea.KeyEsc} {
		if p.browser.unsaved() || sendLibrary(&p, '1') != nil || v.confirm != 1 || !strings.Contains(p.View().Content, "Amp Gain A/B + trim") {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, key)
		if v.confirm != 0 || p.browser.draft.Preset.Rig.Blocks[0].AmpGain != old {
			t.Fatal("cancel lost gain")
		}
	}
	sendLibrary(&p, '1')
	finishTone(t, &p, 'y')
	if p.browser.draft.Preset.Rig.Blocks[0].AmpGain != (dsp.AmpGain{}) {
		t.Fatal("expected fresh amp")
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset.Rig.Blocks[0].AmpGain != old {
		t.Fatal("undo lost gain")
	}
}

func TestToneAmpHandoff(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p, s := testLibrary(t)
	amp := toneplan.Search(s.Catalog, toneplan.Query{}).Assets[0].Ref
	amp.Role = "amp_cab"
	plans := []toneplan.PlanSpec{
		{Version: 5, Amp: amp, Controls: &toneplan.AmpControls{Presence: -2}},
		{Version: 5, Amp: amp, Controls: &toneplan.AmpControls{GainDB: -12, LevelTrim: true, Presence: 6, Resonance: -6}},
		{Version: 5, Amp: amp, Controls: &toneplan.AmpControls{Resonance: 1}},
	}
	r := toneplan.Evaluate(s.Catalog, plans, true)
	if r.Batch == "" || len(r.Measurements) != 3 || r.Measurements[1].Slot != 2 {
		t.Fatal(r.Code)
	}
	const summary = "GAIN-12 trim ON PRES+6 RES-6"
	a := ampPanel(s.Dir)
	openAI(t, &a)
	sendLibrary(&a, tea.KeyDown)
	panelView(t, a, summary)
	deliverAmp(t, &a, sendLibrary(&a, tea.KeyEnter))
	if a.amp.Next == nil || !a.amp.Next.Mono.Muted() || a.amp.AI.Batch != r.Batch || a.amp.AI.Slot != 1 {
		t.Fatal("AI load")
	}
	loaded := a.amp.Next.Mono.Settings().Blocks[0]
	if loaded.InDB != 0 || loaded.AmpGain != (dsp.AmpGain{DB: -12, Compensate: true}) || loaded.AmpTone != (dsp.AmpTone{Presence: 6, Resonance: -6}) {
		t.Fatal(loaded)
	}
	sendLibrary(&p, 'i')
	p.browser.draft.Preset.Rig.Blocks[0].AmpGain.OtherDB = 3
	old := library.Clone(p.browser.draft.Preset)
	finishTone(t, &p, tea.KeyF4)
	panelView(t, p, "1 GAIN+0 trim OFF PRES-2 RES+0", "2 "+summary, "3 GAIN+0 trim OFF PRES+0 RES+1", "ΔIN", "ΔEQ")
	sendLibrary(&p, '2')
	panelView(t, p, summary, "ΔIN", "ΔEQ", "Amp Gain A/B + trim", "y Load all stages")
	sendLibrary(&p, 'n')
	if !reflect.DeepEqual(p.browser.draft.Preset, old) {
		t.Fatal("cancel changed draft")
	}
	sendLibrary(&p, '2')
	finishTone(t, &p, 'y')
	block := p.browser.draft.Preset.Rig.Blocks[0]
	if !p.muted || s.Next != nil || block.InDB != loaded.InDB || block.AmpGain != loaded.AmpGain || block.AmpTone != loaded.AmpTone {
		t.Fatal("F4 differs from AI load", block)
	}
	if err := library.SaveAs(s.Dir, "handoff.json", p.browser.draft.Preset); err != nil {
		t.Fatal(err)
	}
	saved, err := config.LoadRig(filepath.Join(s.Dir, "handoff.json"))
	if err != nil {
		t.Fatal(err)
	}
	ready, err := saved.Rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	restored := ready.Settings().Blocks[0]
	if restored.InDB != loaded.InDB || restored.AmpGain != loaded.AmpGain || restored.AmpTone != loaded.AmpTone {
		t.Fatal("saved Rig differs from AI load", restored)
	}
	sendLibrary(&p, 'u')
	if !reflect.DeepEqual(p.browser.draft.Preset, old) {
		t.Fatal("undo lost alternate gain")
	}
}

func TestToneAmpLossFields(t *testing.T) {
	kept := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{{Mix: 1, AmpTone: dsp.AmpTone{Presence: 2, Resonance: -1}, AmpGain: dsp.AmpGain{DB: 2, Compensate: true}}}}}
	if lost := proposalLosses(kept, kept); len(lost) > 0 {
		t.Fatal(lost)
	}
	for _, g := range []dsp.AmpGain{{DB: 1}, {Compensate: true}, {OtherDB: 1}, {OtherCompensate: true}, {}} {
		base := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{{Mix: 1}, {Mix: 1, AmpGain: g}}}}
		losses := proposalLosses(base, config.Preset{Rig: &dsp.Rig{}})
		if (len(losses) > 0) != (g != (dsp.AmpGain{})) {
			t.Fatal(g, losses)
		}
	}
	base := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{{Kind: "nam", Mix: 1, Size: "smallest"}}}}
	if got := proposalLosses(base, config.Preset{Rig: &dsp.Rig{}}); !reflect.DeepEqual(got, []string{"NAM size"}) {
		t.Fatal(got)
	}
}

func TestToneSmallestLoss(t *testing.T) {
	p, _ := tonePanel(t)
	p.browser.draft.Preset.Rig.Blocks[0].Size = "smallest"
	finishTone(t, &p, tea.KeyF4)
	v := p.browser.paths.proposal
	if !strings.Contains(strings.Join(v.text, "\n"), "NAM size smallest") || sendLibrary(&p, '1') != nil || v.confirm != 1 || !strings.Contains(p.View().Content, "NAM size") {
		t.Fatal(p.View().Content)
	}
	finishTone(t, &p, 'y')
	if got := p.browser.draft.Preset.Rig.Blocks[0].Size; got != "" && got != "default" {
		t.Fatal("expected default size", got)
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset.Rig.Blocks[0].Size != "smallest" {
		t.Fatal("undo lost NAM size")
	}
}

func TestToneAmpLossCompact(t *testing.T) {
	p, _ := tonePanel(t)
	r := p.browser.draft.Preset.Rig
	r.Gate.Enabled = true
	r.Pitch.Semitones = 1
	r.FX.Delay.Enabled = true
	r.Master.DC = true
	r.Mixer = &dsp.Mixer{}
	b := &r.Blocks[0]
	b.AmpTone.Presence = 1
	b.AmpGain.OtherCompensate = true
	b.Size = "smallest"
	b.EQ.Bands[0].Enabled = true
	b.Normalize, b.Bypass, b.Mix, b.OutDB = true, true, .5, -1
	finishTone(t, &p, tea.KeyF4)
	sendLibrary(&p, '1')
	screen := p.View().Content
	if strings.Count(screen, "\n") >= 10 || !strings.Contains(screen, "Amp Gain A/B + trim") || !strings.Contains(screen, "NAM size") || !strings.Contains(screen, "y Load all stages  n / Esc Back") {
		t.Fatal(screen)
	}
}

func TestToneSavedStageLoss(t *testing.T) {
	p, _ := tonePanel(t)
	p.browser.draft.Preset.Rig.Blocks[0].Mix = 0.5
	finishTone(t, &p, tea.KeyF4)
	if sendLibrary(&p, '1') != nil || p.browser.paths.proposal.confirm != 1 || !strings.Contains(p.View().Content, "Mix") || p.browser.unsaved() {
		t.Fatal(p.View().Content)
	}
	finishTone(t, &p, 'y')
	if p.browser.draft.Preset.Rig.Blocks[0].Mix != 1 {
		t.Fatal("not replaced")
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset.Rig.Blocks[0].Mix != 0.5 {
		t.Fatal("undo lost mix")
	}
}

// Run with -race. Esc releases busy while a proposal worker still reads the
// catalog, and Favorite keeps changing the shared entries meanwhile.
func TestToneWorkersUseDetachedCatalog(t *testing.T) {
	p, s := tonePanel(t)
	s.Offline = true
	favorite := s.Entries[0].Favorite
	toggle := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no worker", p.browser.status)
		}
		sendLibrary(&p, tea.KeyEsc)
		done := make(chan tea.Msg)
		go func() { done <- cmd() }()
		for range 21 {
			sendLibrary(&p, 'f')
		}
		m, _ := p.Update(<-done)
		p = m.(panel)
	}
	toggle(sendLibrary(&p, tea.KeyF4))
	if s.Entries[0].Favorite == favorite {
		t.Fatal("favorite did not change during review")
	}
	finishTone(t, &p, tea.KeyF4)
	toggle(sendLibrary(&p, '2'))
	if s.Entries[0].Favorite != favorite || p.browser.busy {
		t.Fatal("favorite toggles or busy state lost", s.Entries[0].Favorite, p.browser.busy)
	}
}

func TestToneAmpRefinementLabels(t *testing.T) {
	for _, tc := range []struct{ field, label string }{
		{"gain_db", "Amp GAIN"}, {"presence_db", "Presence"}, {"resonance_db", "Resonance"},
	} {
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		p, s := testLibrary(t)
		a := toneplan.Search(s.Catalog, toneplan.Query{}).Assets[0].Ref
		a.Role = "amp_cab"
		base := toneplan.PlanSpec{Version: 1, Amp: a}
		r := toneplan.Refine(s.Catalog, toneplan.Refinement{Base: &base, Field: tc.field, Deltas: []int{1}})
		if r.Count != 2 {
			t.Fatal(tc, r.Code)
		}
		result := toneplan.Evaluate(s.Catalog, r.Plans, true)
		if result.Batch == "" {
			t.Fatal(result.Code)
		}
		sendLibrary(&p, 'i')
		finishTone(t, &p, tea.KeyF4)
		text := strings.Join(p.browser.paths.text, "\n")
		if !strings.Contains(text, "2 "+tc.label+" +1 dB (now +1 dB)") || strings.Contains(text, "NAM input +1") {
			t.Fatal(text)
		}
	}
}
