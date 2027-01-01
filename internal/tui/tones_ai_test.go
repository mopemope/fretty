package tui

import (
	"bytes"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

// stageAI stages three proposals over one synthetic NAM in a temp cache.
func stageAI(t *testing.T) (models string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	models = t.TempDir()
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(models, "synthetic.nam"), data, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := library.ScanConfig(config.Config{AssetDirs: config.AssetDirs{ModelDir: models}})
	if err != nil {
		t.Fatal(err)
	}
	base := toneplan.PlanSpec{Version: 1, Amp: toneplan.Search(c, toneplan.Query{}).Assets[0].Ref}
	base.Amp.Role = "amp_cab"
	low, treble := base, base
	low.Bass = -2
	treble.Treble = -2
	r := toneplan.Evaluate(c, []toneplan.PlanSpec{base, low, treble}, true)
	if r.Code != "ok" || r.Batch == "" {
		t.Fatal(r)
	}
	return models
}

func openAI(t *testing.T, p *panel) {
	t.Helper()
	deliverAmp(t, p, sendLibrary(p, 'o'))
	if cmd := sendLibrary(p, tea.KeyTab); cmd != nil {
		deliverAmp(t, p, cmd)
	}
}

func TestTonesAITab(t *testing.T) {
	models := stageAI(t)
	for _, size := range [][2]int{{38, 10}, {80, 24}} {
		p := ampPanel(models)
		p.width, p.height = size[0], size[1]
		openAI(t, &p)
		panelView(t, p, "[AI]", "› 1 ")
		if size[0] == 80 {
			panelView(t, p, "2 ", "3 ", "synthetic.nam", "Enter Load muted")
		}
		sendLibrary(&p, tea.KeyDown)
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		if p.amp.Next == nil || p.amp.Next.Preset.Rig == nil || p.amp.Next.Preset.Rig.Master.Bass != -2 || p.amp.AI == nil || p.amp.AI.Slot != 1 || !p.muted {
			t.Fatalf("%v: %+v %+v", size, p.amp.Next, p.amp.AI)
		}
	}
}

func TestTonesAIConfiguredRoots(t *testing.T) {
	for _, root := range []string{"rig_dir", "preset_dir"} {
		t.Run(root, func(t *testing.T) {
			dir := stageAI(t)
			p := ampPanel(t.TempDir())
			if root == "rig_dir" {
				p.amp.RigDir = dir
			} else {
				p.amp.PresetDir = dir
			}
			openAI(t, &p)
			panelView(t, p, "synthetic.nam")
			deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
			n := p.amp.Next
			if n == nil || !n.Mono.Muted() || n.Preset.Rig.Blocks[0].File != filepath.Join(dir, "synthetic.nam") {
				t.Fatal("did not load staged NAM from", root)
			}
		})
	}
}

func TestTonesAIRechecksReceipt(t *testing.T) {
	for _, change := range []string{"added invalid", "damaged", "removed", "replaced", "role"} {
		t.Run(change, func(t *testing.T) {
			dir := stageAI(t)
			file := filepath.Join(dir, "synthetic.nam")
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			write := func(raw string) {
				t.Helper()
				if err := os.WriteFile(file+".credit", []byte(raw), 0600); err != nil {
					t.Fatal(err)
				}
			}
			receipt := fmt.Sprintf(`{"author":"Demo","source":"https://tone3000.com/tones/demo","license":"test","sha256":"%x","role":"amp_cab"}`, sha256.Sum256(data))
			if change != "added invalid" {
				write(receipt)
			}
			p := ampPanel(dir)
			openAI(t, &p)
			cmd := sendLibrary(&p, tea.KeyEnter)
			switch change {
			case "removed":
				if err := os.Remove(file + ".credit"); err != nil {
					t.Fatal(err)
				}
			case "replaced":
				write(strings.Replace(receipt, "Demo", "Other", 1))
			case "role":
				write(strings.Replace(receipt, "amp_cab", "amp_head", 1))
			default:
				write("{}")
			}
			deliverAmp(t, &p, cmd)
			if p.amp.Next != nil || p.amp.AI != nil || !p.muted {
				t.Fatal("loaded a candidate with a stale receipt")
			}
			panelView(t, p, "Assets changed", "F5 Refresh")
		})
	}
}

func TestTonesAIReceiptAcrossSets(t *testing.T) {
	for _, tc := range []struct{ name, field string }{
		{"author", "Original"}, {"source", "demo"}, {"license", "terms"}, {"download", "Original"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dir, file string
			if tc.name == "download" {
				dir = t.TempDir()
				file, _ = stageAIDownload(t)
			} else {
				dir = stageAI(t)
				file = filepath.Join(dir, "synthetic.nam")
			}
			batches, err := toneplan.Batches()
			if err != nil {
				t.Fatal(err)
			}
			plans := batches[0].Plans
			raw := fmt.Sprintf(`{"author":"Original","source":"https://tone3000.com/tones/demo","license":"terms","sha256":%q,"role":"amp_cab"}`, plans[0].Amp.SHA)
			write := func(receipt string) {
				t.Helper()
				if err := os.WriteFile(file+".credit", []byte(receipt), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(raw)
			cat, err := library.ScanConfig(config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}})
			if err != nil {
				t.Fatal(err)
			}
			if r := toneplan.Evaluate(cat, plans, true); r.Batch == "" {
				t.Fatal(r)
			}
			p := ampPanel(dir)
			openAI(t, &p)
			first := p.chooser.ai.Batch
			write(strings.Replace(raw, tc.field, tc.field+"New", 1))
			deliverAmp(t, &p, sendLibrary(&p, '['))
			panelView(t, p, "1 unavailable")
			if sendLibrary(&p, tea.KeyEnter) != nil {
				t.Fatal("a different set accepted the changed credit")
			}
			deliverAmp(t, &p, sendLibrary(&p, ']'))
			deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
			if p.amp.Next != nil || p.amp.AI != nil || !p.muted {
				t.Fatal("loaded updated credit without refreshing")
			}
			panelView(t, p, "Assets changed", "F5 Refresh")
			deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
			deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
			if p.amp.Next == nil || p.amp.AI == nil || p.amp.AI.Batch != first {
				t.Fatal("refresh did not keep the selected set")
			}
			b := p.amp.Next.Preset.Rig.Blocks[0]
			if !strings.Contains(b.Author+b.Source+b.License, tc.field+"New") {
				t.Fatal("new credit not loaded after F5", b)
			}
		})
	}
}

