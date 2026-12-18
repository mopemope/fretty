package audio

import (
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// PrepareNAM loads a standalone capture and applies its session gains before
// any device is opened. The caller passes this fresh processor to playback.
func PrepareNAM(preset config.Preset, check bool) (*dsp.Mono, error) {
	load := dsp.LoadNAM
	if check {
		load = dsp.LoadCheckedNAM
	}
	mono, err := load(preset.ModelFile)
	if err != nil {
		return nil, err
	}
	mono.SetGains(preset.InputDB, preset.OutputDB)
	return mono, nil
}
