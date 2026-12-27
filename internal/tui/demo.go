package tui

import (
	"io"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// RunDemo runs the panel without starting an audio stream.
func RunDemo(in io.Reader, out io.Writer) error {
	model := newDemo()
	model.display = displayDefaults()
	_, err := tea.NewProgram(model, tea.WithInput(in), tea.WithOutput(out)).Run()
	return err
}

func newDemo() panel {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "DEMO (silent) / BYPASS", config.Preset{})
	p.demoStages = defaultDemoStages()
	for i, d := range demoRigs {
		p.demoSaved = append(p.demoSaved, demoSnapshot{stages: p.demoStages, name: d.name, index: i, cab: d.cab + ".wav", knobs: d.knobs(), pre: 1, pedals: []string{d.pedal}})
	}
	p.demoPre, p.demoPedals = p.demoSaved[0].pre, p.demoSaved[0].pedals
	p.demoSource, p.demoCab, p.demoKnobs = p.demoSaved[0].name, p.demoSaved[0].cab, p.demoSaved[0].knobs
	// One positive sample per meter interval follows a repeating pick decay.
	level := float32(0.5)
	p.demoTick = func() {
		sample := []float32{level}
		mono.Process(sample, sample)
		mono.PublishPeaks(dsp.Peaks{Input: level, Output: sample[0]})
		level *= 0.6
		if level < 0.005 {
			level = 0.5
		}
	}
	p.markAmpClean()
	return p
}

// These presets are display data only. The silent meter source stays dry.
type demoRig struct {
	name, pedal, amp, cab      string
	gate, bass, middle, treble int
}

var demoRigs = [...]demoRig{
	{"Sunset Crunch", "Gold Drive", "Ember 45", "2×12 Open", -52, 2, 3, -1},
	{"Glass Clean", "Silk Comp", "Pearl 22", "1×12 Alnico", -60, 1, -2, 3},
	{"Midnight Lead", "Red Boost", "Onyx 100", "4×12 Closed", -44, 3, -1, 2},
}

func (d demoRig) knobs() knobSettings {
	return knobSettings{true, [4]int{d.gate, d.bass, d.middle, d.treble}}
}

func defaultDemoStages() [8]dsp.BlockEdit {
	var stages [8]dsp.BlockEdit
	for i := range stages {
		stages[i].Mix = 1
	}
	return stages
}

type demoSnapshot struct {
	stages        [8]dsp.BlockEdit
	pedals        []string
	pre           int
	noAmp         bool
	hasGains      bool
	memory        config.GainMemory
	name          string
	index         int
	cab           string
	knobs         knobSettings
	fx            dsp.FX
	input, output int
}

// Keep the demo list in memory. Nothing here goes through the file scanner
// or the stopped audio switch.
func (p *panel) openDemoChoices(key string) {
	cab := key == "c"
	c := &chooser{cab: cab}
	switch key {
	case "p":
		c.stage = pedalStage
		_, c.namTargets = library.PedalTargets(p.demoBlocks())
	case "n":
		c.stage = ampStage
	}
	for _, d := range demoRigs {
		if c.stage == pedalStage {
			c.visible = append(c.visible, namChoice{path: d.pedal + ".nam"})
		} else if c.stage == ampStage {
			c.visible = append(c.visible, namChoice{path: d.amp + ".nam"})
		} else if cab {
			c.visible = append(c.visible, namChoice{path: d.cab + ".wav"})
		} else {
			c.visible = append(c.visible, namChoice{path: "NAM   " + d.amp + ".nam"})
		}
	}
	if c.stage == pedalStage {
		if len(p.demoPedals) > 0 {
			c.visible = append(c.visible, removePedal)
		}
	} else if !cab && c.stage == "" {
		for i, saved := range p.demoSaved {
			prefix := "SAVED "
			if i < len(demoRigs) {
				prefix = "RIG   "
			}
			c.visible = append(c.visible, namChoice{path: prefix + saved.name})
		}
	} else if cab && p.demoCab != "" {
		c.visible = append(c.visible, removeCab)
	}
	c.selected = c.visible[0]
	if c.stage == ampStage {
		c.selected = c.visible[p.demoIndex]
	} else if c.stage == pedalStage && len(p.demoPedals) > 0 {
		c.selected = namChoice{path: p.demoPedals[0] + ".nam"}
	} else if cab && p.demoCab != "" {
		c.selected = namChoice{path: p.demoCab}
	}
	c.list.reset(c.visible)
	p.chooser = c
}

