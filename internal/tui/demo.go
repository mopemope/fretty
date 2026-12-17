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
