package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestFXTapDelay(t *testing.T) {
	for _, p := range []panel{newDemo(), dirtyAmp(t)} {
		p.width, p.height = 80, 24
		showKeys(&p, tea.KeyF5, 'u', 'T')
		panelView(t, p, "Tap T again", "T Tap")
		start := p.delayTaps.taps[0]
		applyPackMessage(&p, tea.KeyPressMsg{Code: 't', Mod: tea.ModShift, IsRepeat: true})
		p.tapDelay(start.Add(612 * time.Millisecond))
		if d := p.stageSettings().FX.Delay; d.Enabled || d.TimeMS != 612 || p.click.BPM != 120 || p.clicking {
			t.Fatal(d)
		}
		sendHistoryKey(&p, 'z')
		panelView(t, p, "Time  350 ms")
		showKeys(&p, tea.KeyDown, tea.KeyRight, tea.KeyRight, tea.KeyRight)
		before := p.ampState()
		p.tapDelay(start)
		p.tapDelay(start.Add(600 * time.Millisecond))
		panelView(t, p, "450.0 ms @ 100 BPM")
		if p.ampState() != before || p.click.BPM != 100 || p.clicking {
			t.Fatal("sync changed Rig or transport")
		}
		applyPackMessage(&p, tea.BlurMsg{})
		if !p.muted || len(p.delayTaps.taps) > 0 {
			t.Fatal("blur retained taps")
		}
	}
}

func TestFXReduction(t *testing.T) {
	rig := &dsp.Rig{
		FX:     dsp.FX{Compressor: dsp.Compressor{Enabled: true, Threshold: -20, Ratio: 2, Attack: 1, Release: 10, Makeup: 6}},
		Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Bypass: true, Mix: 1}},
	}
	mono, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&mono.Controls, "test", config.Preset{Rig: rig})
	p.width, p.height = 80, 24
	showKeys(&p, tea.KeyF5, tea.KeyF5, 'u')
	x := make([]float32, 2400)
	for i := range x {
		x[i] = 1
	}
	mono.Process(x, x)
	applyPackMessage(&p, meterTick{})
	panelView(t, p, "GAIN REDUCTION", "10.0 dB", "━")
	applyPackMessage(&p, meterTick{})
	panelView(t, p, "0.0 dB")
	mono.SetBypass(true)
	panelView(t, p, "GAIN REDUCTION   Bypassed")
	mono.SetBypass(false)
	showKeys(&p, 'm')
	panelView(t, p, "GAIN REDUCTION   Muted")
	showKeys(&p, tea.KeySpace)
	panelView(t, p, "GAIN REDUCTION   OFF")
}

func TestFXPresets(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	path := filepath.Join(dir, "fretty", "fx-presets.json")
	for _, demo := range []bool{true, false} {
		p := newDemo()
		if !demo {
			p = dirtyAmp(t)
		}
		p.width, p.height = 38, 10
		showKeys(&p, tea.KeyF5, 'u', 'f')
		panelView(t, p, "Mute first")
		showKeys(&p, 'm', tea.KeySpace, tea.KeyDown, tea.KeyDown, tea.KeyRight, 'f', '6', tea.KeyEnter)
		panelView(t, p, "Empty slot", "6  Empty")
		showKeys(&p, 's')
		panelView(t, p, "saved 6")
		if demo {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("demo wrote presets")
			}
		} else {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal(info, err)
			}
			p = dirtyAmp(t)
			showKeys(&p, tea.KeyF5)
		}
		showKeys(&p, tea.KeyF5, tea.KeySpace, 'f', '6', 's')
		showKeys(&p, tea.KeyF5, tea.KeySpace, 'f', '6', 's', tea.KeyLeft, 'f', '6', tea.KeyEnter)
		if !p.stageSettings().FX.Chorus.Enabled {
			t.Fatal("missing chorus preset")
		}
		showKeys(&p, tea.KeyF5, tea.KeyLeft)
		before := p.ampState()
		showKeys(&p, 'f', '6', 's')
		panelView(t, p, "Overwrite Digital Delay 6?")
		showKeys(&p, tea.KeyEsc, 'u', tea.KeyEnter)
		after := p.ampState()
		if !p.muted || p.fxMenu != nil || !after.edit.FX.Delay.Enabled || after.edit.FX.Delay.TimeMS != 351 || !after.edit.FX.Chorus.Enabled || !after.edit.FX.Compressor.Enabled {
			t.Fatal(after.edit.FX)
		}
		sendHistoryKey(&p, 'z')
		if p.ampState() != before {
			t.Fatal("recall undo")
		}
		showKeys(&p, 'f', '6', 's', 'y', 'f', '6')
		panelView(t, p, p.presetSummary(before.edit.FX.WithDefaults(), p.contentWidth()-5))
		showKeys(&p, tea.KeyEnter, tea.KeyF5, tea.KeyLeft, 'f', '6', tea.KeyEnter)
		if !p.stageSettings().FX.Compressor.Enabled {
			t.Fatal("Delay overwrite lost Compressor preset")
		}
		showKeys(&p, 'f')
		applyPackMessage(&p, tea.BlurMsg{})
		if !p.muted || p.fxMenu != nil {
			t.Fatal("preset survived blur")
		}
	}
}