func (p *panel) demoChoiceKey(msg tea.KeyPressMsg) {
	c := p.chooser
	i := slices.Index(c.visible, c.selected)
	switch msg.Keystroke() {
	case "up", "down", "home", "end":
		c.status = ""
		c.selected = c.visible[c.list.move(msg, i, p.height-4)]
	case "enter":
		if p.demoFull() {
			c.status = "Maximum of 8 stages"
			return
		}
		p.muteFor("Load")
		p.edits = ampHistory{}
		p.applyDemoChoice(i)
		if (p.knob == gainKnob || toneKnob(p.knob)) && p.demoNoAmp {
			p.knob = 0
		}
		if c.cab || c.stage != "" {
			p.saveNotice = c.loadNotice(config.Preset{})
		} else {
			if p.demoNAM {
				p.saveNotice = "Loaded NAM · " + p.demoAmpLabel()
			} else {
				p.saveNotice = "Loaded Rig · " + cleanLabel(p.demoSource)
			}
			p.markAmpClean()
		}
		p.stageMix = stageMixFocus{}
		p.controls.SetGains(p.input, p.output)
		p.closeChooser()
	}
}

func (p *panel) applyDemoChoice(i int) {
	c := p.chooser
	switch {
	case c.stage == ampStage:
		if p.demoNoAmp {
			p.demoNoAmp = false
			p.insertDemoStage(p.demoPre)
		}
		p.demoIndex = i
	case c.stage == pedalStage:
		row := c.namRow
		if c.selected == removePedal {
			p.removeDemoBlock(c.namTargets[row])
			return
		}
		p.demoPedals = slices.Clone(p.demoPedals)
		switch {
		case c.addPedal || len(p.demoPedals) == 0:
			row = p.demoPre
			index := row
			if c.afterAmp {
				row = len(p.demoPedals)
				index = row + 1
			} else {
				p.demoPre++
			}
			p.demoNAM = false
			p.demoPedals = slices.Insert(p.demoPedals, row, demoRigs[i].pedal)
			p.insertDemoStage(index)
		default:
			p.demoPedals[row] = demoRigs[i].pedal
		}
	case c.selected == removeCab:
		p.removeDemoBlock(len(p.demoBlocks()) - 1)
	case c.cab:
		p.demoCab = c.selected.path
	case i >= len(demoRigs):
		p.pairs = fxPairs{}
		d := p.demoSaved[i-len(demoRigs)]
		p.demoStages, p.demoPre, p.demoNoAmp = d.stages, d.pre, d.noAmp
		p.demoSource, p.demoPedals, p.demoFX = d.name, d.pedals, d.fx
		p.demoNAM, p.demoIndex, p.demoCab, p.demoKnobs = false, d.index, d.cab, d.knobs
		if d.hasGains {
			p.input, p.output = d.input, d.output
		}
		p.restoreGainMemory(d.memory)
	default:
		p.pairs = fxPairs{}
		p.restoreGainMemory(config.GainMemory{})
		p.demoSource, p.demoCab, p.demoPedals, p.demoPre = "", "", nil, 0
		p.demoStages = defaultDemoStages()
		p.demoNAM, p.demoIndex, p.demoNoAmp = true, i, false
		p.demoFX = dsp.FX{}
		p.demoKnobs = knobSettings{db: [4]int{-55}}
	}
}

func (p panel) demoChoiceLines(w int, state string) []string {
	c := p.chooser
	title, hint, action := "Tones", "Choose a NAM or Rig", "Load muted"
	if c.cab {
		title, hint = "CAB IR", p.demoAmpLabel()+" · Cab: None"
		if p.demoCab != "" {
			hint = p.demoAmpLabel() + " · " + p.demoCab
			action = "Replace muted"
		}
		if c.selected == removeCab {
			action = "Remove muted"
		}
	}
	if c.stage == pedalStage {
		title, hint, action = "PEDAL NAM", c.pedalPosition(), "Add muted"
		if !c.addPedal && len(c.namTargets) > 0 {
			hint = pedalLabel(c.namTargets[c.namRow], p.demoPre, p.demoPedals[c.namRow]+".nam")
			action = "Replace muted"
		}
		if c.selected == removePedal {
			action = "Remove muted"
		}
	}
	if c.stage == ampStage {
		title, hint, action = "AMP NAM", "Replace "+demoRigs[p.demoIndex].amp+".nam · Keep other stages", "Replace muted"
		if p.demoNoAmp {
			hint, action = "Add amp", "Add muted"
		}
	}
	if !c.cab && c.stage == "" && len(p.demoSaved) > len(demoRigs) {
		hint = "End · Newest Rig"
	}
	if !c.cab && c.stage == "" && p.ampUnsaved() {
		hint = unsavedLoadWarning
	}
	lines := []string{accent.Render(title) + "  DEMO (silent)  " + state, hint}
	i := slices.Index(c.visible, c.selected)
	if keys := c.pedalHint(); keys != "" {
		lines = append(lines, keys)
	}
	if c.status != "" {
		lines = append(lines, c.status)
	}
	lines = append(lines, c.list.lines(i, w, min(p.height-len(lines)-2, len(c.visible)), c.toneLabel)...)
	// Preview the same selection on a copy without changing the live panel.
	if w >= 54 && p.height-len(lines) >= 9 && !p.demoFull() {
		p.applyDemoChoice(i)
		lines = append(lines, "", section("PREVIEW", w))
		lines = append(lines, p.signalRack(w, 5)...)
	}
	lines = append(lines, make([]string, p.height-len(lines)-2)...)
	selectKey := binding("↑↓", "Select")
	if w < 40 {
		selectKey = binding("↑↓", "")
	}
	return append(lines, section("KEYS", w), strong.Render(shortHelp(selectKey, binding("Enter", action), binding("Esc", "Back"))))
}

