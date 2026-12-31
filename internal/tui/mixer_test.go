package tui

import (
	"encoding/binary"
	"math"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

func TestLibraryMixer(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	b := p.browser
	keys := func(seq ...rune) {
		for _, k := range seq {
			sendLibrary(&p, k)
		}
	}
	for _, k := range "wdw" {
		keys('c')
		if !strings.Contains(b.status, "branches") {
			t.Fatal("accepted an incomplete split", b.status)
		}
		keys(k)
	}
	if !strings.Contains(p.View().Content, "c Mix") {
		t.Fatal(p.View().Content)
	}
	keys('c')
	view := p.View().Content
	if !strings.Contains(view, "Auto Align") || !strings.Contains(view, "Esc") {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	keys(tea.KeyRight, tea.KeyDown, '+', tea.KeyTab, tea.KeyDown, tea.KeyRight, tea.KeyDown, tea.KeyRight,
		tea.KeyDown, tea.KeyLeft, tea.KeyDown, '+', tea.KeyDown, tea.KeyRight, tea.KeyEnter)
	want := dsp.Mixer{Left: dsp.Lane{Pan: -99, DelaySamples: 48}, Right: dsp.Lane{Pan: 100, Solo: true, Invert: true}, Balance: -1, Spread: 10, AutoAlign: true}
	check := func() {
		t.Helper()
		if got := b.draft.Preset.Rig.Mixer; got == nil || *got != want {
			t.Fatalf("mixer = %+v", got)
		}
	}
	check()
	keys('c', tea.KeyRight, tea.KeyEsc, 'c', tea.KeyEnter, 'u')
	if b.draft.Preset.Rig.Mixer != nil {
		t.Fatal("cancel or unchanged mixer polluted history")
	}
	b.draft.Undo(true)
	check()
	keys('c', '0', tea.KeyEnter)
	if b.draft.Preset.Rig.Mixer != nil {
		t.Fatal("reset retained mixer")
	}
	keys('u')
	check()
	if err := library.SaveAs(s.Dir, "mix.json", b.draft.Preset); err != nil {
		t.Fatal(err)
	}
	q, err := config.LoadRig(filepath.Join(s.Dir, "mix.json"))
	if err != nil || q.Rig.Mixer == nil || *q.Rig.Mixer != want {
		t.Fatal("mixer round trip", err)
	}
	cmd := sendLibrary(&p, 'v')
	if cmd == nil {
		t.Fatal("missing preview")
	}
	p.Update(cmd())
	if s.Next == nil || s.Next.Preset.Rig.Mixer == nil || *s.Next.Preset.Rig.Mixer != want || s.Return == nil || s.Return.Preset.Rig.Mixer != nil {
		t.Fatal("preview or backup")
	}
}

func TestLibraryLiveMixer(t *testing.T) {
	base, s := livePanel(t, true)
	d := &base.browser.draft
	for _, k := range "wdw" {
		if err := d.Apply(string(k), library.Entry{}); err != nil {
			t.Fatal(err)
		}
	}
	mix := dsp.DefaultMixer()
	mix.Right.DelaySamples = 4799
	mix.AutoAlign = true
	d.Preset.Rig.Mixer = new(mix)
	ready, err := library.Prepare(d.Preset)
	if err != nil {
		t.Fatal(err)
	}
	p := sessionPanel(ready, s)
	old := p.controls
	for _, k := range "ugc" {
		sendLibrary(&p, k)
	}
	if view := p.View().Content; !strings.Contains(view, "Live") || !strings.Contains(view, "Delay/Solo first") {
		t.Fatal(view)
	}
	for _, k := range []rune{tea.KeyTab, tea.KeyRight, tea.KeyDown, '+', 'p', 'v', tea.KeyEnter} {
		if sendLibrary(&p, k) != nil {
			t.Fatal("unexpected command while editing")
		}
	}
	want := mix
	want.Right.DelaySamples = 4800
	if p.muted || p.controls != old || s.Next != nil || *p.currentPreset().Rig.Mixer != mix || *p.browser.draft.Preset.Rig.Mixer != want {
		t.Fatal("edit leaked into live state or exceeded mixer limits")
	}
	sendLibrary(&p, 'u')
	if *p.browser.draft.Preset.Rig.Mixer != mix {
		t.Fatal("mutated undo snapshot")
	}
	sendLibrary(&p, 'c')
	if sendLibrary(&p, 'c') != nil || !strings.Contains(p.View().Content, "Mute before checking") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'm')
	if !p.muted || !p.controls.Muted() {
		t.Fatal("mute blocked")
	}
	if sendLibrary(&p, 'q') == nil || !p.quitting {
		t.Fatal("quit blocked")
	}
}

func TestLibraryMixerExplicitDefaults(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	b := p.browser
	b.visible = true
	for _, k := range "wdw" {
		sendLibrary(&p, k)
	}
	// A Rig loaded with "mixer": {} has explicit default routing.
	q := library.Clone(b.draft.Preset)
	q.Rig.Mixer = new(dsp.DefaultMixer())
	b.draft = library.Draft{Preset: q}
	keys := func(seq ...rune) {
		for _, k := range seq {
			sendLibrary(&p, k)
		}
	}
	keys('c', tea.KeyEnter, 'c', '0', tea.KeyEsc)
	if p.quitting || b.draft.Preset.Rig.Mixer == nil {
		t.Fatal("unchanged or canceled edit removed explicit mixer")
	}
	keys('c', '0', tea.KeyEnter)
	if b.draft.Preset.Rig.Mixer != nil {
		t.Fatal("explicit reset kept the default mixer")
	}
	keys('u')
	if m := b.draft.Preset.Rig.Mixer; m == nil || *m != dsp.DefaultMixer() {
		t.Fatal("undo did not restore explicit mixer")
	}
	b.draft.Undo(true)
	keys('c', '0', tea.KeyEnter, 'u')
	if b.draft.Preset.Rig.Mixer == nil {
		t.Fatal("reset of absent mixer polluted history")
	}
}

func TestLibraryMixerCheck(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	p, _ := testLibrary(t)
	for _, k := range "iwdwc" {
		sendLibrary(&p, k)
	}
	b := p.browser
	sendLibrary(&p, tea.KeyTab)
	old := sendLibrary(&p, 'c')
	if old == nil || !strings.Contains(p.View().Content, "Measuring") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	cmd := sendLibrary(&p, 'c')
	applyPackMessage(&p, old())
	if !b.mixer.check.loading {
		t.Fatal("accepted a stale result")
	}
	applyPackMessage(&p, cmd())
	view := p.View().Content
	if !strings.Contains(view, "InvR") || !strings.Contains(view, "Enter Use") || !strings.Contains(view, "Mono dB") {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	sendLibrary(&p, 'b')
	for _, want := range []string{"Mono dB", "1200–3000", "b Summary", "row 1/4"} {
		if !strings.Contains(p.View().Content, want) {
			t.Fatal(p.View().Content)
		}
	}
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyDown)
	if !strings.Contains(p.View().Content, "row 3/4") || !strings.Contains(p.View().Content, "deepest") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEnter)
	if b.draft.Preset.Rig.Mixer != nil || b.mixer.check != nil || !b.mixer.mix.Right.Invert {
		t.Fatal("adoption must stay in editor")
	}
	sendLibrary(&p, tea.KeyEnter)
	if m := b.draft.Preset.Rig.Mixer; m == nil || !m.Right.Invert || m.Left.Invert {
		t.Fatal(m)
	}
	sendLibrary(&p, 'u')
	if b.draft.Preset.Rig.Mixer != nil {
		t.Fatal("undo")
	}
	sendLibrary(&p, 'c')
	applyPackMessage(&p, sendLibrary(&p, 'd')())
	if !strings.Contains(p.View().Content, "select-di") {
		t.Fatal(p.View().Content)
	}
	w, err := recording.NewDI()
	if err != nil {
		t.Fatal(err)
	}
	var block [1024 * 4]byte
	binary.NativeEndian.PutUint32(block[:], math.Float32bits(.25))
	path, err := w.Finish(w.WriteBlock(block[:]), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := recording.SelectDI(path); err != nil {
		t.Fatal(err)
	}
	p.width = 60
	applyPackMessage(&p, sendLibrary(&p, 'd')())
	if view := p.View().Content; !strings.Contains(view, "DI · 1x") || !strings.Contains(view, "Clips") || b.mixer.check.rows[0].LUFS != nil {
		t.Fatal(view)
	}
	sendLibrary(&p, tea.KeyEsc)
	if b.mixer == nil || b.mixer.check != nil || b.mixer.mix != dsp.DefaultMixer() {
		t.Fatal("cancel changed controls")
	}
}