func TestTonesAIMovedAsset(t *testing.T) {
	models := stageAI(t)
	if err := os.Rename(filepath.Join(models, "synthetic.nam"), filepath.Join(models, "moved.nam")); err != nil {
		t.Fatal(err)
	}
	p := ampPanel(models)
	p.width, p.height = 80, 24
	openAI(t, &p)
	panelView(t, p, "[AI]", "1 unavailable", "2 unavailable", "3 unavailable")
	if cmd := sendLibrary(&p, tea.KeyEnter); cmd != nil {
		deliverAmp(t, &p, cmd)
	}
	if p.amp.Next != nil || p.amp.AI != nil {
		t.Fatalf("%+v", p.amp.Next)
	}
}

func TestTonesAINone(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := ampPanel(t.TempDir())
	openAI(t, &p)
	panelView(t, p, "[AI]", "No AI proposals")
}

func TestNonAILoadClearsAI(t *testing.T) {
	models := stageAI(t)
	p := ampPanel(models)
	p.width, p.height = 80, 24
	p.amp.AI = &AIProposal{Batch: "old", Slot: 0}
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil || p.amp.AI != nil {
		t.Fatalf("%+v %+v", p.amp.Next, p.amp.AI)
	}
}

func aiPanel(t *testing.T) panel {
	t.Helper()
	dir := stageAI(t)
	var result aiResult
	result.read(t.Context(), config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}}, nil)
	if result.err != nil {
		t.Fatal(result.err)
	}
	ai := result.ai
	ai.Slot, ai.Presets, ai.Labels = 0, ai.Presets[:2], ai.Labels[:2]
	ready, err := library.Prepare(library.Clone(ai.Presets[0]))
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&ready.Mono.Controls, "RIG", ready.Preset)
	p.width, p.height = 80, 24
	p.attachAmp(ampPanel(dir).amp)
	ai.baseline = ready.Mono.Settings()
	p.amp.AI = ai
	return p
}

func TestAILevelMatch(t *testing.T) {
	dir := stageAI(t)
	p := ampPanel(dir)
	p.amp.Audio.MatchRigLevels = true
	p.controls.SetGains(12, -6)
	openAI(t, &p)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	port := p.amp
	ready := port.Next
	if ready == nil || len(port.AI.trims) != 3 {
		t.Fatal("missing prepared slots")
	}
	port.Next = nil
	p = newPanel(&ready.Mono.Controls, "RIG", ready.Preset)
	p.width, p.height = 80, 24
	p.attachAmp(port)
	p.mute(false)
	first, ok := p.controls.RigTrimDB()
	if !ok || first >= 0 {
		t.Fatal(first, ok)
	}
	if cmd := sendLibrary(&p, 'w'); cmd != nil || p.muted || port.AI.Slot != 1 {
		t.Fatal("expected live switch")
	}
	db, ok := p.controls.RigTrimDB()
	if !ok || db == first || math.Abs(db-*port.AI.trims[1]) > 1e-6 {
		t.Fatal(first, db)
	}
	if !strings.Contains(strings.Join(p.helpBody(80), " "), "Rig match") {
		t.Fatal("missing level status")
	}
	for _, width := range []int{80, 105} {
		p.width, p.height = width, 30
		panelView(t, p, "Rig match")
	}
	if liveRiseOK(port.AI.Presets[0], port.AI.Presets[1], 4) {
		t.Fatal("ignored reduction in attenuation")
	}
	checkUnsaved(t, p, false)
}

func TestAINextLive(t *testing.T) {
	p := aiPanel(t)
	ai := p.amp.AI
	ai.Presets[1].Rig.Blocks[0].InDB = 3
	for _, muted := range []bool{true, false} {
		p.mute(muted)
		for _, slot := range []int{1, 0} {
			cmd := sendLibrary(&p, 'w')
			got, want := p.controls.Settings(), ai.Presets[slot].Rig
			if cmd != nil || p.amp.Next != nil || ai.Slot != slot || got.Master != want.Master || got.Blocks[0].InDB != want.Blocks[0].InDB || p.controls.Muted() != muted {
				t.Fatal(p.View().Content)
			}
			panelView(t, p, "w Next AI", fmt.Sprintf("AI trial %d/2", slot+1))
			checkUnsaved(t, p, false)
		}
	}
}

