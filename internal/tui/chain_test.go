package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestDemoChainFocus(t *testing.T) {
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
	keys(tea.KeyEnter, '[')
	panelView(t, p, "No adjacent pedal or amp")
	keys(tea.KeyEsc, 'p', '2', tea.KeyDown, tea.KeyEnter, tea.KeyEnter, tea.KeyRight, tea.KeyRight)
	panelView(t, p, "Space", "Replace", "Silk Comp", "› 3 POST")
	repeated := tea.KeyPressMsg{Code: tea.KeyDelete, IsRepeat: true}
	updated, _ := p.Update(repeated)
	if updated.(panel).chooser != nil {
		t.Fatal("repeat opened removal")
	}

	keys(' ', tea.KeyUp, tea.KeyTab, tea.KeyDown, tea.KeyTab, tea.KeyDown, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	b := p.demoStages[2]
	if p.demoBlocks()[2].ID != "Red Boost" || !b.Bypass || b.InDB != 1 || b.OutDB != -1 || b.Mix != .99 {
		t.Fatal(b, p.demoBlocks())
	}
	keys(tea.KeyEnter, tea.KeyRight, tea.KeyRight, '[')
	if p.demoBlocks()[1].ID != "Red Boost" || p.demoStages[1] != b {
		t.Fatal(p.demoBlocks())
	}
	keys(tea.KeyEnter, tea.KeyRight, tea.KeyRight, tea.KeyDelete, tea.KeyEsc)
	if len(p.demoBlocks()) != 4 {
		t.Fatal("cancel removed stage")
	}
	keys(tea.KeyDelete, 'y', 'S', 'Z', tea.KeyEnter, 'o', tea.KeyEnd, tea.KeyEnter)
	if len(p.demoBlocks()) != 3 || p.demoBlocks()[2].Kind != "ir" || p.demoStages[1] != b {
		t.Fatal(p.demoBlocks())
	}
	keys('n', tea.KeyDown, tea.KeyEnter)
	if p.demoBlocks()[2].ID != "Pearl 22" {
		t.Fatal(p.demoBlocks())
	}
	keys(tea.KeyEnter, tea.KeyLeft, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	if p.demoCab != "1×12 Alnico.wav" {
		t.Fatal(p.demoCab)
	}
	keys(tea.KeyEnter, tea.KeyLeft, tea.KeyDelete, 'y')
	if p.demoCab != "" {
		t.Fatal("cab survived")
	}
	keys(tea.KeyEnter, tea.KeyDelete, 'y')
	if p.demoBlocks()[0].ID != "Red Boost" || p.demoStages[0] != b {
		t.Fatal(p.demoBlocks())
	}
	p.width, p.height = 38, 10
	keys(tea.KeyEnter, tea.KeyRight, tea.KeyTab, tea.KeyTab, tea.KeyDown)
	panelView(t, p, "99%", "Muted")
	keys(tea.KeyEsc)
	if p.quitting || p.stageMix.active {
		t.Fatal("esc")
	}
}

// Like the real Amp chooser, a pedal chosen from the chain without an amp can
// only be replaced or removed. PRE and POST have no meaning there.
func TestDemoChainPedalWithoutAmp(t *testing.T) {
	keys := func(p *panel, keys ...rune) {
		t.Helper()
		for _, k := range keys {
			if sendLibrary(p, k) != nil {
				t.Fatal("unexpected IO")
			}
			p.View()
		}
	}
	p := newDemo()
	p.width, p.height = 80, 24
	p.demoStages[2].Mix = .97
	p.removeDemoBlock(1)
	if len(p.demoBlocks()) != 2 || p.demoStages[1].Mix != .97 {
		t.Fatal(p.demoBlocks(), p.demoStages)
	}
	keys(&p, tea.KeyEnter, tea.KeyEnter)
	panelView(t, p, "Enter Replace")
	keys(&p, '2', '+', '1', tea.KeyDown, tea.KeyEnter)
	if blocks := p.demoBlocks(); len(blocks) != 2 || blocks[0].ID != "Silk Comp" || p.demoStages[1].Mix != .97 || p.demoStages[0].Mix != 1 {
		t.Fatal(blocks, p.demoStages)
	}

	// Seven pedals fill all but one stage. POST once indexed past the end.
	p = newDemo()
	p.width, p.height = 80, 24
	p.demoCab = ""
	p.removeDemoBlock(1)
	for range 6 {
		p.demoPedals = append(p.demoPedals, p.demoPedals[0])
	}
	p.demoPre = len(p.demoPedals)
	keys(&p, tea.KeyEnter, tea.KeyEnter, '2', tea.KeyEnter)
	if len(p.demoBlocks()) != 7 {
		t.Fatal(p.demoBlocks())
	}
}

func TestChainFocus(t *testing.T) {
	dir := t.TempDir()
	model, data := testCapture(t, dir)
	replacement := filepath.Join(dir, "A.nam")
	if err := os.WriteFile(replacement, data, 0600); err != nil {
		t.Fatal(err)
	}
	q := config.Preset{Name: "Stack", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{
		{ID: "drive", Kind: "nam", Role: "pedal", File: model, Mix: 1},
		{ID: "head", Kind: "nam", Role: "amp_head", File: model, Mix: .8},
		{ID: "boost", Kind: "nam", Role: "pedal", File: model, Mix: .5},
	}}}
	r, err := library.Prepare(q)
	if err != nil {
		t.Fatal(err)
	}
	var p panel
	start := func(q config.Preset, m *dsp.Mono) {
		p = newPanel(&m.Controls, "Amp", q)
		p.amp = &AmpPort{Dir: dir, RigDir: dir}
		p.width, p.height = 80, 24
	}
	start(r.Preset, r.Mono)
	keys := func(keys ...rune) {
		t.Helper()
		for _, k := range keys {
			if sendLibrary(&p, k) != nil {
				t.Fatal("unexpected command")
			}
		}
	}
	apply := func(k rune) {
		t.Helper()
		deliverAmp(t, &p, sendLibrary(&p, k))
		n := p.amp.Next
		if n == nil || !n.Mono.Muted() {
			t.Fatal(p.View().Content)
		}
		start(n.Preset, n.Mono)
	}
	keys(tea.KeyEnter, tea.KeyLeft, ' ', tea.KeyUp, tea.KeyTab, tea.KeyDown, tea.KeyTab, tea.KeyUp)
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "Pedal #3")
	apply(tea.KeyEnter)
	b := p.rig.Blocks[2]
	if b.File != replacement || b.InDB != 1 || b.OutDB != -1 || b.Mix != .51 || !b.Bypass || p.rig.Blocks[0].File != model {
		t.Fatal(b)
	}
	keys(tea.KeyEnter, tea.KeyLeft)
	apply('[')
	if p.rig.Blocks[1].ID != "boost" || p.rig.Blocks[2].ID != "head" {
		t.Fatal(p.rig.Blocks)
	}
	keys(tea.KeyEnter, tea.KeyLeft, tea.KeyDelete)
	apply('y')
	if len(p.rig.Blocks) != 2 || p.rig.Blocks[1].ID != "boost" {
		t.Fatal(p.rig.Blocks)
	}
	deliverAmp(t, &p, sendLibrary(&p, 'n'))
	apply(tea.KeyEnter)
	if p.rig.Blocks[2].File != replacement || p.rig.Blocks[1].Mix != .51 {
		t.Fatal(p.rig.Blocks)
	}
}

