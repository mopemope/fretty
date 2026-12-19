package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/toneplan"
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
