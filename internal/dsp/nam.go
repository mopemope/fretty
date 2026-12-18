package dsp

import (
	"encoding/json/v2"
	"fmt"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

type namProcessor interface{ Process(in, out []float32) }

// NAMInfo describes a validated mono model. Name is optional metadata.
type NAMInfo struct {
	Name, Architecture, Version, Backend    string
	SampleRate                              float64
	Size, GearType                          string
	Sizes                                   []float64
	Loudness, InputLevelDBu, OutputLevelDBu *float64
}

// NewNAM builds and prewarms a private mono model off the audio thread.
// The processor starts muted. A failed load never falls back to bypass.
func NewNAM(data []byte) (*Mono, error) {
	return NewSizedNAM(data, "default")
}

func NewSizedNAM(data []byte, size string) (*Mono, error) {
	src, err := parseNAM(data)
	if err != nil {
		return nil, err
	}
	return src.build(size)
}

// Only the parsed specification is reusable. Every build creates fresh
// history and prewarms a private processor, including the optional A2 path.
type namSource struct {
	file *nam.File
	data []byte
}

func parseNAM(data []byte) (*namSource, error) {
	if len(data) > maxNAMBytes {
		return nil, errNAMSize
	}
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
	return &namSource{file: f, data: data}, nil
}

func (src *namSource) build(size string) (*Mono, error) {
	f := src.file
	value := 1.0
	switch size {
	case "default", "full": // New delegates to NewSized(1).
	case "smallest":
		supported := false
		for _, v := range f.Sizes {
			if v > 0 && v <= 1 {
				supported = true
			}
		}
		if !supported {
			return nil, fmt.Errorf("Fixed-size NAM. Use default or full instead of smallest")
		}
		value = 0
	default:
		return nil, fmt.Errorf("Set size to default, smallest or full")
	}
	processor, backend := tryA2(src.data, value)
	if processor == nil {
		var err error
		processor, err = f.NewSized(value)
		if err != nil {
			return nil, err
		}
		backend = "Go"
	}
	info := NAMInfo{
		Backend: backend,
		Sizes:   f.Sizes, Size: size, GearType: f.Metadata.GearType,
		Loudness: f.Metadata.Loudness, InputLevelDBu: f.Metadata.InputLevelDBu, OutputLevelDBu: f.Metadata.OutputLevelDBu,
		Name: f.Metadata.Name, Architecture: f.Architecture,
		Version: f.Version, SampleRate: f.SampleRate,
	}
	return &Mono{model: processor, info: info, dryGain: 1}, nil
}

// RigBuilder's zero value starts a single preparation job. Use it serially
// and discard it after building the probe and playback instances. Only the
// parsed files are shared, never a processor or its history.
type RigBuilder struct {
	files map[string]*nam.File
}

func (b *RigBuilder) Prepare(r Rig) (*Mono, error)   { return b.prepare(r, false) }
func (b *RigBuilder) Prepare2x(r Rig) (*Mono, error) { return b.prepare(r, true) }

// ReadBlockAsset reopens and verifies the asset for each build. Only reuse
// parsing for the actual SHA-256 of those bytes, independent of path or size.
func (b *RigBuilder) source(data []byte, hash string) (*namSource, error) {
	if f := b.files[hash]; f != nil {
		return &namSource{file: f, data: data}, nil
	}
	src, err := parseNAM(data)
	if err == nil {
		if b.files == nil {
			b.files = make(map[string]*nam.File)
		}
		b.files[hash] = src.file
	}
	return src, err
}
