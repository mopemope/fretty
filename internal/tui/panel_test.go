package tui

import (
	"fmt"
	"math"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/tuner"
)

func TestPanel(t *testing.T) {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "Princeton\x1b[2J\n"+strings.Repeat("音", 80), config.Preset{})
	send := func(msg tea.Msg) tea.Cmd {
		next, cmd := p.Update(msg)
		p = next.(panel)
		return cmd
	}
	key := func(code rune) tea.Cmd { return send(tea.KeyPressMsg{Code: code}) }
	check := func(want float32) {
		t.Helper()
		buf := []float32{1}
		if !mono.Process(buf, buf) || buf[0] != want {
			t.Fatalf("sample %v, want %v", buf, want)
		}
	}
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	send(size)
	view := p.View().Content
	if !strings.Contains(view, "Muted") || !strings.Contains(view, "Princeton�[2J�") || !strings.Contains(view, "…") {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > size.Width {
			t.Fatal(line)
		}
	}
	check(0)
	send(tea.KeyPressMsg{Code: 'u', IsRepeat: true})
	check(0)
	for range 20 {
		key(tea.KeyLeft)
	}
	key(tea.KeyTab)
	for range 20 {
		key(tea.KeyLeft)
	}
	key('u')
	if !strings.Contains(p.View().Content, "Live") {
		t.Fatal(p.View())
	}
	check(float32(.1) * float32(.1))
	key('0')
	key('0')
	checkRisingRamp(t, &mono, .1)
	check(.1)
	key(tea.KeyUp)
	key('0')
	key('0')
	checkRisingRamp(t, &mono, 1)
	check(1)
	key('m')
	check(0)
	send(tea.BlurMsg{})
	key('u')
	check(0)
	send(tea.FocusMsg{})
	check(0)
	key('u')
	send(tea.WindowSizeMsg{Width: 37, Height: 10})
	key('u')
	check(0)
	send(size)
	check(0)
	for range 80 {
		key(tea.KeyRight)
	}
	key(tea.KeyDown)
	for range 80 {
		key(tea.KeyLeft)
	}
	if p.input != 12 || p.output != -60 {
		t.Fatal(p)
	}
	key('u')
	if key('q') == nil {
		t.Fatal("missing quit command")
	}
	key('u')
	check(0)
}

