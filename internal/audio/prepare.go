package audio

import (
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// PrepareNAM loads a standalone capture and applies its session gains before
// any device is opened. The caller passes this fresh processor to playback.
func PrepareNAM(preset config.Preset, check bool) (*dsp.Mono, error) {
	return prepareCapture(preset, "", check)
}

func prepareCapture(preset config.Preset, hash string, check bool) (*dsp.Mono, error) {
	mono, err := dsp.LoadSessionNAM(preset.ModelFile, hash, check)
	if err != nil {
		return nil, err
	}
	mono.SetGains(preset.InputDB, preset.OutputDB)
	return mono, nil
}
