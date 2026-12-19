package tui

import (
	"io"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// RunDemo runs the panel without starting an audio stream.
func RunDemo(in io.Reader, out io.Writer) error {
	_, err := tea.NewProgram(newDemo(), tea.WithInput(in), tea.WithOutput(out)).Run()
	return err
}

func newDemo() panel {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "DEMO (silent) / BYPASS", config.Preset{})
	p.demoStages = defaultDemoStages()
	for i, d := range demoRigs {
		p.demoSaved = append(p.demoSaved, demoSnapshot{stages: p.demoStages, name: d.name, index: i, cab: d.cab + ".wav", knobs: d.knobs(), pedal: d.pedal})
	}
	p.demoPedal = demoRigs[0].pedal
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

func defaultDemoStages() [switchCount]dsp.BlockEdit {
	var stages [switchCount]dsp.BlockEdit
	for i := range stages {
		stages[i].Mix = 1
	}
	return stages
}

type demoSnapshot struct {
	stages        [switchCount]dsp.BlockEdit
	pedal         string
	hasGains      bool
	name          string
	index         int
	cab           string
	knobs         knobSettings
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
		if p.demoPedal != "" {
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
	} else if c.stage == pedalStage && p.demoPedal != "" {
		c.selected = namChoice{path: p.demoPedal + ".nam"}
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
		c.selected = c.visible[c.list.move(msg, i, p.height-4)]
	case "enter":
		p.mute(true)
		p.applyDemoChoice(i)
		p.stageMix = stageMixFocus{}
		p.controls.SetGains(p.input, p.output)
		p.closeChooser()
	}
}

func (p *panel) applyDemoChoice(i int) {
	c := p.chooser
	switch {
	case c.stage == ampStage:
		p.demoIndex = i
	case c.selected == removePedal:
		p.demoPedal = ""
		p.demoStages[pedalSwitch] = dsp.BlockEdit{Mix: 1}
	case c.stage == pedalStage:
		p.demoNAM, p.demoPedal = false, demoRigs[i].pedal
	case c.selected == removeCab:
		p.demoCab = ""
		p.demoStages[cabSwitch] = dsp.BlockEdit{Mix: 1}
	case c.cab:
		p.demoCab = c.selected.path
	case i >= len(demoRigs):
		d := p.demoSaved[i-len(demoRigs)]
		p.demoStages = d.stages
		p.demoSource, p.demoPedal = d.name, d.pedal
		p.demoNAM, p.demoIndex, p.demoCab, p.demoKnobs = false, d.index, d.cab, d.knobs
		if d.hasGains {
			p.input, p.output = d.input, d.output
		}
	default:
		p.demoSource, p.demoCab, p.demoPedal = "", "", ""
		p.demoStages = defaultDemoStages()
		p.demoNAM, p.demoIndex = true, i
		p.demoKnobs = knobSettings{db: [4]int{-55}}
	}
}

func (p panel) demoChoiceLines(w int, state string) []string {
	c := p.chooser
	title, hint, action := "Tones", "Choose a NAM or Rig", "Load muted"
	if c.cab {
		title, hint = "CAB IR", demoRigs[p.demoIndex].amp+".nam · Cab: None"
		if p.demoCab != "" {
			hint = demoRigs[p.demoIndex].amp + ".nam · " + p.demoCab
			action = "Replace muted"
		}
		if c.selected == removeCab {
			action = "Remove muted"
		}
	}
	if c.stage == pedalStage {
		title, hint = "PEDAL NAM", "Add before "+demoRigs[p.demoIndex].amp+".nam"
		if p.demoPedal != "" {
			hint = p.demoPedal + ".nam → " + demoRigs[p.demoIndex].amp + ".nam"
			action = "Replace muted"
		}
		if c.selected == removePedal {
			action = "Remove muted"
		}
	}
	if c.stage == ampStage {
		title, hint, action = "AMP NAM", "Replace "+demoRigs[p.demoIndex].amp+".nam · Keep other stages", "Replace muted"
	}
	if !c.cab && c.stage == "" && len(p.demoSaved) > len(demoRigs) {
		hint = "End · Newest Rig"
	}
	lines := []string{accent.Render(title) + "  DEMO (silent)  " + state, hint}
	i := slices.Index(c.visible, c.selected)
	lines = append(lines, c.list.lines(i, w, min(p.height-4, len(c.visible)), toneLabel)...)
	// Preview the same selection on a copy without changing the live panel.
	if w >= 54 && p.height-len(lines) >= 9 {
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

func (p *panel) saveDemo(name string, overwrite bool) {
	d := demoSnapshot{stages: p.demoStages, pedal: p.demoPedal, hasGains: true, name: name, index: p.demoIndex, cab: p.demoCab, knobs: p.demoKnobs, input: p.input, output: p.output}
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
	p.saveNotice = "Saved · o Tones → " + name
	p.closeChooser()
}
