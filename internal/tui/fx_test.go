package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestWideTremoloPath(t *testing.T) {
	p := dirtyAmp(t)
	p.width, p.height = 100, 40
	showKeys(&p, 'm', tea.KeyF5, '4', tea.KeySpace, '5', tea.KeySpace, tea.KeyEsc)
	panelView(t, p, "Drive", "Tremolo→EQ")
}

func TestTremoloControls(t *testing.T) {
	p := dirtyAmp(t)
	p.width, p.height = 38, 10
	showKeys(&p, 'm', tea.KeyF5, '5', tea.KeySpace, tea.KeyDown, tea.KeyRight, tea.KeyDown, tea.KeyRight, tea.KeyDown, tea.KeyRight)
	d := dsp.Tremolo{Enabled: true, Rate: 4.1, Depth: 41, Shape: 1}
	if p.controls.Settings().FX.Tremolo != d || p.ampSnapshot().Rig.FX.Tremolo != d {
		t.Fatal("controls")
	}
	showKeys(&p, 'w')
	panelView(t, p, "TREMOLO", "4.10 Hz")
	showKeys(&p, tea.KeyEsc, 'a', tea.KeyUp, tea.KeyHome, 'a')
	if p.controls.Settings().FX.Tremolo != d {
		t.Fatal("A/B")
	}
	showKeys(&p, tea.KeyEsc, 'B', '5')
	panelView(t, p, "Tremolo", "4.10Hz")
	showKeys(&p, tea.KeyEsc)
	applyPackMessage(&p, tea.KeyPressMsg{Code: '5', Mod: tea.ModAlt})
	if p.controls.Settings().FX.Tremolo.Enabled {
		t.Fatal("live switch")
	}
}

func TestDriveControls(t *testing.T) {
	p := dirtyAmp(t)
	p.width, p.height = 38, 10
	showKeys(&p, 'm', tea.KeyF5, '4', tea.KeySpace, tea.KeyDown, tea.KeyRight, tea.KeyDown, tea.KeyRight)
	d := p.controls.Settings().FX.Drive
	if !d.Enabled || d.GainDB != 13 || d.ToneHz != 5100 || p.ampSnapshot().Rig.FX.Drive != d {
		t.Fatal(d)
	}
	showKeys(&p, 'w')
	panelView(t, p, "SOFT CLIP")
	showKeys(&p, tea.KeyEsc, 'a', tea.KeyDown, tea.KeyDown, tea.KeyHome, 'u')
	if p.controls.Settings().FX.Drive.Mix != 0 {
		t.Fatal("mix")
	}
	showKeys(&p, 'a')
	if p.controls.Settings().FX.Drive.Mix != 0 {
		t.Fatal("unconfirmed gain change")
	}
	showKeys(&p, 'a')
	if p.controls.Settings().FX.Drive != d {
		t.Fatal("A/B")
	}
	showKeys(&p, tea.KeyEsc)
	for i := range 2 {
		applyPackMessage(&p, tea.KeyPressMsg{Code: '4', Mod: tea.ModAlt})
		if p.controls.Settings().FX.Drive.Enabled != (i == 0) {
			t.Fatal("live switch", i)
		}
	}
}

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

func TestFXBoard(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	showKeys(&p, tea.KeyF5, tea.KeyDown, tea.KeyDown, tea.KeySpace)
	panelView(t, p, "› DIGITAL DELAY", "COMPRESSOR", "CHORUS", "Delay  ON", "Space", "350 ms", "● ON")
	if p.field != 2 || !p.demoFX.Delay.Enabled {
		t.Fatal("toggle moved focus or failed")
	}
	m, _ := p.Update(tea.KeyPressMsg{Code: tea.KeySpace, IsRepeat: true})
	p = m.(panel)
	if !p.demoFX.Delay.Enabled {
		t.Fatal("repeat toggled FX")
	}
	sendHistoryKey(&p, 'z')
	if p.ampUnsaved() {
		t.Fatal("toggle undo")
	}
	sendHistoryKey(&p, 'y')
	showKeys(&p, tea.KeyUp, tea.KeyRight, tea.KeyRight, tea.KeyRight, tea.KeyDown, tea.KeyLeft, '=')
	panelView(t, p, "375.0 ms @ 120 BPM", "Sync OFF to edit")
	showKeys(&p, tea.KeyEsc)
	panelView(t, p, "DLY ON", "CMP OFF", "CHO OFF")
	p.width, p.height = 60, 16
	panelView(t, p, "DLY● CMP○ CHO○")
	p.width, p.height = 38, 40
	p.demoFX.Drive = dsp.Drive{Enabled: true, ToneHz: 5000, Mix: 100}
	panelView(t, p, "DRV●")
	p.demoFX.Drive = dsp.Drive{}
	p.width, p.height = 80, 24
	commandKey(&p, 'k')
	showKeys(&p, []rune("delay time")...)
	panelView(t, p, "375.0 ms")
}

