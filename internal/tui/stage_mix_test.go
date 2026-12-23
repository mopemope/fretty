package tui

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestStageMix(t *testing.T) {
	dir := t.TempDir()
	model, _ := testCapture(t, dir)
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff3f")
	if err != nil {
		t.Fatal(err)
	}
	cab := filepath.Join(dir, "Cab.wav")
	if err := os.WriteFile(cab, wav, 0600); err != nil {
		t.Fatal(err)
	}
	m, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	m, err = m.WithCabIR(cab, "")
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "Head", config.Preset{ModelFile: model})
	p.amp = &AmpPort{RigDir: dir, Dir: dir, ModelFile: model, CabFile: cab, PrepareCab: m.WithCabIR, Blocks: m.SessionBlocks(model)}
	p.width, p.height = 80, 24
	keys := func(keys ...rune) {
		t.Helper()
		for _, k := range keys {
			if sendLibrary(&p, k) != nil {
				t.Fatal("unexpected IO")
			}
		}
	}
	panelView(t, p, "x Mix")
	keys('u', '6', 'x', tea.KeyDown, tea.KeyTab, tea.KeyTab)
	for range 50 {
		keys(tea.KeyLeft)
	}
	// Half dry plus half of the single PCM16 tap. All values are exact binary fractions.
	x := []float32{.25, 0, 0}
	if !m.Process(x, x) || x[0] != .125*(1+16383.0/32768) || x[1] != 0 || x[2] != 0 {
		t.Fatal(x)
	}
	keys(tea.KeyTab, tea.KeyLeft, tea.KeyTab, tea.KeyRight, tea.KeyUp, tea.KeyLeft, tea.KeyLeft, tea.KeyTab, tea.KeyLeft, '6')
	if p.input != 0 || p.output != 0 || m.Muted() {
		t.Fatal("changed transport or global gains")
	}
	keys(tea.KeyEsc)
	deliverAmp(t, &p, sendLibrary(&p, 'p'))
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	n := p.amp.Next
	if n == nil {
		t.Fatal(p.View().Content)
	}
	p = newPanel(&n.Mono.Controls, "RIG", n.Preset)
	p.amp = &AmpPort{RigDir: dir}
	p.width, p.height = 80, 24
	keys('5', 'x', tea.KeyRight, tea.KeyTab, tea.KeyLeft, tea.KeyTab, tea.KeyLeft, tea.KeyLeft, 's', 'X')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	check := func(name string, mix float32) {
		t.Helper()
		q, err := config.LoadRig(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		ready, err := library.Prepare(q)
		if err != nil {
			t.Fatal(err)
		}
		b := ready.Mono.Settings().Blocks
		if !b[0].Bypass || b[0].InDB != 1 || b[0].OutDB != -1 || b[0].Mix != mix || b[1].OutDB != -2 || b[1].Mix != .99 || b[2].InDB != -1 || b[2].OutDB != 1 || b[2].Mix != .5 {
			t.Fatal(b[:3])
		}
	}
	check("X", .98)
	keys(tea.KeyLeft, 's')
	deliverAmp(t, &p, sendLibrary(&p, 'y'))
	keys('0', 'S', 'Y')
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	check("X", .97)
	check("Y", 1)
}

func TestDemoStageMix(t *testing.T) {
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
	keys('x', tea.KeyRight, tea.KeyDown, tea.KeyTab, tea.KeyLeft, tea.KeyDown, tea.KeyTab, tea.KeyLeft)
	panelView(t, p, "+1 dB", "-1 dB", "99%", "Tab", "q Quit")
	keys('s', 'y', 'o', tea.KeyEnter, 'o', tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyEnter, 'x')
	panelView(t, p, "+1 dB", "-1 dB", "99%")
	keys(tea.KeyDown, tea.KeyDown, tea.KeyTab, tea.KeyTab)
	for range 110 {
		keys(tea.KeyLeft)
	}
	for _, p.width = range []int{38, 55, 80} {
		for p.height = 10; p.height <= 26; p.height++ {
			panelView(t, p, "0%]", "q Quit", "Muted", "MIX")
		}
	}
	keys('0', tea.KeyTab)
	for range 75 {
		keys(tea.KeyLeft)
	}
	panelView(t, p, "[-60 dB]")
	for range 80 {
		keys(tea.KeyRight)
	}
	panelView(t, p, "[+12 dB]")
	keys('0', tea.KeyEnter)
	panelView(t, p, "GATE", "x Mix")
}

func TestAutoNAMLiveEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "amp.nam")
	data := []byte(`{"metadata":{"input_level_dbu":15},"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	spec := dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", Role: "amp_cab", File: path, Mix: 1}}}
	m, err := spec.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.ApplyAutoNAM(new(11.))
	p := newPanel(&m.Controls, "RIG", config.Preset{Rig: &spec})
	p.amp = &AmpPort{RigDir: filepath.Dir(path)}
	p.width, p.height = 100, 40
	panelView(t, p, "IN 1 Auto -4.00 dB", "Cab in NAM")
	p.width, p.height = 38, 10
	sendLibrary(&p, '?')
	sendLibrary(&p, tea.KeyEnd)
	panelView(t, p, "IN 1 Auto -4.00 dB", "Cab in NAM")
	sendLibrary(&p, '?')
	p.width, p.height = 100, 40
	m.SetMuted(false)
	const notice = "Mute before switching automatic NAM trim"
	if !p.stageMixKey("x", false) || !p.stageMixKey("right", false) || p.saveNotice != notice {
		t.Fatal(p.saveNotice)
	}
	p.goPage(1)
	p.field = 1
	if !p.editKey("left") || p.editNotice != notice || m.Settings().Blocks[0].InDB != 0 {
		t.Fatal(p.editNotice)
	}
	m.SetMuted(true)
	if !p.editKey("left") || m.Settings().Blocks[0].InDB != -1 || m.Correction(0).Input != 0 {
		t.Fatal("muted manual override")
	}
	if label, _ := p.soundStatus(); label != "IN 1 Manual -1 dB" {
		t.Fatal(label)
	}
	m.SetMuted(false)
	if !p.editKey("right") || m.Settings().Blocks[0].InDB != -1 {
		t.Fatal("live reset")
	}
}

func TestStageGainConfirmation(t *testing.T) {
	for _, mode := range []rune{'x', tea.KeyEnter} {
		model, _ := testCapture(t, t.TempDir())
		m, err := dsp.LoadSessionNAM(model, "", true)
		if err != nil {
			t.Fatal(err)
		}
		p := newPanel(&m.Controls, "Head", config.Preset{ModelFile: model})
		p.amp = &AmpPort{ModelFile: model, Blocks: m.SessionBlocks(model)}
		p.width, p.height = 38, 10
		key := func(k rune) { sendLibrary(&p, k) }
		key(mode)
		less := rune(tea.KeyLeft)
		if mode == tea.KeyEnter {
			less = tea.KeyDown
		}
		for range 24 {
			key(less)
		}
		key(tea.KeyTab)
		key(less)
		key('u')
		key('0')
		panelView(t, p, "Press 0 again", "1 OUT")
		applyPackMessage(&p, tea.KeyPressMsg{Code: '0', IsRepeat: true})
		if p.controls.Settings().Blocks[0].OutDB != -1 {
			t.Fatal("repeat confirmed reset")
		}
		key(tea.KeyTab)
		key(tea.KeyTab)
		key('0')
		panelView(t, p, "Press 0 again", "1 IN")
		if p.controls.Settings().Blocks[0].InDB != -24 {
			t.Fatal("confirmation crossed fields")
		}
		key('0')
		if p.controls.Settings().Blocks[0].InDB != 0 {
			t.Fatal("reset not applied")
		}
		key(tea.KeyTab)
		key('0')
		key('m')
		key('0')
		if p.controls.Settings().Blocks[0].OutDB != 0 {
			t.Fatal("muted reset blocked")
		}
		key('u')
		key(tea.KeyTab)
		key(less)
		key('0')
		if p.controls.Settings().Blocks[0].Mix != 1 {
			t.Fatal("wet mix reset blocked")
		}
	}
}