func TestStandaloneChain(t *testing.T) {
	dir := t.TempDir()
	model, data := testCapture(t, dir)
	other := filepath.Join(dir, "A.nam")
	if err := os.WriteFile(other, data, 0600); err != nil {
		t.Fatal(err)
	}
	mono, err := dsp.LoadSessionNAM(model, "", true)
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&mono.Controls, "NAM", config.Preset{ModelFile: model})
	p.width, p.height = 80, 24
	p.amp = &AmpPort{Dir: dir, ModelFile: model, Blocks: mono.SessionBlocks(model)}
	for _, key := range []rune{tea.KeyEnter, tea.KeyUp, tea.KeyTab, tea.KeyTab, tea.KeyDown} {
		sendLibrary(&p, key)
	}
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "Amp #1")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	next := p.amp.Next
	if next == nil || !next.Mono.Muted() || next.Preset.Rig == nil {
		t.Fatal(p.View().Content)
	}
	b := next.Preset.Rig.Blocks[0]
	if b.File != other || b.InDB != 1 || b.Mix != .99 {
		t.Fatal(b)
	}
}

func TestDemoChainDry(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	for _, key := range []rune{'o', tea.KeyEnter, tea.KeyEnter, tea.KeyDelete, 'y'} {
		sendLibrary(&p, key)
	}
	panelView(t, p, "Dry", "Muted")
	if len(p.demoBlocks()) != 0 || p.canSaveRig() {
		t.Fatal("nonempty dry session")
	}
	sendLibrary(&p, 'n')
	sendLibrary(&p, tea.KeyEnter)
	if len(p.demoBlocks()) != 1 || p.demoStages[0].Mix != 1 {
		t.Fatal(p.demoBlocks())
	}
}