func TestFXBoardSizes(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5)
	for _, size := range [][2]int{{38, 10}, {60, 16}, {80, 24}, {100, 28}, {120, 32}, {160, 44}} {
		p.width, p.height = size[0], size[1]
		for i := range fxNames {
			showKeys(&p, tea.KeySpace)
			panelView(t, p, "PRE", "POST", []string{"Delay  ON", "Compressor  ON", "Chorus  ON", "Drive  ON", "Tremolo  ON"}[i])
			if p.width >= 80 {
				panelView(t, p, "● ON", "○ OFF")
			}
			if p.width >= 100 {
				panelView(t, p, "CURRENT", "BASELINE")
			}
			showKeys(&p, tea.KeySpace, tea.KeyF5)
		}
	}
}

func TestFXControls(t *testing.T) {
	rig, _ := testLibrary(t)
	for _, p := range []panel{newDemo(), rig, dirtyAmp(t)} {
		p.width, p.height = 120, 32
		showKeys(&p, 'm', tea.KeyF5)
		m, _ := p.Update(tea.KeyPressMsg{Code: tea.KeyF5, Mod: tea.ModShift})
		p = m.(panel)
		if p.page != delayPage+len(fxNames)-1 {
			t.Fatal("previous FX did not wrap")
		}
		showKeys(&p, '3', tea.KeySpace, tea.KeyDown, tea.KeyRight)
		panelView(t, p, "Rate  0.9 Hz", "› Rate", "0.1…5")
		showKeys(&p, 'u', '0')
		panelView(t, p, "Mute first", "Rate  0.9 Hz")
		showKeys(&p, 'm', '0')
		panelView(t, p, "Rate  0.8 Hz")
		if !p.stageSettings().FX.Chorus.Enabled {
			t.Fatal("reset changed switch")
		}
		sendHistoryKey(&p, 'z')
		panelView(t, p, "Rate  0.9 Hz")
		showKeys(&p, '1', tea.KeyUp, tea.KeyLeft)
		panelView(t, p, "Delay OFF → Stages → Chorus ON")
		showKeys(&p, tea.KeyRight)
		panelView(t, p, "Stages → Chorus ON → Delay OFF")
	}
}

func TestDelayRepeatControls(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, 'a', tea.KeyUp, tea.KeyUp, tea.KeyUp, tea.KeyUp, tea.KeyRight)
	panelView(t, p, "Quick switch  ON")
	showKeys(&p, tea.KeyUp, '=', '7', '5', tea.KeyEnter)
	panelView(t, p, "Damping  75%")
	if d := p.demoFX.Delay; d.Damping != 75 || !d.QuickSwitch {
		t.Fatal(d)
	}
	p.demoFX.Delay = dsp.Delay{Enabled: true, TimeMS: 401, Sync: "1/8.", Feedback: .5, Mix: .4, Pre: true, KeepDry: true, Trails: true, QuickSwitch: true, Damping: 100}
	showKeys(&p, 'w', 'w')
	panelView(t, p, "Fast 0→1", "Damping 0→100%", "Position POST→PRE", "Feedback", "Mix", "Sync", "Manual time")
}

func TestDelayOutputSwitches(t *testing.T) {
	p := newDemo()
	p.width, p.height = 100, 28
	showKeys(&p, tea.KeyF5, 'a', tea.KeyUp, tea.KeyUp, tea.KeyRight, tea.KeyUp, tea.KeyRight)
	panelView(t, p, "Keep Dry  ON", "Trails  ON")
	if d := p.demoFX.Delay; d.Enabled || !d.KeepDry || !d.Trails {
		t.Fatal(d)
	}
	showKeys(&p, 'w', 'w')
	panelView(t, p, "Keep Dry", "Trails")
	showKeys(&p, 'a')
	if d := p.demoFX.Delay; d.KeepDry || d.Trails {
		t.Fatal(d)
	}
}