func TestAINextAutoNAM(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	model := []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1],"metadata":{"input_level_dbu":15}}`)
	if err := os.WriteFile(filepath.Join(dir, "amp.nam"), model, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := library.ScanConfig(config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	auto := toneplan.PlanSpec{Version: 1, Amp: toneplan.Search(c, toneplan.Query{}).Assets[0].Ref}
	auto.Amp.Role = "amp_cab"
	manual := auto
	manual.Gain = 1
	if r := toneplan.Evaluate(c, []toneplan.PlanSpec{auto, manual}, true); r.Batch == "" {
		t.Fatal(r.Code)
	}
	for _, reference := range []float64{11, 15} {
		p := ampPanel(dir)
		openAI(t, &p)
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		port, ready := p.amp, p.amp.Next
		if ready == nil {
			t.Fatal("missing prepared AI candidate")
		}
		port.Next = nil
		port.Audio.AutoNAMDBu = &reference
		if got := ready.Mono.ApplyAutoNAM(&reference); got != reference-15 {
			t.Fatal(got)
		}
		p = newPanel(&ready.Mono.Controls, "RIG", ready.Preset)
		p.width, p.height = 80, 24
		p.attachAmp(port)
		for _, want := range []struct {
			slot, in int
			trim     float64
		}{{1, manual.Gain, 0}, {0, auto.Gain, reference - 15}} {
			p.mute(false)
			cmd := sendLibrary(&p, 'w')
			wantMuted := reference != 15
			if cmd != nil || port.AI.Slot != want.slot || p.muted != wantMuted || p.controls.Muted() != wantMuted {
				t.Fatalf("reference %g, slot %d: %s", reference, want.slot, p.View().Content)
			}
			if p.controls.Settings().Blocks[0].InDB != want.in || p.controls.Correction(0).Input != want.trim {
				t.Fatal("wrong input trim", p.controls.InputTrimLabel())
			}
			if wantMuted {
				left, right := []float32{1}, []float32{1}
				ok, muted := ready.Mono.ProcessStereoGeneration(left, right, []float32{.25}, 0)
				if !ok || !muted || left[0] != 0 || right[0] != 0 {
					t.Fatal("expected silence after switching automatic trim")
				}
			}
			checkUnsaved(t, p, false)
		}
	}
}

func TestAINextMutedOnRise(t *testing.T) {
	for _, knob := range []bool{false, true} {
		p := aiPanel(t)
		p.mute(false)
		if knob {
			sendLibrary(&p, 'w')
			sendLibrary(&p, '3')
			for range 5 {
				sendLibrary(&p, tea.KeyLeft)
			}
			if p.controls.Settings().Master.Bass != -7 {
				t.Fatal(p.View().Content)
			}
		} else {
			p.amp.AI.Presets[1].Rig.Master.Bass = 6
		}
		p.take.Saving = true
		if sendLibrary(&p, 'w') != nil || p.muted || p.saveNotice != "Stop recording and wait for save" {
			t.Fatal(p.View().Content)
		}
		p.take.Saving = false
		cmd := sendLibrary(&p, 'w')
		if knob {
			panelView(t, p, "Unsaved changes", "Next AI")
			cmd = sendLibrary(&p, 'd')
		}
		deliverAmp(t, &p, cmd)
		if p.amp.Next == nil || !p.muted || !p.amp.Next.Mono.Muted() {
			t.Fatal(p.View().Content)
		}
	}
}

func TestAINextDifferentAssets(t *testing.T) {
	p := aiPanel(t)
	b := &p.amp.AI.Presets[1].Rig.Blocks[0]
	data, err := os.ReadFile(b.File)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, ' ')
	b.File, b.SHA256 = filepath.Join(p.amp.Dir, "other.nam"), fmt.Sprintf("%x", sha256.Sum256(data))
	if err := os.WriteFile(b.File, data, 0600); err != nil {
		t.Fatal(err)
	}
	p.mute(false)
	deliverAmp(t, &p, sendLibrary(&p, 'w'))
	if !p.muted || p.amp.Next == nil || p.amp.Next.Preset.Rig.Blocks[0].File != b.File {
		t.Fatal(p.View().Content)
	}
}

func TestAINextSameHashKeepsSelectedCredit(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	cfg := config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}}
	_, data := testCapture(t, t.TempDir())
	var plans []toneplan.PlanSpec
	for _, name := range []string{"first", "second"} {
		path := filepath.Join(t.TempDir(), name+".nam")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		credit := toneplan.Credit{Author: name, Source: "https://tone3000.com/tones/" + name, License: name}
		r := toneplan.Import(cfg, path, credit)
		if r.Count != 1 {
			t.Fatal(r)
		}
		ref := r.Assets[0].Ref
		ref.Role = "amp_cab"
		plans = append(plans, toneplan.PlanSpec{Version: 1, Amp: ref})
	}
	plans[1].Bass = -2
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if r := toneplan.Evaluate(c, plans, true); r.Batch == "" {
		t.Fatal(r)
	}
	p := ampPanel(dir)
	p.amp.RigDir = t.TempDir()
	openAI(t, &p)
	load := func(key rune) {
		t.Helper()
		deliverAmp(t, &p, sendLibrary(&p, key))
		port := p.amp
		n := port.Next
		if n == nil || !p.muted || !n.Mono.Muted() {
			t.Fatal("expected a muted restart")
		}
		port.Next = nil
		p = newPanel(&n.Mono.Controls, "RIG", n.Preset)
		p.width, p.height = 80, 24
		p.attachAmp(port)
	}
	load(tea.KeyEnter)
	p.mute(false)
	load('w')
	if p.amp.AI.Slot != 1 || !strings.Contains(p.name, "second.nam") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 's')
	applyPackMessage(&p, tea.PasteMsg{Content: "Chosen"})
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	saved, err := config.LoadRig(filepath.Join(p.amp.RigDir, "Chosen.json"))
	if err != nil {
		t.Fatal(err)
	}
	b := saved.Rig.Blocks[0]
	if saved.Rig.Master.Bass != -2 || filepath.Clean(b.File) != filepath.Join(dir, "second.nam") || b.Author != "second" ||
		b.Source != "https://tone3000.com/tones/second" || b.License != "second" {
		t.Fatalf("wrong candidate saved: %+v", b)
	}
}

func TestAINextChainChanged(t *testing.T) {
	p := aiPanel(t)
	r := p.rigSource.Rig
	r.Blocks = append(r.Blocks, r.Blocks[0])
	before := p.controls.Settings()
	if sendLibrary(&p, 'w') != nil || p.saveNotice != "AI set changed · o Tones" || p.controls.Settings() != before {
		t.Fatal(p.View().Content)
	}
	p.amp.AI = nil
	if sendLibrary(&p, 'w') != nil || p.saveNotice != "" || p.controls.Settings() != before {
		t.Fatal(p.View().Content)
	}
}

func TestTonesAIRescanBlocksStaleLoad(t *testing.T) {
	p := ampPanel(stageAI(t))
	openAI(t, &p)
	cmd := sendLibrary(&p, tea.KeyF5)
	if sendLibrary(&p, tea.KeyEnter) != nil || p.chooser.loading {
		t.Fatal("loaded hidden candidate")
	}
	deliverAmp(t, &p, cmd)
	panelView(t, p, "› 1 ")
}

func TestAINextRollback(t *testing.T) {
	p := aiPanel(t)
	old := p.amp.AI
	old.Presets[1].Rig.Master.Middle = 4
	deliverAmp(t, &p, sendLibrary(&p, 'w'))
	if p.amp.Next == nil || p.amp.Next.PreviousAI != old || p.amp.AI.Slot != 1 || old.Slot != 0 {
		t.Fatal("missing previous AI selection for rollback")
	}
}

func TestTonesAIWhileLibraryScanning(t *testing.T) {
	p := ampPanel(stageAI(t))
	scan := sendLibrary(&p, 'o')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyTab))
	if sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("load invalidated pending library scan")
	}
	deliverAmp(t, &p, scan)
	p.chooser.ai.Labels[0] = "1 bad\nname.nam"
	panelView(t, p, "1 bad�name.nam")
}

func TestTonesAIPartialBatch(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	_, data := testCapture(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "second.nam"), append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := library.ScanConfig(config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	assets := toneplan.Search(c, toneplan.Query{}).Assets
	if len(assets) != 2 {
		t.Fatal(assets)
	}
	a, b := toneplan.PlanSpec{Version: 1, Amp: assets[0].Ref}, toneplan.PlanSpec{Version: 1, Amp: assets[1].Ref}
	a.Amp.Role, b.Amp.Role = "amp_cab", "amp_cab"
	low := a
	low.Bass = -2
	if r := toneplan.Evaluate(c, []toneplan.PlanSpec{a, b, low}, true); r.Batch == "" {
		t.Fatal(r)
	}
	q, err := toneplan.Resolve(c, b, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(q.Rig.Blocks[0].File, filepath.Join(dir, "moved.nam")); err != nil {
		t.Fatal(err)
	}
	p := ampPanel(dir)
	openAI(t, &p)
	panelView(t, p, "2 unavailable")
	sendLibrary(&p, tea.KeyDown)
	if sendLibrary(&p, tea.KeyEnter) != nil || p.amp.Next != nil {
		t.Fatal("loaded missing asset")
	}
	sendLibrary(&p, tea.KeyUp)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	n := p.amp.Next
	if n == nil || !n.Mono.Muted() {
		t.Fatal("valid row did not load muted")
	}
	loaded := newPanel(&n.Mono.Controls, "RIG", n.Preset)
	loaded.amp, loaded.width, loaded.height = p.amp, 38, 10
	loaded.amp.Next = nil
	sendLibrary(&loaded, 'w')
	if loaded.amp.AI.Slot != 2 || loaded.controls.Settings().Master.Bass != -2 {
		t.Fatal(loaded.View().Content)
	}
}

func TestTonesAIStartupAndNotice(t *testing.T) {
	p := ampPanel(stageAI(t))
	p.amp.StartAI = true
	p.startAI()
	if p.amp.StartAI || !p.muted || p.amp.Next != nil {
		t.Fatal("startup must only open the chooser once")
	}
	deliverAmp(t, &p, p.scanAIOnce())
	panelView(t, p, "[AI]", "› 1 ")
	sendLibrary(&p, tea.KeyEsc)
	p.startAI()
	if p.chooser != nil {
		t.Fatal("reopened after restart")
	}
	notice := func(id string) {
		p.aiTicks = 29
		m, cmd := p.Update(meterTick{})
		p = m.(panel)
		if p.aiTicks != -1 || cmd == nil {
			t.Fatal("no poll scheduled")
		}
		m, _ = p.Update(aiNotice{revision: p.amp.aiRevision, ids: []string{id}})
		if m.(panel).aiTicks != 0 {
			t.Fatal("polling stopped")
		}
		p = m.(panel)
	}
	notice(toneplan.LatestBatchID())
	if p.pendingAI != "" {
		t.Fatal("duplicate notice")
	}
	sendLibrary(&p, 'u')
	notice("another")
	panelView(t, p, "AI ready")
	if p.muted || p.chooser != nil || p.amp.Next != nil {
		t.Fatal("notice interrupted playback")
	}
	deliverAmp(t, &p, sendLibrary(&p, 'A'))
	panelView(t, p, "[AI]")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyLeft))
	panelView(t, p, "[My Tones]")
	sendLibrary(&p, tea.KeyEsc)
	deliverAmp(t, &p, sendLibrary(&p, 'A'))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil || !p.muted {
		t.Fatal("expected muted handoff")
	}
}

func stageAIDownload(t *testing.T) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DOWNLOAD_DIR", dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := config.Init(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "trial.nam")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	files := toneplan.Execute(t.Context(), "downloads", []byte("{}"))
	if files.Count != 1 {
		t.Fatal(files)
	}
	a := files.Downloads[0].Amp
	r := toneplan.Execute(t.Context(), "prepare", fmt.Appendf(nil, `{"style":"metal","amp":{"id":%q,"sha256":%q,"role":"amp_cab"}}`, a.ID, a.SHA))
	r.Stage()
	if r.Batch == "" {
		t.Fatal(r)
	}
	return file, data
}

func TestTonesAIDownload(t *testing.T) {
	file, data := stageAIDownload(t)
	dir := filepath.Dir(file)
	p := ampPanel("")
	deliverAmp(t, &p, sendLibrary(&p, 'A'))
	p.width = 80
	panelView(t, p, "trial.nam", "Tight", "G-48")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if !p.muted || p.amp.Next == nil || p.amp.Next.Preset.Rig.Blocks[0].File != file {
		t.Fatal("no muted Downloads load")
	}
	rig := p.amp.Next.Preset.Rig
	if !rig.Gate.Enabled || rig.Gate.Threshold != -48 || rig.Blocks[0].InDB != 3 || rig.Master.Middle != -1 {
		t.Fatal(rig)
	}
	catalog, err := library.ScanConfig(config.Config{AssetDirs: config.AssetDirs{ModelDir: t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	view, err := readProposals(catalog, p.amp.Next.Preset, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.losses[0]) != 0 || len(view.losses[2]) != 1 || view.losses[2][0] != "Gate" {
		t.Fatal(view.losses)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	p = ampPanel("")
	deliverAmp(t, &p, sendLibrary(&p, 'A'))
	if err := os.WriteFile(file, append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next != nil || !p.muted {
		t.Fatal("loaded changed download")
	}
	p = ampPanel("")
	deliverAmp(t, &p, sendLibrary(&p, 'A'))
	panelView(t, p, "unavailable")
}

func TestAINextPreAdjustedAmp(t *testing.T) {
	p := aiPanel(t)
	p.mute(false)
	edit := p.controls.Settings()
	edit.Blocks[0].AmpGain.DB = 2
	if err := p.controls.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	p.amp.AI.Presets[1].Rig.Blocks[0].AmpGain = edit.Blocks[0].AmpGain
	sendLibrary(&p, 'w')
	if !p.muted || p.amp.AI.Slot != 0 || p.confirm == nil {
		t.Fatal("must confirm before replacing edited GAIN")
	}
}

func TestAINextPreAdjustedGateAndFX(t *testing.T) {
	for _, control := range []string{"gate", "delay"} {
		t.Run(control, func(t *testing.T) {
			p := aiPanel(t)
			p.mute(false)
			edit := p.controls.Settings()
			target := p.amp.AI.Presets[1].Rig
			if control == "gate" {
				edit.Gate.Enabled = true
				target.Gate = edit.Gate
			} else {
				edit.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 380, Mix: .18}
				target.FX = edit.FX
			}
			if err := p.controls.UpdateEffects(edit); err != nil {
				t.Fatal(err)
			}
			sendLibrary(&p, 'w')
			if !p.muted || p.amp.AI.Slot != 0 || p.confirm == nil {
				t.Fatal("skipped confirmation for edited", control)
			}
			sendLibrary(&p, tea.KeyEsc)
			if p.controls.Settings() != edit || !p.ampUnsaved() {
				t.Fatal("cancel lost edits")
			}
			sendLibrary(&p, 'w')
			deliverAmp(t, &p, sendLibrary(&p, 'd'))
			if p.amp.Next == nil || !p.amp.Next.Mono.Muted() || p.amp.AI.Slot != 1 || p.amp.AI.baseline != p.amp.Next.Mono.Settings() {
				t.Fatal("wrong baseline after muted reload")
			}
		})
	}
}

func TestAISavedAmpNarrow(t *testing.T) {
	dir := stageAI(t)
	c, err := library.ScanConfig(config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	base := toneplan.PlanSpec{Version: 5, Amp: toneplan.Search(c, toneplan.Query{}).Assets[0].Ref, Controls: &toneplan.AmpControls{GainDB: -12, LevelTrim: true, Presence: 6, Resonance: -6}}
	base.Amp.Role = "amp_cab"
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if r := toneplan.Evaluate(c, []toneplan.PlanSpec{base}, true); r.Batch == "" {
		t.Fatal(r.Code)
	}
	p := ampPanel(dir)
	p.width, p.height = 38, 10
	openAI(t, &p)
	panelView(t, p, "PRES+6 RES-6")
	p.amp.AI = p.chooser.ai
	p.amp.AI.Slot = 0
	panelView(t, p, "Loaded", "PRES+6 RES-6")
	p.pendingAI = "new"
	p.chooser.status = "edit_id ABCDEFGHIJKL · 30 min"
	want := []string{"New AI set", "1 Full IN+0 Goff", "Selected Loaded", "edit_id ABCDEFGHIJKL", "GAIN-12 trim ON PRES+6 RES-6", "Enter Load muted"}
	panelView(t, p, want...)
	p.held.Input = 1
	want = append(want, "CLIP PRE")
	panelView(t, p, want...)
	p.recorder = &testRecorder{}
	p.take.Err = errors.New("full")
	want = append(want, "WAV error")
	panelView(t, p, want...)
	p.chooser.aiSets.batches = append(p.chooser.aiSets.batches, toneplan.Batch{ID: "older"})
	panelView(t, p, append(want, "[ ] 1/2", "x Clear")...)
	p.noticeAI(aiNotice{revision: p.amp.aiRevision, ids: []string{"new", "older"}})
	panelView(t, p, "New AI set", "Expired", "edit_id ABCDEFGHIJKL", "WAV error", "CLIP PRE", "[ ] Choose set", "F5 Refresh", "Esc Back")
}

func TestAINextAmpTone(t *testing.T) {
	for _, tone := range []dsp.AmpTone{{Presence: -2}, {Resonance: 3}} {
		p := aiPanel(t)
		p.mute(false)
		p.amp.AI.Presets[1].Rig.Blocks[0].AmpTone = tone
		deliverAmp(t, &p, sendLibrary(&p, 'w'))
		if !p.muted || p.amp.Next == nil || !p.amp.Next.Mono.Muted() || p.amp.Next.Mono.Settings().Blocks[0].AmpTone != tone {
			t.Fatal("wrong amp tone on muted load", tone)
		}
	}
}

func TestAINextSavedAmp(t *testing.T) {
	p := aiPanel(t)
	p.mute(false)
	target := p.amp.AI.Presets[1].Rig
	target.Blocks[0].AmpGain = dsp.AmpGain{DB: 2, Compensate: true}
	deliverAmp(t, &p, sendLibrary(&p, 'w'))
	if !p.muted || p.amp.Next == nil || !p.amp.Next.Mono.Muted() || p.amp.Next.Preset.Rig.Blocks[0].AmpGain != target.Blocks[0].AmpGain {
		t.Fatal("saved GAIN needs muted load")
	}
}

func TestAINextMutedOnGateOrCombinedRise(t *testing.T) {
	for _, gate := range []bool{true, false} {
		p := aiPanel(t)
		p.mute(false)
		target := p.amp.AI.Presets[1].Rig
		if gate {
			target.Gate.Enabled = true
			target.Gate.Threshold = -48
		} else {
			target.Master.Bass = 2
			target.Blocks[0].InDB = 2
		}
		deliverAmp(t, &p, sendLibrary(&p, 'w'))
		if !p.muted || p.amp.Next == nil || !p.amp.Next.Mono.Muted() || p.amp.Next.Preset.Rig.Gate != target.Gate {
			t.Fatal(p.View().Content)
		}
	}
}

func planPath(id string) string {
	return filepath.Join(os.Getenv("XDG_CACHE_HOME"), "fretty-tone", id+".plan")
}

// Check the visible tempo without depending on its storage in the panel.
func checkAmpTempo(t *testing.T, p panel) {
	t.Helper()
	p.chooser, p.help = nil, false
	p.width, p.height = 80, 24
	panelView(t, p, "120 BPM")
}

func TestAIHistory(t *testing.T) {
	dir := stageAI(t)
	catalog, err := library.ScanConfig(config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	batches, err := toneplan.Batches()
	if err != nil {
		t.Fatal(err)
	}
	stage := func(bass int) string {
		specs := append([]toneplan.PlanSpec(nil), batches[0].Plans...)
		specs[1].Bass = bass
		r := toneplan.Evaluate(catalog, specs, true)
		if r.Batch == "" {
			t.Fatal(r)
		}
		return r.Batch
	}
	ids := []string{batches[0].ID, stage(-3), stage(-4)}
	stamp := time.Now().Add(-time.Hour)
	touch := func(id string, at time.Time) {
		if err := os.Chtimes(planPath(id), at, at); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range ids {
		touch(id, stamp.Add(time.Duration(i)*time.Minute))
	}
	p := ampPanel(dir)
	p.mute(false)
	deliverAmp(t, &p, sendLibrary(&p, 'A'))
	c := p.chooser
	cat := c.aiSets.catalog
	for step, i := range []int{2, 1, 0, 1, 2} {
		if step > 0 {
			deliverAmp(t, &p, sendLibrary(&p, []rune("[[]]")[step-1]))
		}
		checkAmpTempo(t, p)
		if c.ai.Batch != ids[i] || c.aiSets.catalog != cat || p.muted || p.amp.Next != nil {
			t.Fatal(p.View().Content)
		}
		if i == 0 && sendLibrary(&p, '[') != nil {
			t.Fatal("wrapped")
		}
		if i == 2 && sendLibrary(&p, ']') != nil {
			t.Fatal("wrapped")
		}

	}
	deliverAmp(t, &p, sendLibrary(&p, '['))
	sendLibrary(&p, tea.KeyDown)
	newID := stage(-5)
	for _, id := range append(ids, newID) {
		touch(id, stamp)
	}
	deliverAmp(t, &p, p.pollAI())
	panelView(t, p, "New AI set")
	old := sendLibrary(&p, tea.KeyF5)
	fresh := sendLibrary(&p, tea.KeyF5)
	deliverAmp(t, &p, old)
	if !c.aiScanning {
		t.Fatal("stale scan")
	}
	right := fresh().(aiResult)
	wrong := right
	wrong.batch = ids[0]
	p.finishAI(wrong)
	if !c.aiScanning {
		t.Fatal("wrong batch")
	}
	deliverAmp(t, &p, func() tea.Msg { return right })
	if c.aiSlot != 2 || c.ai.Batch != ids[1] || cat == c.aiSets.catalog || p.pendingAI != "" {
		t.Fatal(p.View().Content)
	}
	p.take.Saving = true
	if sendLibrary(&p, tea.KeyEnter) != nil || p.muted {
		t.Fatal("loaded during recording")
	}
	p.take.Saving = false
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil || p.amp.Next.Preset.Rig.Master.Bass != -3 || p.amp.AI.Batch != ids[1] || !p.muted {
		t.Fatal(p.View().Content)
	}
	other := ampPanel(dir)
	deliverAmp(t, &other, sendLibrary(&other, 'A'))
	expired := other.chooser.aiBatch
	touch(expired, stamp.Add(-25*time.Hour))
	deliverAmp(t, &other, other.pollAI())
	panelView(t, other, "Expired")
	deliverAmp(t, &other, sendLibrary(&other, tea.KeyF5))
	if sendLibrary(&other, tea.KeyEnter) != nil {
		t.Fatal("silently switched")
	}
	deliverAmp(t, &other, sendLibrary(&other, ']'))
	if other.chooser.aiBatch == expired || other.amp.Next != nil {
		t.Fatal("explicit switch failed")
	}

}

func TestAIQueueRetryAndExpiry(t *testing.T) {
	loaded := aiPanel(t)
	loaded.mute(false)
	p := ampPanel(loaded.amp.Dir)
	id := toneplan.LatestBatchID()
	dir, err := os.Open(filepath.Dir(planPath(id)))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	openAI(t, &p)
	panelView(t, p, "Queue unavailable", "Retry")
	before := loaded.controls.Settings()
	if sendLibrary(&loaded, 'w') != nil || loaded.muted || loaded.amp.AI.Slot != 0 || loaded.controls.Settings() != before || !strings.Contains(loaded.saveNotice, "Retry") {
		t.Fatal("busy queue changed the loaded sound", loaded.saveNotice)
	}
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if sendLibrary(&loaded, 'w') != nil || loaded.muted || loaded.amp.AI.Slot != 1 || loaded.controls.Settings().Master.Bass != -2 {
		t.Fatal("live retry failed", loaded.saveNotice)
	}
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
	panelView(t, p, "Only set")
	cmd := sendLibrary(&p, tea.KeyEnter)
	past := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(planPath(id), past, past); err != nil {
		t.Fatal(err)
	}
	deliverAmp(t, &p, cmd)
	for range 2 {
		panelView(t, p, "Expired")
		if sendLibrary(&p, tea.KeyEnter) != nil || p.amp.Next != nil {
			t.Fatal("loaded expired set")
		}
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
	}
}

func changeAIPlan(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(data, []byte(`"bass_db":-2`), []byte(`"bass_db":-3`), 1)
	if bytes.Equal(data, changed) {
		t.Fatal("missing bass cut")
	}
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestAIInvalidatedLoad(t *testing.T) {
	for _, change := range []string{"esc", "nam", "plan"} {
		t.Run(change, func(t *testing.T) {
			p := aiPanel(t)
			before := p.amp.AI
			p.controls.SetGains(-4, -6)
			deliverAmp(t, &p, sendLibrary(&p, 'A'))
			sendLibrary(&p, tea.KeyDown)
			cmd := sendLibrary(&p, tea.KeyEnter)
			switch change {
			case "esc":
				sendLibrary(&p, tea.KeyEsc)
			case "nam":
				if err := os.Remove(filepath.Join(p.amp.Dir, "synthetic.nam")); err != nil {
					t.Fatal(err)
				}
			case "plan":
				changeAIPlan(t, planPath(before.Batch))
			}
			deliverAmp(t, &p, cmd)
			if in, out := p.controls.GainTargets(); in != -4 || out != -6 || p.amp.Next != nil || p.amp.AI != before {
				t.Fatal(p.View().Content)
			}
		})
	}
}

func TestAISelectionAndSave(t *testing.T) {
	for _, size := range [][2]int{{38, 10}, {80, 24}} {
		p := aiPanel(t)
		p.width, p.height = size[0], size[1]
		p.amp.RigDir = t.TempDir()
		p.take.Saving = true
		sendLibrary(&p, 'w')
		if p.amp.AI.Slot != 0 {
			t.Fatal("switched while saving recording")
		}
		p.take.Saving = false
		p.name = strings.Repeat("長い音色", 20)
		sendLibrary(&p, 'b')
		deliverAmp(t, &p, sendLibrary(&p, 'A'))
		p.chooser.ai.Labels[0] = "1 " + p.name
		p.chooser.ai.Labels[1] = "2 " + p.name
		panelView(t, p, "Loaded: 長い音色", "Bypass", "Muted", "Selected Loaded", "Enter Load muted", "F5", "Esc")
		sendLibrary(&p, tea.KeyDown)
		view := ansi.Strip(panelView(t, p, "› 2 ", "Selected", "Amp+Cab", "Gate", "-2", "dB"))
		if strings.Contains(view, "Selected Loaded") || p.amp.AI.Slot != 0 {
			t.Fatal(view)
		}
		sendLibrary(&p, tea.KeyEsc)
		sendLibrary(&p, 'b')
		panelView(t, p, "AI trial 1/2", "s Save Rig", "w Next AI")
		sendLibrary(&p, tea.KeyRight)
		panelView(t, p, "AI edited 1/2")
		sendLibrary(&p, 's')
		applyPackMessage(&p, tea.PasteMsg{Content: "試奏"})
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		panelView(t, p, "Saved 試奏.json")
		sendLibrary(&p, 's')
		panelView(t, p, "Overwrite Rig?", "試奏.json", "y Overwrite")
		sendLibrary(&p, tea.KeyEsc)
		sendLibrary(&p, 'w')
		if p.hasSavedRig() || strings.Contains(panelView(t, p, "AI edited 2/2"), "試奏") {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, 's')
		applyPackMessage(&p, tea.PasteMsg{Content: "試奏"})
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		if strings.Contains(panelView(t, p, "File exists"), "Saved 試奏") {
			t.Fatal(p.View().Content)
		}
	}
}

// Rig files may spell a hash in upper case; it names the same asset.
func TestSameAssetsIgnoresHashCase(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	preset := func(h string) config.Preset {
		return config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{{Kind: "nam", SHA256: h}}}}
	}
	if !sameAssets(preset(hash), preset(strings.ToUpper(hash))) || sameAssets(preset(hash), preset(strings.Repeat("cd", 32))) {
		t.Fatal("hash comparison")
	}
}

func TestAINextRechecksReceiptBeforeLiveChange(t *testing.T) {
	p := aiPanel(t)
	p.mute(false)
	before := p.controls.Settings()
	if err := os.WriteFile(p.amp.AI.Presets[1].Rig.Blocks[0].File+".credit", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if sendLibrary(&p, 'w') != nil || p.amp.AI.Slot != 0 || p.controls.Settings() != before || p.muted || !strings.Contains(p.saveNotice, "Assets changed") {
		t.Fatal(p.View().Content)
	}
}

func TestAINextRechecksBatchBeforeLiveChange(t *testing.T) {
	for _, change := range []string{"expired", "changed", "removed"} {
		t.Run(change, func(t *testing.T) {
			p := aiPanel(t)
			p.mute(false)
			before := p.controls.Settings()
			path := planPath(p.amp.AI.Batch)
			switch change {
			case "expired":
				past := time.Now().Add(-25 * time.Hour)
				if err := os.Chtimes(path, past, past); err != nil {
					t.Fatal(err)
				}
			case "changed":
				changeAIPlan(t, path)
			case "removed":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if sendLibrary(&p, 'w') != nil || p.amp.AI.Slot != 0 || p.controls.Settings() != before || p.muted || !strings.Contains(p.saveNotice, "Refresh") {
				t.Fatal(p.View().Content)
			}
		})
	}
}

func TestAINextFXReloadsMuted(t *testing.T) {
	p := aiPanel(t)
	p.mute(false)
	delay := dsp.Delay{Enabled: true, TimeMS: 380, Feedback: .25, Mix: .18}
	p.amp.AI.Presets[1].Rig.FX.Delay = delay
	deliverAmp(t, &p, sendLibrary(&p, 'w'))
	if !p.muted || p.amp.Next == nil || !p.amp.Next.Mono.Muted() || p.amp.Next.Mono.Settings().FX.Delay != delay {
		t.Fatal(p.View().Content)
	}
	room := dsp.Block{Kind: "ir", Role: "room", Mix: .1}
	a, b := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{room}}}, config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{room}}}
	b.Rig.Blocks[0].Mix = .2
	if liveRiseOK(a, b, 0) {
		t.Fatal("room mix skipped muted reload")
	}
}

func TestTonesAIWithEffects(t *testing.T) {
	dir := stageAI(t)
	cfg := config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ref := toneplan.Search(c, toneplan.Query{}).Assets[0].Ref
	ref.Role = "amp_cab"
	f := dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 380, Feedback: .25, Mix: .18},
		Drive:   dsp.Drive{Enabled: true, GainDB: 8, LevelDB: -9, Mix: 60, ToneHz: 4600, TightHz: 100},
		Tremolo: dsp.Tremolo{Enabled: true, Rate: 4, Depth: 30, Shape: 20}}
	plan := toneplan.PlanSpec{Version: 4, Amp: ref, FX: &toneplan.Effects{FX: f}}
	if r := toneplan.Evaluate(c, []toneplan.PlanSpec{plan}, true); r.Batch == "" {
		t.Fatal(r)
	}
	p := ampPanel(dir)
	p.width, p.height = 80, 24
	openAI(t, &p)
	panelView(t, p, "DLY 380ms", "Amp+Cab", "FB25.0%", "HP100", "4.00Hz", "DRV", "TRM")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if p.amp.Next == nil || !p.muted || p.amp.Next.Mono.Settings().FX.WithDefaults() != f.WithDefaults() {
		t.Fatal(p.View().Content)
	}
	desc := strings.Join(describePreset(p.amp.Next.Preset), " ")
	if !strings.Contains(desc, "Digital Delay") || !strings.Contains(desc, "380ms") {
		t.Fatal(desc)
	}
}

func TestShareAI(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	p := aiPanel(t)
	e := p.controls.Settings()
	e.Master.Middle = 2
	if err := p.controls.UpdateEffects(e); err != nil {
		t.Fatal(err)
	}
	openAI(t, &p)
	sendLibrary(&p, tea.KeyDown)
	before := p.controls.Muted()
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	if !strings.Contains(p.chooser.status, "edit_id ") || p.controls.Settings() != e || p.controls.Muted() != before || p.amp.AI.Slot != 0 {
		t.Fatal(p.chooser.status)
	}
	id := strings.Fields(p.chooser.status)[1]
	if len(id) != 12 {
		t.Fatal(id)
	}
	deliverAmp(t, &p, sendLibrary(&p, 'x'))
	if p.chooser.status != "MCP edit cleared" {
		t.Fatal(p.chooser.status)
	}
	p.input++
	if cmd := sendLibrary(&p, 'y'); cmd != nil || !strings.Contains(p.chooser.status, "trims") {
		t.Fatal(p.chooser.status)
	}
}

func TestShareAIOrder(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	p := aiPanel(t)
	openAI(t, &p)
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	late := sendLibrary(&p, 'y')
	if late == nil {
		t.Fatal(p.chooser.status)
	}
	sendLibrary(&p, tea.KeyEsc)
	openAI(t, &p)
	clearCmd := sendLibrary(&p, 'x')
	if clearCmd == nil || sendLibrary(&p, 'y') != nil {
		t.Fatal("a pending clear must take precedence")
	}
	deliverAmp(t, &p, clearCmd)
	if msg := late(); msg != nil || p.chooser.status != "MCP edit cleared" {
		t.Fatal(msg, p.chooser.status)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_DATA_HOME"), "fretty", "feedback", "selected.json")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	p.amp.Audio.AutoNAMDBu = new(6.)
	e := p.controls.Settings()
	e.Blocks[0].AmpGain.DB = 2
	e.Blocks[0].AmpGain.Compensate = true
	e.Blocks[0].AmpTone = dsp.AmpTone{Presence: -2, Resonance: 3}
	want := toneplan.AmpControls{GainDB: 2, LevelTrim: true, Presence: -2, Resonance: 3}
	for _, gain := range []int{0, -2} {
		e.Blocks[0].InDB = gain
		if err := p.controls.UpdateEffects(e); err != nil {
			t.Fatal(err)
		}
		deliverAmp(t, &p, sendLibrary(&p, 'y'))
		var snapshot struct {
			ID   string
			Plan toneplan.PlanSpec
		}
		data, err := os.ReadFile(filepath.Join(os.Getenv("XDG_DATA_HOME"), "fretty", "feedback", "selected.json"))
		if err != nil || json.Unmarshal(data, &snapshot) != nil || len(snapshot.ID) != 12 || !strings.HasPrefix(p.chooser.status, "edit_id "+snapshot.ID+" ") ||
			snapshot.Plan.Version != 5 || snapshot.Plan.Gain != gain || snapshot.Plan.Controls == nil || *snapshot.Plan.Controls != want {
			t.Fatal("shared GAIN changed Auto NAM eligibility", err, p.chooser.status)
		}
	}
}
