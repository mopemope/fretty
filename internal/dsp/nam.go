package dsp

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
	"github.com/mopemope/fretty.go/internal/wavenet"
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
type namFile struct {
	*nam.File
	wave *wavenet.Plan
}

type namSource struct {
	file *namFile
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
	if err := checkNAMWork(data, maxNAMWork); err != nil {
		return nil, err
	}
	f, err := nam.Parse(data)
	if err != nil {
		return nil, err
	}
	if f.SampleRate != 48000 {
		return nil, fmt.Errorf("effective rate %g Hz", f.SampleRate)
	}
	file := &namFile{File: f}
	if f.Architecture == "WaveNet" && len(f.Sizes) == 0 {
		file.wave = wavenet.Parse(data)
	}
	return &namSource{file: file, data: data}, nil
}

// Budget the entire document before the dependency parses it. Its legacy
// JSON decoder accepts case variants of model wrapper fields, including
// nested models; checking only the exact top-level "config" misses those.
func checkNAMWork(data []byte, cap float64) error {
	work, err := namWork(jsontext.NewDecoder(bytes.NewReader(data)))
	if err != nil {
		return err
	}
	if !(work <= cap) {
		return errNAMConfig
	}
	return nil
}

// maxNAMWork bounds the float32 values that parsing may allocate, about
// 1 GiB. Supported captures stay far below it (a standard WaveNet needs
// about 6 M), while a configuration with absurd sizes is rejected before
// nam.Parse sizes buffers from it, which would end the process.
const maxNAMWork = 1 << 28

var errNAMConfig = errors.New("NAM configuration sizes exceed the supported limit")

// namWork estimates parse-time allocation from the sizes a configuration
// declares, including nested models. Each object contributes its layer
// weights (count × channels² × kernel, with headroom for gating and copies)
// and its history and block buffers (channels × dilated taps and spans).
func namWork(dec *jsontext.Decoder) (float64, error) {
	switch dec.PeekKind() {
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return 0, err
		}
		var work float64
		for dec.PeekKind() != ']' {
			w, err := namWork(dec)
			if err != nil {
				return 0, err
			}
			work += w
		}
		_, err := dec.ReadToken()
		return work, err
	case '{':
	default:
		return 0, dec.SkipValue()
	}
	if _, err := dec.ReadToken(); err != nil {
		return 0, err
	}
	var work, dilated float64
	channels, kernel, layers := 1.0, 1.0, 1.0
	for dec.PeekKind() != '}' {
		tok, err := dec.ReadToken()
		if err != nil {
			return 0, err
		}
		key := tok.String()
		if key == "weights" || key == "metadata" {
			if err := dec.SkipValue(); err != nil {
				return 0, err
			}
			continue
		}
		// Numbers directly or in a flat array. Nested objects are separate.
		var largest, sum, count float64
		number := func() error {
			tok, err := dec.ReadToken()
			if err != nil {
				return err
			}
			// An out-of-range number reads as ±Inf, which exceeds the limit.
			v, _ := tok.Float()
			v = math.Abs(v)
			largest, sum, count = max(largest, v), sum+v, count+1
			return nil
		}
		switch dec.PeekKind() {
		case '0':
			err = number()
		case '[':
			if _, err = dec.ReadToken(); err != nil {
				return 0, err
			}
			for err == nil && dec.PeekKind() != ']' {
				if dec.PeekKind() == '0' {
					err = number()
					continue
				}
				var w float64
				w, err = namWork(dec)
				work += w
			}
			if err == nil {
				_, err = dec.ReadToken()
			}
		default:
			var w float64
			w, err = namWork(dec)
			work += w
		}
		if err != nil {
			return 0, err
		}
		if count == 0 {
			continue
		}
		switch key {
		case "kernel_size", "kernel_sizes":
			kernel, layers = max(kernel, largest), max(layers, count)
		case "dilations":
			dilated, layers = dilated+sum, max(layers, count)
		case "head_dilation", "receptive_field":
			dilated += sum
		case "num_layers":
			layers = max(layers, largest)
		case "channels", "input_size", "condition_size", "head_size", "hidden_size", "bottleneck",
			"in_channels", "out_channels", "groups", "groups_input", "groups_input_mixin", "allowed_channels":
			channels = max(channels, largest)
		}
	}
	if _, err := dec.ReadToken(); err != nil {
		return 0, err
	}
	return work + 8*layers*channels*channels*kernel + 2*channels*(kernel*dilated+layers*4096), nil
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
	if processor == nil && f.wave != nil {
		processor, backend = f.wave.New(), "WaveNet AVX2"
	}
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
	return &Mono{Controls: Controls{backend: backend}, model: processor, info: info, dryGain: 1}, nil
}

// RigBuilder's zero value starts a single preparation job. Use it serially
// and discard it after building the probe and playback instances. Only the
// parsed files are shared, never a processor or its history.
type RigBuilder struct {
	files map[string]*namFile
}

func (b *RigBuilder) Prepare(r Rig) (*Mono, error)   { return b.prepare(r, 1) }
func (b *RigBuilder) Prepare2x(r Rig) (*Mono, error) { return b.prepare(r, 2) }

// ReadBlockAsset reopens and verifies the asset for each build. Only reuse
// parsing for the actual SHA-256 of those bytes, independent of path or size.
func (b *RigBuilder) source(data []byte, hash string) (*namSource, error) {
	if f := b.files[hash]; f != nil {
		return &namSource{file: f, data: data}, nil
	}
	src, err := parseNAM(data)
	if err == nil {
		if b.files == nil {
			b.files = make(map[string]*namFile)
		}
		b.files[hash] = src.file
	}
	return src, err
}