func TestFXDirectSelectionAndFocus(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, tea.KeyUp, tea.KeyUp)
	panelView(t, p, "Trails", "1–5")
	showKeys(&p, '3', tea.KeyUp)
	panelView(t, p, "Width")
	showKeys(&p, '2', tea.KeyDown, '1')
	panelView(t, p, "Trails")
	sendLibrary(&p, tea.KeyF5)
	panelView(t, p, "Threshold")
	applyPackMessage(&p, tea.KeyPressMsg{Code: '1', IsRepeat: true})
	if p.page != compressorPage || p.ampUnsaved() {
		t.Fatal("navigation repeated or changed sound")
	}
	p.width, p.height = 66, 16
	panelView(t, p, "1–5 FX", "= Value", "0 Default")
	p.width, p.height = 80, 24
	showKeys(&p, '3', '3')
	panelView(t, p, "› Width", "DIGITAL DELAY [1]", "COMPRESSOR [2]", "CHORUS [3]")
	showKeys(&p, '1', tea.KeyUp, tea.KeyUp, tea.KeyUp, tea.KeyUp, '=', '2', '3', tea.KeyEnter)
	if p.page != delayPage || p.demoFX.Delay.Mix != .23 {
		t.Fatal("number entry lost focus", p.demoFX)
	}
	showKeys(&p, tea.KeyEsc, tea.KeyF5, '3')
	if p.field != 0 {
		t.Fatal("new editor session should start on the switch")
	}
}

func TestCompressorSmooth(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, '2', tea.KeyUp, tea.KeyUp, tea.KeyRight)
	panelView(t, p, "Smooth  ON")
	if !p.demoFX.Compressor.Smooth || p.demoFX.Compressor.Makeup != 0 {
		t.Fatal(p.demoFX)
	}
	if !strings.Contains(p.presetSummary(p.demoFX, p.contentWidth()-5), "Smooth") {
		t.Fatal("preset missing mode")
	}
	sendHistoryKey(&p, 'z')
	if p.demoFX.Compressor.Smooth {
		t.Fatal("undo")
	}
	var d saveChanges
	f := dsp.FX{Compressor: dsp.Compressor{Enabled: true, Threshold: -10, Ratio: 8, Attack: 3, Release: 30, Makeup: 4, Smooth: true}}
	d.fxPage(p.editor, "", dsp.FX{}, f)
	if len(d) != 6 || !strings.Contains(d[4], "Smooth") || !strings.Contains(d[5], "Makeup") {
		t.Fatal(d)
	}
}

func TestFXStepKeys(t *testing.T) {
	for _, p := range []panel{newDemo(), dirtyAmp(t)} {
		p.width, p.height = 80, 24
		key := func(code rune, mod tea.KeyMod) { applyPackMessage(&p, tea.KeyPressMsg{Code: code, Mod: mod}) }
		showKeys(&p, tea.KeyF5, tea.KeyDown, tea.KeyDown)
		key(tea.KeyRight, tea.ModShift)
		if p.stageSettings().FX.Delay.TimeMS != 400 {
			t.Fatal("expected 50 ms step", p.stageSettings().FX)
		}
		showKeys(&p, tea.KeyHome)
		panelView(t, p, "Time  1 ms")
		key(tea.KeyRight, tea.ModAlt)
		key(tea.KeyLeft, tea.ModShift)
		panelView(t, p, "Time  1 ms")
		showKeys(&p, tea.KeyEnd)
		panelView(t, p, "Time  1500 ms")
		sendHistoryKey(&p, 'z')
		panelView(t, p, "Time  1 ms")
		showKeys(&p, tea.KeyDown, tea.KeyEnd)
		panelView(t, p, "Feedback  95.0%")
		showKeys(&p, 'u', tea.KeyHome)
		panelView(t, p, "Mute first", "Feedback  95.0%")
		key(tea.KeyLeft, tea.ModShift)
		panelView(t, p, "Mute first", "Feedback  95.0%")
		key(tea.KeyLeft, tea.ModAlt)
		panelView(t, p, "Feedback  94.9%")
		showKeys(&p, 'm', '3', tea.KeyDown, tea.KeyHome)
		key(tea.KeyRight, tea.ModAlt)
		panelView(t, p, "Rate  0.11 Hz")
		showKeys(&p, '2', tea.KeyUp, tea.KeyEnd)
		panelView(t, p, "Makeup  12 dB")
		showKeys(&p, '1', tea.KeyUp, tea.KeyUp, tea.KeyRight, tea.KeyDown)
		before := p.ampState()
		showKeys(&p, tea.KeyHome, tea.KeyEnd)
		key(tea.KeyRight, tea.ModAlt)
		key(tea.KeyRight, tea.ModShift)
		if p.ampState() != before {
			t.Fatal("overwrote synced time")
		}
		panelView(t, p, "Sync OFF to edit")
	}
}

