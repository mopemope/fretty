package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func TestEQGainApplicability(t *testing.T) {
	for i := range 6 {
		for _, enabled := range []bool{false, true} {
			p, _ := testLibrary(t)
			p.browser = nil
			before := p.controls.Settings()
			b := &before.Blocks[0].EQ.Bands[i]
			b.Enabled = enabled
			b.DB = 3
			if err := p.controls.UpdateLiveEffects(before); err != nil {
				t.Fatal(err)
			}
			p.attachAmp(&AmpPort{RigDir: t.TempDir()})
			p.goPage(3)
			p.band, p.field = i, 4
			sendLibrary(&p, tea.KeyRight)
			if i == 0 || i == 5 {
				sendLibrary(&p, tea.KeyLeft)
				if p.controls.Settings() != before || p.ampUnsaved() || len(p.edits.undo) != 0 || p.field != 4 {
					t.Fatal("cut gain edited", i)
				}
				if strings.Contains(panelView(t, p, "Gain  —"), "←→ Change") {
					t.Fatal("inactive change hint")
				}
			} else {
				if p.controls.Settings().Blocks[0].EQ.Bands[i].DB != 4 || !p.ampUnsaved() {
					t.Fatal("gain ignored", i)
				}
				sendLibrary(&p, tea.KeyEsc)
				sendLibrary(&p, 'q')
				panelView(t, p, fmt.Sprintf("S1 EQ%d dB", i+1), "Esc Cancel")
			}
		}
	}
}

func TestEditorZero(t *testing.T) {
	for _, output := range []bool{false, true} {
		p, _ := testLibrary(t)
		p.input, p.output = -6, -18
		p.controls.SetGains(p.input, p.output)
		send := func(msg tea.Msg) {
			next, _ := p.Update(msg)
			p = next.(panel)
		}
		key := func(code rune) { send(tea.KeyPressMsg{Code: code}) }
		if output {
			key(tea.KeyDown)
		}
		before := p.controls.Settings()
		for _, page := range []string{"Rig", "Gate", "EQ", "Master"} {
			key('e')
			key('u')
			for _, repeat := range []bool{false, true} {
				if repeat {
					key(tea.KeyDown) // Clear the first notice before testing a held key.
				}
				send(tea.KeyPressMsg{Code: '0', IsRepeat: repeat})
				if p.input != -6 || p.output != -18 || p.controls.Settings() != before || p.controls.Muted() ||
					!strings.Contains(p.View().Content, "Reset gain in Playing") {
					t.Fatalf("%s repeat=%t gains=%d/%d\n%s", page, repeat, p.input, p.output, p.View().Content)
				}
			}
			send(tea.BlurMsg{})
			key('u')
			send(tea.FocusMsg{})
			if !p.controls.Muted() || !strings.Contains(p.View().Content, "Muted") {
				t.Fatal(p.View().Content)
			}
		}
		key('e')
		key('0')
		if output && (p.input != -6 || p.output != 0) || !output && (p.input != 0 || p.output != -18) {
			t.Fatalf("normal gains=%d/%d", p.input, p.output)
		}
	}
}

func TestEditorFeedback(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 38, Height: 10}, {Width: 80, Height: 24}} {
		p, s := testLibrary(t)
		p.width, p.height = size.Width, size.Height
		p.latest = func() tuner.Reading { return tuner.Reading{} }
		p.held = dsp.Peaks{Input: 1, Output: 1}
		key := func(code rune) { sendLibrary(&p, code) }
		check := func(warn bool, want ...string) {
			t.Helper()
			view := p.View().Content
			lines := strings.Split(view, "\n")
			if len(lines) > p.height || strings.Count(view, "CLIP") != 2 || strings.Contains(view, "unchanged") != warn {
				t.Fatal(view)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > p.width {
					t.Fatal(line)
				}
			}
			for _, text := range append(want, "Muted", "m Mute", "q Quit") {
				if !strings.Contains(view, text) {
					t.Fatalf("missing %q\n%s", text, view)
				}
			}
		}
		key('e')
		key(tea.KeyUp)
		before := p.controls.Settings()
		key(tea.KeyRight)
		if p.controls.Settings() != before {
			t.Fatal("rejected edit changed settings")
		}
		check(true, "Rig Stage 1/1", "› Mix  100.0%", "Out of range")
		s.Return = &library.Ready{}
		p.browser.notice, p.browser.status = "Switch failed", "Preparation failed"
		check(true, "Rig Stage 1/1", "y Keep / n Revert", "Switch failed", "› Mix  100.0%")
		if p.height > 10 {
			check(true, "Preparation failed")
		}
		key('y')
		key(tea.KeyLeft)
		check(false, "› Mix  99.0%")
		key(tea.KeyRight)
		key(tea.KeyRight)
		check(true)
		key('i')
		key(tea.KeyEsc)
		check(false, "› Mix  100.0%")
		key(tea.KeyRight)
		key('t')
		key('t')
		check(false, "› Mix  100.0%")
		key(tea.KeyRight)
		key(tea.KeyUp)
		check(false, "› Out  0 dB")
		key(tea.KeyDown)
		key(tea.KeyRight)
		key('e')
		key(tea.KeyDown)
		check(false, "Gate All", "› Threshold  -55 dB")
		key('e')
		key(tea.KeyDown)
		key(tea.KeyDown)
		key(tea.KeyDown)
		check(false, "EQ Stage 1/1", "› Frequency", "Hz")
		key('0')
		check(false, "Band 1", "Reset gain in Playing", "› Frequency")
		key('e')
		key(tea.KeyDown)
		check(false, "Master All", "› Bass  0 dB")
	}
}

func TestEditorOverview(t *testing.T) {
	p, _ := testLibrary(t)
	for _, fields := range [][]string{{"Bypass", "In  ", "Out  ", "Mix  "}, {"Gate  ", "Threshold", "Hold", "Release", "Range"}, {"Position", "Band 1", "Band  ", "Frequency", "Gain  ", "Q  "}, {"DC block", "Bass", "Middle", "Treble"}} {
		sendLibrary(&p, 'e')
		sendLibrary(&p, tea.KeyDown)
		before := p.controls.Settings()
		p.width, p.height = 80, 24
		view := ansi.Strip(panelView(t, p, fields...))
		if !strings.Contains(view, "› "+fields[1]) || strings.Count(view, "› ") != 1 {
			t.Fatal(view)
		}
		p.width, p.height = 38, 10
		panelView(t, p, "› "+fields[1], fmt.Sprintf("2/%d", len(fields)), "PRE", "POST")
		if p.field != 1 || p.controls.Settings() != before {
			t.Fatal("render changed selection or controls")
		}
	}
}

func TestEditorGainMemory(t *testing.T) {
	p := multiStagePanel(t)
	sendLibrary(&p, tea.KeyDown)
	for range 24 {
		sendLibrary(&p, tea.KeyLeft)
	}
	sendLibrary(&p, 'u')
	steps := len(p.edits.undo)
	for range 4 {
		sendLibrary(&p, 'e')
		sendLibrary(&p, 'a')
		panelView(t, p, "Gain A/B on Amp", "Esc Back")
		if _, out := p.controls.GainTargets(); out != -24 || p.memoryB || len(p.edits.undo) != steps {
			t.Fatal(p.page, out)
		}
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 'a')
	if !p.memoryB || p.output != 0 {
		t.Fatal("Amp lost A/B")
	}
}
