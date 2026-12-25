package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestDashboard(t *testing.T) {
	p := ampPanel("")
	p.width, p.height = 80, 24
	p.hasEffects = true
	p.name = "Clean Twin"
	for _, key := range []rune{tea.KeyDown, 'b'} {
		sendLibrary(&p, key)
		view := ansi.Strip(panelView(t, p, "Clean Twin", "Muted", "u Unmute"))
		t.Log("\n" + view)
		last := -1
		for _, label := range []string{"o Tones", "MODEL", "Input →", "LEVELS", "INPUT", "PRE ", "› OUTPUT", "POST ", "KEYS", "0 Reset", "m Mute"} {
			i := strings.Index(view, label)
			if i <= last {
				t.Fatalf("missing or misplaced %q\n%s", label, view)
			}
			last = i
		}
	}
}

func TestDashboardSizes(t *testing.T) {
	p, _ := testLibrary(t)
	p.name = strings.Repeat("音🎸", 50)
	for _, p.width = range []int{38, 53, 54, 80, 132} {
		for p.height = 10; p.height <= 26; p.height++ {
			view := ansi.Strip(panelView(t, p, "Muted", "o Tones", "F11 Rigs", "音", "INPUT", "OUTPUT", "m Mute", "q Quit"))
			rows := strings.Split(view, "\n")
			if len(rows) != p.height || !strings.Contains(rows[len(rows)-1], "q Quit") || strings.Index(view, "o Tones") > strings.Index(view, "INPUT") {
				t.Fatal(view)
			}
		}
	}
	panelView(t, p, "RIG  1 of 1", "Mix 100%", "amp", "Input → Rig → Output")
	sendLibrary(&p, 'b')
	if strings.Contains(panelView(t, p, "Dry BYPASS", "Input → Dry → Output", "音"), "Mix 100%") {
		t.Fatal("bypassed stages shown as active")
	}
}

func TestTonesFooter(t *testing.T) {
	p := ampPanel(t.TempDir())
	p.width, p.height = 80, 24
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	rows := strings.Split(ansi.Strip(panelView(t, p, "[My Tones]")), "\n")
	if len(rows) != 24 || !strings.Contains(rows[22], "F5 Rescan") || !strings.Contains(rows[23], "Esc Back") {
		t.Fatal(rows)
	}
}

func TestDemoRigPreview(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyLeft)
	for i, d := range demoRigs {
		sendLibrary(&p, 'o')
		sendLibrary(&p, tea.KeyEnd)
		for range len(demoRigs) - 1 - i {
			sendLibrary(&p, tea.KeyUp)
		}
		sendLibrary(&p, tea.KeyEnter)
		if i == 0 {
			sendLibrary(&p, 'd')
		}
		panelView(t, p, "DEMO (silent)", d.name, d.amp, d.pedal, d.cab, "GATE", "BASS", "TREBLE", "Muted", "o Tones")
		if p.demoIndex != i || p.output != -1 || !p.controls.Muted() || p.rig != nil || p.chooser != nil || p.hasEffects {
			t.Fatal("preview changed playback")
		}
	}
	sendLibrary(&p, '?')
	sendLibrary(&p, 'o')
	sendLibrary(&p, tea.KeyEsc)
	m, _ := p.Update(tea.KeyPressMsg{Code: 'o', IsRepeat: true})
	if m.(panel).chooser != nil || m.(panel).demoIndex != len(demoRigs)-1 {
		t.Fatal("help or repeat")
	}
	for _, p.width = range []int{38, 55, 56, 57, 80} {
		for p.height = 10; p.height <= 26; p.height++ {
			panelView(t, p, "Muted", "DEMO (silent)", "INPUT", "OUTPUT", "m Mute", "q Quit")
		}
	}
}