func TestFXCompactDelayPreset(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	p.demoFX.Delay = dsp.Delay{TimeMS: 1500, KeepDry: true, Trails: true, QuickSwitch: true, Damping: 100}
	showKeys(&p, tea.KeyF5, 'f', 's', 'f')
	const summary = "OFF 1500ms POST Dry Tr Q D100%"
	if view := panelView(t, p, "1  "+summary); strings.Count(view, summary) != 2 {
		t.Fatal(view)
	}
	showKeys(&p, 'p')
	panelView(t, p, "Preview", summary)
	showKeys(&p, tea.KeyEsc)
	p.fxMenu.bank.Names[0].Delay = "Ambient Delay"
	panelView(t, p, "Ambient Delay Dry Tr Q D100%")
}

func TestFXDelayPresetModes(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	p.demoFX = dsp.FX{}.WithDefaults()
	d := &p.demoFX.Delay
	d.KeepDry, d.Trails, d.TimeMS, d.Feedback, d.Mix = true, true, 1500, .95, 1
	showKeys(&p, tea.KeyF5, 'f', 'n', 'E', 'c', 'h', 'o', tea.KeyEnter)
	d.KeepDry, d.Trails, d.Feedback, d.Mix = false, false, .25, .5
	panelView(t, p, "Echo", "Keep Dry", "Trails", "FB95.0%", "M100.0%")
	p.width, p.height = 60, 16
	panelView(t, p, "Echo", "OFF 1500ms POST Keep Dry Trails")
	p.width, p.height = 38, 10
	panelView(t, p, "Echo Keep Dry Trails")
	p.fxMenu.bank.Names[0].Delay = strings.Repeat("夕", 30)
	panelView(t, p, "… Keep Dry Trails")
}

func TestFXLimitPreservesRedo(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyHome}, {Code: tea.KeyLeft, Mod: tea.ModAlt}, {Code: tea.KeyLeft, Mod: tea.ModShift}} {
		p := newDemo()
		p.width, p.height = 80, 24
		showKeys(&p, tea.KeyF5, '3', tea.KeyUp, tea.KeyRight)
		sendHistoryKey(&p, 'z')
		applyPackMessage(&p, key)
		sendHistoryKey(&p, 'y')
		if p.demoFX.Chorus.Width != 1 {
			t.Fatal("no-op lost redo", key, p.demoFX)
		}
	}
}

func TestSmoothNamedPreset(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	p.demoFX.Compressor = dsp.Compressor{Enabled: true, Threshold: -60, Ratio: 20, Attack: 100, Release: 2000, Makeup: 12, Smooth: true}
	showKeys(&p, tea.KeyF5, '2', 'f', 'n', 'B', 'a', 's', 's', tea.KeyEnter)
	p.demoFX.Compressor.Smooth = false
	panelView(t, p, "Bass Smooth")
	p.fxMenu.bank.Names[0].Compressor = strings.Repeat("夕", 30)
	panelView(t, p, "… Smooth")
}

func TestDriveQualityControls(t *testing.T) {
	p := dirtyAmp(t)
	showKeys(&p, 'm', tea.KeyF5, '4', tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyRight)
	if h := p.controls.Settings().FX.Drive.TightHz; h != 60 {
		t.Fatal("Tight", h)
	}
	if p.applyNumber("59", 0) == "" || p.applyNumber("180", 0) != "" || p.controls.Settings().FX.Drive.TightHz != 180 {
		t.Fatal("Tight numeric range")
	}
	showKeys(&p, tea.KeyHome)
	if p.controls.Settings().FX.Drive.TightHz != 0 {
		t.Fatal("Tight off")
	}
	p, _ = testLibrary(t)
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'J')
	if !p.browser.draft.Preset.Rig.Drive2x || p.controls.DriveDelay() != 0 {
		t.Fatal("draft quality")
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset.Rig.Drive2x {
		t.Fatal("undo")
	}
}
