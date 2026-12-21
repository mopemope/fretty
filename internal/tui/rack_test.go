package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestRackCache(t *testing.T) {
	p := ampPanel("")
	p.width, p.height = 80, 40
	p.hasEffects, p.name = true, "Clean"
	check := func() string {
		t.Helper()
		cold := p
		cold.rackCache = nil
		want := cold.View().Content
		if got := p.View().Content; got != want {
			t.Fatalf("stale rack\n%s\nwant\n%s", got, want)
		}
		return want
	}
	before := check()
	rendered := p.rackCache.Load()
	p.current = dsp.Peaks{Input: .4, Output: 1}
	p.held = p.current
	after := check()
	if rendered == nil || p.rackCache.Load() != rendered || before == after || !strings.Contains(after, "CLIP") {
		t.Fatal("expected fresh meters and the same cards", after)
	}
	p.mute(false)
	check()
	p.input++
	check()
	p.name = "日本語のアンプ"
	check()
	p.controls.SetBypass(true)
	check()
	p.width = 56
	check()
	p.width = 45
	check()
	p.width = 80
	check()

	p, _ = testLibrary(t)
	p.width, p.height = 80, 40
	check()
	edit := p.controls.Settings()
	edit.Blocks[0].Mix = .25
	if err := p.controls.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	check()

	p = newDemo()
	p.width, p.height = 80, 40
	check()
	p.demoStages[0].Bypass = true
	check()
	p.demoPedals = []string{"Drive", "Boost"}
	check()
	p.stageMix = stageMixFocus{active: true, chain: true}
	check()
	p.stageMix.row++
	check()
}

func TestRackCacheOwnership(t *testing.T) {
	p := newDemo()
	cold := p
	cold.rackCache = nil
	stages := []rackStage{stageCard("AMP", "Clean", false, ampSwitch)}
	want := cold.stageRow(54, stages)
	for range 2 {
		rows := p.stageRow(54, stages)
		rows[0] = "changed"
		if !slices.Equal(p.stageRow(54, stages), want) {
			t.Fatal("caller changed cached rows")
		}
	}
	stages[0].colorIndex = pedalSwitch
	if !slices.Equal(p.stageRow(54, stages), cold.stageRow(54, stages)) {
		t.Fatal("stale palette")
	}
}