func TestFXPresetInvalid(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	p := dirtyAmp(t)
	showKeys(&p, tea.KeyF5, 'f', 's', 'f')
	path := filepath.Join(dir, "fretty", "fx-presets.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	showKeys(&p, '2', 's')
	panelView(t, p, "Presets changed")
	showKeys(&p, tea.KeyEsc, 'f')
	panelView(t, p, "Cannot read FX presets")
	if data, err := os.ReadFile(path); err != nil || string(data) != "{" {
		t.Fatal(err, string(data))
	}
}

func liveFXPress(p *panel, code rune) {
	applyPackMessage(p, tea.KeyPressMsg{Code: code, Mod: tea.ModAlt})
}

func TestFXLiveRecording(t *testing.T) {
	for _, play := range []bool{false, true} {
		p := dirtyAmp(t)
		rec := &testRecorder{}
		p.recorder = rec
		showKeys(&p, 'u', 'v')
		if play {
			rec.event.Preparing, rec.event.Active, rec.event.Pair = false, true, true
			p.refreshRecording()
			sendLibrary(&p, tea.KeyF12)
		}
		before := p.take
		if !before.Busy() || p.playingView() != play {
			t.Fatal("fixture", before)
		}
		liveFXPress(&p, '1')
		panelView(t, p, "Delay  ON")
		applyPackMessage(&p, tea.KeyPressMsg{Code: '1', Mod: tea.ModAlt, IsRepeat: true})
		liveFXPress(&p, '2')
		liveFXPress(&p, '3')
		f := p.controls.Settings().FX
		if !f.Delay.Enabled || !f.Compressor.Enabled || !f.Chorus.Enabled {
			t.Fatal(f)
		}
		sendHistoryKey(&p, 'z')
		if p.controls.Settings().FX.Chorus.Enabled {
			t.Fatal("undo")
		}
		sendLibrary(&p, 'T')
		panelView(t, p, "Tap T again")
		if len(p.delayTaps.taps) != 1 {
			t.Fatal("tap missing")
		}
		p.tapDelay(p.delayTaps.taps[0].Add(500 * time.Millisecond))
		if p.controls.Settings().FX.Delay.TimeMS != 500 || p.take != before || p.recorder.Status() != before || p.page != 0 || p.muted || p.playingView() != play {
			t.Fatal("take or view changed", p.take)
		}
		sendLibrary(&p, tea.KeyF5)
		if !p.take.Saving {
			t.Fatal("F5 must still stop recording")
		}
	}
}

func TestFXLiveGuard(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	p.demoFX.Compressor = p.demoFX.WithDefaults().Compressor
	p.demoFX.Compressor.Makeup = 6
	showKeys(&p, 'u')
	liveFXPress(&p, '2')
	panelView(t, p, "again to raise gain")
	applyPackMessage(&p, tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt, IsRepeat: true})
	if p.demoFX.Compressor.Enabled {
		t.Fatal("unconfirmed boost")
	}
	sendLibrary(&p, tea.KeyLeftAlt)
	liveFXPress(&p, '2')
	if !p.demoFX.Compressor.Enabled {
		t.Fatal("confirmation failed")
	}
	p = dirtyAmp(t)
	showKeys(&p, '?')
	liveFXPress(&p, '1')
	sendLibrary(&p, 'T')
	if !p.help || p.controls.Settings().FX.Delay.Enabled || len(p.delayTaps.taps) != 0 {
		t.Fatal("help leaked")
	}
	showKeys(&p, tea.KeyEsc, 'b')
	liveFXPress(&p, '1')
	sendLibrary(&p, 'T')
	if !p.controls.Bypassed() || p.controls.Settings().FX.Delay.Enabled || len(p.delayTaps.taps) != 0 {
		t.Fatal("bypass leaked")
	}
}

func TestFXLiveSync(t *testing.T) {
	p := dirtyAmp(t)
	showKeys(&p, tea.KeyF5, tea.KeyDown, tea.KeyRight, tea.KeyEsc, 'u')
	before := p.ampState()
	applyPackMessage(&p, tea.KeyPressMsg{Code: 't', Mod: tea.ModShift})
	sendLibrary(&p, tea.KeyRightShift)
	if len(p.delayTaps.taps) != 1 {
		t.Fatal("Shift+T missed")
	}
	p.tapDelay(p.delayTaps.taps[0].Add(600 * time.Millisecond))
	if p.controls.DelayTempo() != 100 || p.clicking || p.ampState() != before || p.tuning() {
		t.Fatal("sync changed transport, tuner or rig")
	}
}