func TestRigRackBranches(t *testing.T) {
	p, _ := testLibrary(t)
	p.width, p.height = 56, 26
	block := p.rig.Blocks[0]
	block.ID = strings.Repeat("音", 50)
	p.rig.Blocks = append(p.rig.Blocks, block, block)
	panelView(t, p, "01  NAM", "──▶", "Mix 100%", "音", "GATE")
	p.rig.Blocks[1].Branch = "left"
	p.rig.Blocks[2].Branch = "right"
	if strings.Contains(panelView(t, p, "L    ", "R    ", "Mix 100%"), "──▶") {
		t.Fatal("parallel branches drawn in series")
	}
}

func TestDemoStandalone(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	keys := func(keys ...rune) {
		t.Helper()
		for _, key := range keys {
			if sendLibrary(&p, key) != nil {
				t.Fatalf("unexpected command on %q", key)
			}
		}
	}
	keys('c')
	panelView(t, p, "CAB IR", "Remove Cab IR")
	keys(tea.KeyEsc)
	keys('o')
	panelView(t, p, "Ember 45.nam", "Midnight Lead", "Esc Back")
	keys(tea.KeyDown, tea.KeyEnter)
	panelView(t, p, "Pearl 22.nam", "c Cab IR")
	keys('3', tea.KeyRight, 'u', 'c')
	panelView(t, p, "Cab: None", "Enter Load muted")
	keys(tea.KeyEnter)
	if !p.muted || !p.controls.Muted() {
		t.Fatal("unmuted")
	}
	p.width, p.height = 80, 24
	panelView(t, p, "2×12 Open.wav", "CAB / IR", "Pearl 22.nam", "+1 dB")
	keys('c', tea.KeyDown, tea.KeyEsc)
	panelView(t, p, "2×12 Open.wav")
	keys('c', tea.KeyDown)
	panelView(t, p, "PREVIEW", "CAB / IR", "Enter Replace muted")
	keys(tea.KeyEnter)
	panelView(t, p, "1×12 Alnico.wav", "+1 dB")
	keys('c', tea.KeyEnd)
	panelView(t, p, "Enter Remove muted")
	keys(tea.KeyEnter)
	panelView(t, p, "OUT", "Pearl 22.nam", "+1 dB")
	keys('c', tea.KeyEnter, 'o', tea.KeyEnter, 'd')
	if p.demoCab != "" || p.demoKnobs.db[1] != 0 || p.amp != nil || p.hasEffects {
		t.Fatal("tone reset")
	}
	panelView(t, p, "Ember 45.nam")
}

func TestCompactTonesHints(t *testing.T) {
	p := ampPanel(t.TempDir())
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	for _, p.width = range []int{38, 39, 40, 80} {
		if view := panelView(t, p, "F5 Rescan", "Enter Type path", "Esc Back"); strings.Contains(view, "a I") {
			t.Fatal(view)
		}
	}
}

func TestDashboardBackend(t *testing.T) {
	m, err := (dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1}}}).Prepare()
	if err != nil {
		t.Fatal(err)
	}

	p := ampPanel("")
	p.controls = &m.Controls
	p.width, p.height = 80, 24
	p.hasEffects = true
	p.name = "Clean Twin"
	panelView(t, p, "[1x Go]", "Clean Twin", "Muted")
}

func TestDashboardQuality(t *testing.T) {
	m, err := new(dsp.RigBuilder).PrepareFactor(dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1}}}, 4)
	if err != nil {
		t.Fatal(err)
	}
	m.SetQualityRequest("auto")
	p := ampPanel("")
	p.controls = &m.Controls
	p.width, p.height = 80, 24
	p.hasEffects = true
	p.name = "Clean Twin"
	panelView(t, p, "Auto→4x Go", "Clean Twin", "Muted")
}

func TestDemoFXMeterNotice(t *testing.T) {
	p := newDemo()
	p.width, p.height = 100, 28
	sendLibrary(&p, tea.KeyF5)
	panelView(t, p, "Demo meters ignore FX")
}
