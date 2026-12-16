package dsp

import (
	"encoding/json/v2"
	"fmt"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

// NewNAM builds and prewarms a private mono model off the audio thread.
// The processor starts muted. A failed load never falls back to bypass.
func NewNAM(data []byte) (*Mono, error) {
	// Parse defaults a missing sample rate to 48 kHz. Require it explicitly.
	var hdr struct {
		Rate float64 `json:"sample_rate"`
	}
	if err := json.Unmarshal(data, &hdr); err != nil {
		return nil, err
	}
	if hdr.Rate != 48000 {
		return nil, fmt.Errorf("expected explicit 48000 Hz, got %g", hdr.Rate)
	}
	f, err := nam.Parse(data)
	if err != nil {
		return nil, err
	}
	if f.SampleRate != 48000 {
		return nil, fmt.Errorf("effective rate %g Hz", f.SampleRate)
	}
	model, err := f.New()
	if err != nil {
		return nil, err
	}
	return &Mono{model: model, name: f.Metadata.Name}, nil
}
