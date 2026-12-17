package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tuner"
)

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
					!strings.Contains(p.View().Content, "ゲインを戻すには通常画面へ") {
					t.Fatalf("%s repeat=%t gains=%d/%d\n%s", page, repeat, p.input, p.output, p.View().Content)
				}
			}
			send(tea.BlurMsg{})
			key('u')
			send(tea.FocusMsg{})
			if !p.controls.Muted() || !strings.Contains(p.View().Content, "MUTED") {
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
			if len(lines) > p.height || strings.Count(view, "CLIP") != 2 || strings.Contains(view, "未反映") != warn {
				t.Fatal(view)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > p.width {
					t.Fatal(line)
				}
			}
			for _, text := range append(want, "MUTED", "m 消音", "q 終了") {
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
		check(true, "Rig 1/1段", "› Mix  100.0%", "範囲外")
		s.Return = &library.Ready{}
		p.browser.status = "切替失敗"
		check(true, "y 確定 / n 元に戻す", "切替失敗", "› Mix  100.0%")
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
		check(false, "Gate 全体", "› Threshold  -55 dB")
		key('e')
		key(tea.KeyDown)
		key(tea.KeyDown)
		key(tea.KeyDown)
		check(false, "EQ 1/1段", "› Frequency", "Hz")
		key('0')
		check(false, "Band 1", "ゲインを戻すには通常画面へ", "› Frequency")
		key('e')
		key(tea.KeyDown)
		check(false, "Master 全体", "› Bass  0 dB")
	}
}
