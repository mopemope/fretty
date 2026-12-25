package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestFXPages(t *testing.T) {
	rig, _ := testLibrary(t)
	amp := dirtyAmp(t)
	sendHistoryKey(&amp, 'z')
	for _, p := range []panel{rig, amp} {
		p.markAmpClean()
		key := func(k rune) { sendLibrary(&p, k) }
		key(tea.KeyF1)
		key(tea.KeyF5)
		panelView(t, p, "Digital Delay", "Delay  OFF")
		key(tea.KeyLeft)
		if p.ampUnsaved() {
			t.Fatal("opening initialized settings")
		}
		key(tea.KeyRight)
		panelView(t, p, "Delay  ON", "Unsaved")
		sendHistoryKey(&p, 'z')
		if p.ampUnsaved() || p.controls.Settings().FX != (dsp.FX{}) {
			t.Fatal("undo")
		}
		sendHistoryKey(&p, 'y')
		key(tea.KeyLeft)
		if p.ampUnsaved() || len(p.saveChanges()) != 0 {
			t.Fatal("default off marked unsaved")
		}
		key(tea.KeyRight)
		key(tea.KeyDown)
		for range 3 {
			key(tea.KeyRight)
		}
		key(tea.KeyDown)
		panelView(t, p, "375.0 ms @ 120 BPM")
		p.click.BPM = 100
		p.syncRhythm()
		panelView(t, p, "450.0 ms @ 100 BPM")
		key(tea.KeyF5)
		key('j')
		key(tea.KeyRight)
		key(tea.KeyDown)
		key(tea.KeyLeft)
		panelView(t, p, "Threshold  -19 dB")
		key('e')
		key(tea.KeyRight)
		p.width, p.height = 80, 24
		panelView(t, p, "Chorus  ON", "Depth  40%", "Rate  0.8 Hz")
		key(tea.KeyEsc)
		v := p.controls.Settings().FX
		if p.page != 0 || !v.Delay.Enabled || !v.Compressor.Enabled || !v.Chorus.Enabled || v.Delay.Sync != "1/8." || p.ampSnapshot().Rig.FX != v || len(p.saveChanges()) < 5 {
			t.Fatal(v, p.saveChanges())
		}
	}
}

func TestCompressorHistoryGain(t *testing.T) {
	var off, cut, boost ampState
	cut.edit.FX.Compressor = dsp.Compressor{Enabled: true, Makeup: -12}
	boost.edit.FX.Compressor = dsp.Compressor{Enabled: true, Makeup: 12}
	if !cut.raisesGain(&off) || !off.raisesGain(&boost) || boost.raisesGain(&off) || off.raisesGain(&cut) {
		t.Fatal("makeup bypass gain not accounted for")
	}
}

func TestFXMinimumAndSavedTime(t *testing.T) {
	a := dsp.FX{Delay: dsp.Delay{TimeMS: 1}, Chorus: dsp.Chorus{Rate: .1}}
	b := a
	editor{page: delayPage, field: 2}.fxParameter(&b, -1)
	editor{page: chorusPage, field: 1}.fxParameter(&b, -1)
	if a != b {
		t.Fatal("minimum step reset an effect", b)
	}
	a.Delay.Sync, b.Delay.Sync = "1/4", "1/4"
	b.Delay.TimeMS = 2
	var changes saveChanges
	changes.fx(a, b)
	if len(changes) != 1 || !strings.Contains(changes[0], "1 ms → 2 ms") {
		t.Fatal(changes)
	}
}

func TestDemoFX(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	keys := func(keys ...rune) {
		t.Helper()
		for _, k := range keys {
			if sendLibrary(&p, k) != nil {
				t.Fatal("unexpected IO")
			}
		}
	}
	keys(tea.KeyF5)
	panelView(t, p, "Digital Delay", "Delay  OFF")
	keys(tea.KeyRight)
	panelView(t, p, "Delay  ON", "Unsaved")
	sendHistoryKey(&p, 'z')
	if p.ampUnsaved() {
		t.Fatal("undo did not restore clean demo")
	}
	sendHistoryKey(&p, 'y')
	keys(tea.KeyDown, tea.KeyDown, '=', '4', '0', '0', tea.KeyEnter)
	keys(tea.KeyF5, tea.KeyRight, tea.KeyF5, tea.KeyRight, tea.KeyEsc)
	want := p.ampState().edit.FX
	if !want.Delay.Enabled || want.Delay.TimeMS != 400 || !want.Compressor.Enabled || !want.Chorus.Enabled || len(p.saveChanges()) < 4 {
		t.Fatal(want, p.saveChanges())
	}
	keys('S', 'F', 'X', tea.KeyEnter, 'o', tea.KeyEnter)
	if p.ampState().edit.FX != (dsp.FX{}) {
		t.Fatal("FX leaked into standalone NAM")
	}
	keys(tea.KeyF5)
	panelView(t, p, "Delay  OFF")
	keys(tea.KeyEsc, 'o', tea.KeyEnd, tea.KeyEnter)
	if p.ampUnsaved() || p.ampState().edit.FX != want || p.controls.Settings().FX != (dsp.FX{}) {
		t.Fatal("demo recall or dry meter state", p.ampState().edit.FX)
	}
}

func TestDemoFXLimits(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	for _, key := range []rune{tea.KeyF5, tea.KeyDown, tea.KeyDown} {
		sendLibrary(&p, key)
	}
	if p.applyNumber("1501", 0) == "" || p.ampUnsaved() {
		t.Fatal("invalid time changed the demo")
	}
	if err := p.applyNumber("1500", 0); err != "" {
		t.Fatal(err)
	}
	sendLibrary(&p, tea.KeyRight)
	if p.demoFX.Delay.TimeMS != 1500 || p.editNotice == "" {
		t.Fatal("arrow exceeded delay limit")
	}
	sendHistoryKey(&p, 'z')
	if p.ampUnsaved() {
		t.Fatal("rejected step entered undo history")
	}
}