func TestMeterDisplay(t *testing.T) {
	var controls dsp.Controls
	p := newPanel(&controls, "BYPASS", config.Preset{})
	update := func(msg tea.Msg) string {
		t.Helper()
		next, cmd := p.Update(msg)
		if _, tick := msg.(meterTick); tick && cmd == nil {
			t.Fatal("meter refresh stopped")
		}
		p = next.(panel)
		return ansi.Strip(p.View().Content)
	}
	if p.Init() == nil {
		t.Fatal("no initial tick")
	}
	update(tea.WindowSizeMsg{Width: 38, Height: 10})
	controls.PublishPeaks(dsp.Peaks{Input: 1})
	controls.PublishPeaks(dsp.Peaks{Input: .25})
	view := update(meterTick{})
	if !strings.Contains(view, "Muted") || !strings.Contains(view, "0.0 dBFS CLIP") || strings.Count(view, "CLIP") != 1 || !strings.Contains(view, "−∞ dBFS") {
		t.Fatal(view)
	}
	view = update(meterTick{})
	if strings.Contains(view, "█") || !strings.Contains(view, "CLIP") {
		t.Fatal(view)
	}
	controls.PublishPeaks(dsp.Peaks{Input: 2})
	update(tea.KeyPressMsg{Code: 'r'})
	view = update(meterTick{})
	if strings.Contains(view, "CLIP") || strings.Count(view, "−∞ dBFS") != 2 || !p.muted {
		t.Fatal(view)
	}
	update(tea.KeyPressMsg{Code: 'u'})
	controls.PublishPeaks(dsp.Peaks{Output: .99999994, RhythmLimited: true})
	controls.PublishPeaks(dsp.Peaks{Output: .2})
	update(meterTick{})
	if view := update(meterTick{}); !strings.Contains(view, "Mix limited: lower rhythm") || strings.Contains(view, "CLIP") {
		t.Fatal(view)
	}
	if view := update(tea.KeyPressMsg{Code: 'r'}); strings.Contains(view, "Mix limited") {
		t.Fatal(view)
	}
	controls.PublishPeaks(dsp.Peaks{Input: .9999, Output: 1.25})
	view = update(meterTick{})
	if strings.Count(view, "CLIP") != 1 || !strings.Contains(view, "1.9 dBFS CLIP") {
		t.Fatal(view)
	}
	controls.PublishPeaks(dsp.Peaks{Input: 1})
	view = update(meterTick{})
	if strings.Count(view, "CLIP") != 2 || strings.Count(view, "\n") != 9 {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	t.Log("\n" + view)
}

func TestPresetPanel(t *testing.T) {
	var mono dsp.Mono
	preset := config.Preset{Name: "Clean\x1b[2J\n", InputDB: -20, OutputDB: -6}
	mono.SetGains(preset.InputDB, preset.OutputDB)
	p := newPanel(&mono.Controls, strings.Repeat("音", 80), preset)
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(code rune) { send(tea.KeyPressMsg{Code: code}) }
	check := func(want float32) {
		t.Helper()
		samples := []float32{1}
		if !mono.Process(samples, samples) || samples[0] != want {
			t.Fatalf("sample=%v want=%v", samples, want)
		}
	}
	send(tea.WindowSizeMsg{Width: 38, Height: 10})
	view := ansi.Strip(p.View().Content)
	for _, text := range []string{"Muted", "Clean�[2J� / 音", "…", "-20 dB", "-6 dB", "0 Reset", "r Clear peaks", "q Quit"} {
		if !strings.Contains(view, text) {
			t.Fatalf("missing %q in %s", text, view)
		}
	}
	if strings.Count(view, "\n") != 9 {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	check(0)
	key('u')
	gain := float32(math.Pow(10, -6.0/20))
	check(.1 * gain)
	mono.PublishPeaks(dsp.Peaks{Input: 1, Output: 1})
	send(meterTick{})
	key('r')
	if p.held != (dsp.Peaks{}) || p.current != (dsp.Peaks{}) {
		t.Fatal(p.held)
	}
	check(.1 * gain)
	send(tea.BlurMsg{})
	send(meterTick{})
	check(.1 * gain)
	send(tea.FocusMsg{})
	check(.1 * gain)
	key('0')
	key('0')
	checkRisingRamp(t, &mono, gain)
	check(gain)
	key(tea.KeyTab)
	key('0')
	key('0')
	checkRisingRamp(t, &mono, 1)
	check(1)
	key('m')
	check(0)
}

func TestDemo(t *testing.T) {
	p := newDemo()
	send := func(msg tea.Msg) {
		next, _ := p.Update(msg)
		p = next.(panel)
	}
	send(tea.WindowSizeMsg{Width: 38, Height: 10})
	send(meterTick{})
	if p.current.Input == 0 || p.current.Output != 0 || !strings.Contains(p.View().Content, "DEMO (silent)") {
		t.Fatal(p.View())
	}
	send(tea.KeyPressMsg{Code: 'u'})
	send(meterTick{})
	if p.current.Output != p.current.Input || p.current.Output == 0 || strings.Contains(p.View().Content, "Live") {
		t.Fatal(p.View())
	}
	for range 12 {
		send(tea.KeyPressMsg{Code: tea.KeyRight})
	}
	for range 10 {
		send(meterTick{})
	}
	if !strings.Contains(p.View().Content, "CLIP") {
		t.Fatal(p.View())
	}
	send(tea.KeyPressMsg{Code: 'm'})
	send(tea.KeyPressMsg{Code: 'r'})
	send(meterTick{})
	if p.held.Output != 0 || p.current.Input == 0 {
		t.Fatal(p.View())
	}
}

func TestPanelBypass(t *testing.T) {
	var c dsp.Controls
	p := newPanel(&c, "Amp", config.Preset{ModelFile: "amp.nam"})
	send := func(msg tea.Msg) {
		next, _ := p.Update(msg)
		p = next.(panel)
		for _, line := range strings.Split(p.View().Content, "\n") {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
	}
	send(tea.WindowSizeMsg{Width: 38, Height: 10})
	b := tea.KeyPressMsg{Code: 'b'}
	send(b)
	if !p.muted || !c.Bypassed() || !strings.Contains(p.View().Content, "BYPASS") {
		t.Fatal(p.View())
	}
	send(tea.KeyPressMsg{Code: 'b', IsRepeat: true})
	send(tea.KeyPressMsg{Code: 'u'})
	send(b)
	if p.muted || c.Bypassed() || !strings.Contains(p.View().Content, "NAM") {
		t.Fatal(p.View())
	}
	send(tea.BlurMsg{})
	send(b)
	if p.muted || c.Muted() || c.Bypassed() {
		t.Fatal("blurred toggle")
	}
	send(tea.KeyPressMsg{Code: 'm'})
	send(tea.FocusMsg{})
	if !p.muted || !c.Muted() {
		t.Fatal("background mute lost")
	}
	p = newPanel(&c, "BYPASS", config.Preset{})
	send(tea.WindowSizeMsg{Width: 38, Height: 10})
	send(b)
	if c.Bypassed() || strings.Contains(p.View().Content, "[b]") {
		t.Fatal(p.View())
	}
}

// Leave the exact last sample for the caller's existing endpoint assertion.
func checkRisingRamp(t *testing.T, m *dsp.Mono, want float32) {
	t.Helper()
	var samples [239]float32
	for i := range samples {
		samples[i] = 1
	}
	if !m.Process(samples[:], samples[:]) {
		t.Fatal("gain ramp failed")
	}
	for i, x := range samples {
		if x <= 0 || x >= want || i > 0 && x <= samples[i-1] {
			t.Fatalf("gain at %d: %g", i, x)
		}
	}
}

func TestGuitarOutputBoost(t *testing.T) {
	preset, err := config.LoadPreset("../../presets/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	var m dsp.Mono
	m.SetGains(preset.InputDB, preset.OutputDB)
	p := newPanel(&m.Controls, "Amp", preset)
	p.width, p.height = 38, 10
	key := func(code rune) { next, _ := p.Update(tea.KeyPressMsg{Code: code}); p = next.(panel) }
	if !p.muted || p.output != 0 {
		t.Fatal(p)
	}
	key(tea.KeyDown)
	for range 13 {
		key(tea.KeyRight)
	}
	if p.output != 12 || p.input != 0 || !p.muted {
		t.Fatal(p)
	}
	key('u')
	var out [1]float32
	if !m.Process(out[:], []float32{.125}) || out[0] != .125*float32(math.Pow(10, 12.0/20)) {
		t.Fatal(out)
	}
	key('0')
	if p.output != 0 {
		t.Fatal(p)
	}
}

func TestRigEditor(t *testing.T) {
	r := &dsp.Rig{Blocks: []dsp.Block{{ID: "a", File: "../nam/testdata/synthetic.nam", Kind: "nam", Mix: 1}}}
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "RIG", config.Preset{Rig: r})
	p.width, p.height = 38, 10
	key := func(code rune) { next, _ := p.Update(tea.KeyPressMsg{Code: code}); p = next.(panel) }
	for _, page := range []string{"Rig", "Gate", "EQ", "Master"} {
		key('e')
		key(tea.KeyRight)
		view := p.View().Content
		if !strings.Contains(view, page) || !p.muted {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
	}
	v := m.Settings()
	if !v.Blocks[0].Bypass || !v.Gate.Enabled || !v.Master.DC {
		t.Fatal("edit")
	}
	key('u')
	key('m')
	if !p.muted {
		t.Fatal("mute")
	}
}

func TestMeterViews(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{
		{Width: 38, Height: 10}, {Width: 38, Height: 11},
		{Width: 73, Height: 10}, {Width: 74, Height: 11}, {Width: 53, Height: 10}, {Width: 54, Height: 10}, {Width: 80, Height: 24},
	} {
		for _, mode := range []string{"amp", "demo", "edit", "preview", "tuner", "compare"} {
			t.Run(fmt.Sprintf("%s/%dx%d", mode, size.Width, size.Height), func(t *testing.T) {
				p := newPanel(&dsp.Controls{}, "Amp", config.Preset{ModelFile: "amp"})
				first, marker := "PRE", "FRETTY"
				switch mode {
				case "demo":
					p, marker = newDemo(), "DEMO"
				case "edit", "preview":
					rig, session := testLibrary(t)
					p = rig
					sendLibrary(&p, 'e')
					marker = "Rig Stage 1/1"
					if mode == "preview" {
						session.Return = &library.Ready{}
						marker = "y Keep / n Revert"
					}
				case "tuner":
					p.latest = func() tuner.Reading { return tuner.Reading{} }
					marker = "TUNER / DRY"
				case "compare":
					p.comparison = &Comparison{}
					first, marker = "MIX", "RIFF COMPARE"
				}
				p.width, p.height = size.Width, size.Height
				if mode == "tuner" {
					sendLibrary(&p, 't')
				}
				check := func(in, out bool, want string) {
					t.Helper()
					view := ansi.Strip(p.View().Content)
					lines := strings.Split(view, "\n")
					if len(lines) > p.height || !strings.Contains(view, marker) || !strings.Contains(view, want) || strings.Count(view, "MAX ") != 2 {
						t.Fatalf("want %q and %q\n%s", marker, want, view)
					}
					if !in && !out && (strings.Count(view, "−∞ dBFS") != 2 || strings.Contains(view, "█")) {
						t.Fatal(view)
					}
					seen := 0
					for _, line := range lines {
						if ansi.StringWidth(line) >= p.width {
							t.Fatal(view)
						}
						if !strings.Contains(line, "dBFS") {
							continue
						}
						label, clip := first, in
						if seen == 1 {
							label, clip = "POST", out
						}
						content := strings.TrimLeft(line, " │")
						if !strings.HasPrefix(content, label+" ") || !strings.Contains(line, "NOW ") || !strings.Contains(line, " MAX ") || strings.Contains(line, "CLIP") != clip {
							t.Fatal(view)
						}
						seen++
					}
					if seen != 2 {
						t.Fatal(view)
					}
					if size.Width >= 54 && first == "PRE" {
						for _, text := range []string{"Input", "Output", "r Clear peaks"} {
							if !strings.Contains(view, text) {
								t.Fatal(view)
							}
						}
					}
					if strings.Contains(view, "interface") != (in && mode != "demo" && mode != "compare") || strings.Contains(view, "output") != (out && (!in || mode == "compare")) {
						t.Fatal(view)
					}
				}
				check(false, false, "−∞ dBFS")
				tick := func(peaks dsp.Peaks) {
					p.controls.PublishPeaks(peaks)
					next, _ := p.Update(meterTick{})
					p = next.(panel)
				}
				before := p.controls.Settings()
				tick(dsp.Peaks{Output: 1.25})
				check(false, true, "1.9 dBFS CLIP")
				if mode == "amp" || mode == "edit" || mode == "preview" {
					check(false, true, "lower Rig/output")
				}
				tick(dsp.Peaks{Input: 1})
				check(true, true, "0.0 dBFS CLIP")
				if mode == "edit" || mode == "preview" {
					check(true, true, "j/l")
				}
				sendLibrary(&p, 'r')
				check(false, false, "−∞ dBFS")
				tick(dsp.Peaks{Input: 1})
				tick(dsp.Peaks{})
				check(true, false, "0.0 dBFS CLIP")
				if p.controls.Settings() != before || !p.controls.Muted() {
					t.Fatal("meter changed controls")
				}
			})
		}
	}
}

func TestHeldOutputHintAcrossModes(t *testing.T) {
	for _, key := range []rune{'b', 't'} {
		p := newPanel(&dsp.Controls{}, "Amp", config.Preset{ModelFile: "amp"})
		p.width, p.height = 38, 10
		p.latest = func() tuner.Reading { return tuner.Reading{} }
		peak := func(level float32) {
			p.controls.PublishPeaks(dsp.Peaks{Output: level})
			next, _ := p.Update(meterTick{})
			p = next.(panel)
		}
		check := func(rig bool) {
			t.Helper()
			view := ansi.Strip(p.View().Content)
			if !strings.Contains(view, "output") || strings.Contains(view, "Rig/") != rig {
				t.Fatalf("key %c, want Rig=%t\n%s", key, rig, view)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) >= p.width {
					t.Fatal(view)
				}
			}
		}
		peak(1.25)
		sendLibrary(&p, key)
		peak(1)
		check(true)
		peak(1.5)
		check(false)
		// A pending dry peak must not be attributed to the newly active Rig.
		p.controls.PublishPeaks(dsp.Peaks{Output: 2})
		sendLibrary(&p, key)
		peak(0)
		check(false)
		sendLibrary(&p, 'r')
		peak(1)
		check(true)
	}
}

func TestPanelAudibleMarker(t *testing.T) {
	var c dsp.Controls
	p := newPanel(&c, "BYPASS", config.Preset{})
	send := func(msg tea.Msg) {
		next, _ := p.Update(msg)
		p = next.(panel)
	}
	key := tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}
	send(tea.WindowSizeMsg{Width: 80, Height: 24})
	n := 0
	p.markGap = func() { n++ }
	send(key)
	if n != 1 || !c.Muted() || p.saveNotice != "Audible gap marked" {
		t.Fatal(n, c.Muted(), p.saveNotice)
	}
	c.SetMuted(false)
	p.saveNotice = "Keep this warning"
	send(key)
	if n != 2 || c.Muted() || p.saveNotice != "Keep this warning" {
		t.Fatal(n, c.Muted(), p.saveNotice)
	}
	key.IsRepeat = true
	send(key)
	key.IsRepeat = false
	send(tea.BlurMsg{})
	send(key)
	if n != 2 || c.Muted() {
		t.Fatal(n, c.Muted())
	}
}

func TestPanelMarkerCancelsLiveGainReset(t *testing.T) {
	p := ampPanel("")
	marks := 0
	p.markGap = func() { marks++ }
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, 'u')
	sendLibrary(&p, '0')
	if p.resetUntil.IsZero() {
		t.Fatal("gain reset was not armed")
	}
	next, _ := p.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	p = next.(panel)
	sendLibrary(&p, '0')
	if _, out := p.controls.GainTargets(); marks != 1 || out != -1 || p.controls.Muted() {
		t.Fatal("mark must cancel the pending gain increase", marks, out)
	}
}
