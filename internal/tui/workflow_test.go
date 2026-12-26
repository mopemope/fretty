package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestNumericWorkflow(t *testing.T) {
	p := dirtyAmp(t)
	coarse := tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}
	before := p.input
	applyPackMessage(&p, coarse)
	if p.input != before+5 {
		t.Fatal(p.input)
	}
	commandKey(&p, 'z')
	if p.input != before {
		t.Fatal("grouped adjustment")
	}
	showKeys(&p, 'u')
	applyPackMessage(&p, coarse)
	if p.input != before || p.muted {
		t.Fatal("live coarse edit")
	}
	showKeys(&p, '=', 'q', 'u', '1', tea.KeyEnter)
	if p.quitting || p.number == nil || p.number.text != "" {
		t.Fatal("typing leaked")
	}
	showKeys(&p, 'm', '9', '9', '9', tea.KeyEnter)
	if p.input != before || p.number == nil {
		t.Fatal("out of range")
	}
	showKeys(&p, tea.KeyEsc, '=', '-', '3', tea.KeyEnter)
	if p.input != -3 || !p.muted {
		t.Fatal("entry")
	}
	showKeys(&p, tea.KeyF5, tea.KeyDown, tea.KeyDown, tea.KeyDown, '=', '2', '5', '.', '5', tea.KeyEnter)
	if p.controls.Settings().FX.Delay.Feedback != .255 {
		t.Fatal(p.controls.Settings().FX)
	}
	applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModCtrl})
	if p.controls.Settings().FX.Delay.Feedback != .256 {
		t.Fatal("fine")
	}
	sendLibrary(&p, '=')
	applyPackMessage(&p, tea.BlurMsg{})
	if p.number != nil || p.inputNotice == "" {
		t.Fatal("focus")
	}
}

func TestToneUsageWorkflow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	a, b := namChoice{"private_a.nam", "a"}, namChoice{"private_b.nam", "b"}
	var port AmpPort
	h := &port.tones
	h.restore()
	c := &chooser{history: h, entries: []searchableNAM{{a, "lead"}, {b, "lead b"}}, selected: b, scanned: true, query: "lead"}
	c.changeOrder("f")
	c.changeOrder("s")
	if c.matches != 1 || c.visible[0] != b {
		t.Fatal("favorite")
	}
	c.rememberTone()
	if h.selected != b || h.query != "lead" {
		t.Fatal(h)
	}
	h.pending = a
	port.RestoreAmpEdits()
	p := ampPanel("")
	p.attachAmp(&port)
	if len(h.Recent) != 0 {
		t.Fatal("failed load counted")
	}
	h.used(a)
	h.used(a)
	h.used(b)
	c.changeOrder("s")
	if c.visible[0] != b || c.matches != 2 {
		t.Fatal("recent")
	}
	c.changeOrder("s")
	if c.visible[0] != a || !h.save() {
		t.Fatal("frequent")
	}
	var restored toneHistory
	restored.restore()
	if !restored.Favorites[b.identity()] || restored.Usage[a.identity()] != 2 {
		t.Fatal(restored)
	}
	data, err := os.ReadFile(filepath.Join(dir, "fretty", "tone-usage.json"))
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatal("raw path saved", err)
	}
}

func TestToneUsageMerge(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	x, y := namChoice{"a.nam", "a"}, namChoice{"b.nam", "b"}
	var a, b toneHistory
	a.restore()
	b.restore()
	favorite := func(h *toneHistory, choice namChoice) {
		c := chooser{history: h, selected: choice}
		c.changeOrder("f")
	}
	favorite(&a, x)
	b.used(y)
	if !b.save() || !b.Favorites[x.identity()] {
		t.Fatal("usage dropped a concurrent favorite")
	}
	a.used(x)
	a.used(y)
	b.used(y)
	b.used(x)
	favorite(&a, x) // remove while B still sees the favorite
	favorite(&b, y)
	var got toneHistory
	got.restore()
	if got.Favorites[x.identity()] || !got.Favorites[y.identity()] ||
		got.Usage[x.identity()] != 2 || got.Usage[y.identity()] != 3 ||
		!slices.Equal(got.Recent, []string{x.identity(), y.identity()}) {
		t.Fatal("lost removal, usage or recency", got.toneStats)
	}
}

func TestToneUsageRetry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	var h toneHistory
	h.restore()
	x := namChoice{"a.nam", "a"}
	h.used(x)
	path := filepath.Join(dir, "fretty", "tone-usage.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	c := chooser{history: &h, selected: x}
	c.changeOrder("f")
	if data, err := os.ReadFile(path); err != nil || string(data) != "{" || !strings.Contains(c.status, "Cannot save") {
		t.Fatal("overwrote unreadable history", err, c.status)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if !h.save() || !h.save() {
		t.Fatal("retry failed")
	}
	var got toneHistory
	got.restore()
	if !got.Favorites[x.identity()] || got.Usage[x.identity()] != 1 {
		t.Fatal("retry dropped or duplicated changes", got.toneStats)
	}
}

func TestToneUsageConcurrent(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var histories [2]toneHistory
	for i := range histories {
		h := &histories[i]
		h.restore()
		for j := range 18 {
			h.used(namChoice{fmt.Sprintf("%d-%d.nam", i, j), "test"})
		}
	}
	var writers sync.WaitGroup
	for i := range histories {
		writers.Go(func() { histories[i].save() })
	}
	writers.Wait()
	// A busy lock leaves that session's increments pending for retry.
	for i := range histories {
		if !histories[i].save() {
			t.Fatal("retry failed")
		}
	}
	var got toneHistory
	got.restore()
	if len(got.Recent) != 32 || len(got.Usage) != 36 {
		t.Fatal("lost concurrent updates or exceeded recent limit", got.toneStats)
	}
	for _, count := range got.Usage {
		if count != 1 {
			t.Fatal("duplicate after retry", count)
		}
	}
}

func TestStatusExpiry(t *testing.T) {
	p := ampPanel("")
	p.successNotice("Saved Rig")
	p.noticeDeadline = time.Now().Add(-time.Second)
	applyPackMessage(&p, meterTick{})
	if p.saveNotice != "" {
		t.Fatal("stale notice")
	}
	p.successNotice("Loaded NAM")
	p.failureNotice("Load failed")
	p.noticeDeadline = time.Now().Add(-time.Second)
	applyPackMessage(&p, meterTick{})
	if !strings.Contains(p.noticeRow(), "× Load failed") {
		t.Fatal(p.saveNotice)
	}
}
