package audio

import (
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func BenchmarkNAMPreparation(b *testing.B) {
	path := budgetWaveNet(b, 16)
	p := config.Preset{ModelFile: path}
	r := dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}
	run := func(name string, load func() (*dsp.Mono, error)) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				m, err := load()
				if err != nil || !m.Muted() {
					b.Fatal("expected a fresh muted processor", err)
				}
			}
		})
	}
	run("unchecked", func() (*dsp.Mono, error) { return PrepareNAM(p, false) })
	run("checked", func() (*dsp.Mono, error) { return PrepareNAM(p, true) })
	run("library", func() (*dsp.Mono, error) {
		ready, err := library.Prepare(config.Preset{Rig: &r})
		if err != nil {
			return nil, err
		}
		return ready.Mono, nil
	})
	run("2x", r.Prepare2x)
}