func (p panel) demoSnapshot(name string) demoSnapshot {
	return demoSnapshot{stages: p.demoStages, pre: p.demoPre, noAmp: p.demoNoAmp, pedals: p.demoPedals, hasGains: true, memory: p.savedGainMemory(), name: name, index: p.demoIndex, cab: p.demoCab, knobs: p.demoKnobs, fx: p.demoFX, input: p.input, output: p.output}
}

func (p *panel) saveDemo(name string, overwrite bool) {
	d := p.demoSnapshot(name)
	i := slices.IndexFunc(p.demoSaved, func(s demoSnapshot) bool { return s.name == name })
	if overwrite && i >= 0 {
		p.demoSaved[i] = d
	} else if i >= 0 {
		p.chooser.status = "Rig already exists"
		return
	} else {
		p.demoSaved = append(p.demoSaved, d)
	}
	if !p.demoNAM {
		p.demoSource = name
	}
	p.markAmpClean()
	p.saveNotice = p.hint("Saved · o Tones → ") + cleanLabel(name)
	p.closeChooser()
}

func (p panel) demoFull() bool {
	c := p.chooser
	adding := c.stage == ampStage && p.demoNoAmp || c.cab && p.demoCab == "" || c.stage == pedalStage && (c.addPedal || len(p.demoPedals) == 0)
	return adding && len(p.demoBlocks()) >= len(p.demoStages)
}

func (p panel) demoBlocks() []dsp.Block {
	var blocks []dsp.Block
	for _, name := range p.demoPedals {
		blocks = append(blocks, dsp.Block{ID: name, Kind: "nam", Role: "pedal", File: name + ".nam"})
	}
	if !p.demoNoAmp {
		amp := demoRigs[p.demoIndex].amp
		blocks = slices.Insert(blocks, p.demoPre, dsp.Block{ID: amp, Kind: "nam", Role: "amp_head", File: amp + ".nam"})
	}
	if p.demoCab != "" {
		blocks = append(blocks, dsp.Block{ID: p.demoCab, Kind: "ir", Role: "cab", File: p.demoCab})
	}
	return blocks
}

func (p panel) demoAmpLabel() string {
	if p.demoNoAmp {
		return "No amp"
	}
	return demoRigs[p.demoIndex].amp + ".nam"
}

func (p *panel) insertDemoStage(i int) {
	copy(p.demoStages[i+1:], p.demoStages[i:])
	p.demoStages[i] = dsp.BlockEdit{Mix: 1}
}

func (p *panel) removeDemoBlock(i int) {
	p.edits = ampHistory{}
	blocks := p.demoBlocks()
	switch switchKind(blocks[i]) {
	case ampSwitch:
		if p.knob == gainKnob || toneKnob(p.knob) {
			p.knob = 0
		}
		p.demoNoAmp = true
		p.demoPre = len(p.demoPedals)
		p.demoNAM = false
	case pedalSwitch:
		_, targets := library.PedalTargets(blocks)
		row := slices.Index(targets, i)
		p.demoPedals = slices.Delete(slices.Clone(p.demoPedals), row, row+1)
		if row < p.demoPre {
			p.demoPre--
		}
	case cabSwitch:
		p.demoCab = ""
	}
	copy(p.demoStages[i:], p.demoStages[i+1:])
	p.demoStages[len(p.demoStages)-1] = dsp.BlockEdit{Mix: 1}
	if len(blocks) == 1 {
		p.pairs = fxPairs{}
		p.demoSource = ""
		p.demoFX = dsp.FX{}
		p.demoKnobs = knobSettings{db: [4]int{-55}}
	}
}
