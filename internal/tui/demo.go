package tui

import (
	"io"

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
	p.demoKnobs = demoRigs[0].knobs()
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
