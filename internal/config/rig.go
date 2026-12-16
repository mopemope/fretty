package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func LoadRig(path string) (Preset, error) {
	var raw struct {
		Pitch   dsp.Pitch        `json:"pitch"`
		Mixer   jsontext.Value   `json:"mixer"`
		Gate    dsp.Gate         `json:"gate"`
		Master  dsp.Master       `json:"master"`
		Version int              `json:"schema_version"`
		Name    string           `json:"name"`
		Input   *int             `json:"input_db"`
		Output  *int             `json:"output_db"`
		Blocks  []jsontext.Value `json:"blocks"`
	}
	st, err := os.Stat(path)
	if err != nil {
		return Preset{}, err
	}
	if !st.Mode().IsRegular() {
		return Preset{}, errors.New("rig は通常ファイルが必要です")
	}
	raw.Gate = dsp.DefaultGate()
	var value jsontext.Value
	if err := readJSON(path, &value); err != nil {
		return Preset{}, err
	}
	dec := jsontext.NewDecoder(bytes.NewReader(value))
	for {
		tok, err := dec.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil || tok.Kind() == 'n' {
			return Preset{}, errors.New("null または JSON が不正です")
		}
	}
	if err := json.Unmarshal(value, &raw, json.RejectUnknownMembers(true)); err != nil {
		return Preset{}, err
	}
	valid := func(v *int) bool { return v != nil && *v >= dsp.MinGainDB && *v <= dsp.MaxGainDB }
	if raw.Gate.Release == 0 {
		return Preset{}, errors.New("release_ms は1以上が必要です")
	}
	if raw.Version != 1 || strings.TrimSpace(raw.Name) == "" || !valid(raw.Input) || !valid(raw.Output) || len(raw.Blocks) < 1 || len(raw.Blocks) > 8 {
		return Preset{}, errors.New("rig の version、名前、ゲイン、ブロック数が不正です")
	}
	dir, _ := filepath.Split(path)
	if err := raw.Pitch.Validate(); err != nil {
		return Preset{}, err
	}
	r := &dsp.Rig{Pitch: raw.Pitch, Gate: raw.Gate, Master: raw.Master}
	if raw.Mixer != nil {
		r.Mixer = &dsp.Mixer{Left: dsp.Lane{Pan: -100}, Right: dsp.Lane{Pan: 100}}
		if err := json.Unmarshal(raw.Mixer, r.Mixer, json.RejectUnknownMembers(true)); err != nil {
			return Preset{}, fmt.Errorf("mixer: %w", err)
		}
	}
	for i, data := range raw.Blocks {
		b := dsp.Block{Mix: 1, EQ: dsp.DefaultEQ()}
		if err := json.Unmarshal(data, &b, json.RejectUnknownMembers(true), json.WithUnmarshalers(json.UnmarshalFunc(decodeBands))); err != nil {
			return Preset{}, fmt.Errorf("block %d: %w", i, err)
		}
		var fields map[string]jsontext.Value
		if err := json.Unmarshal(data, &fields); err != nil {
			return Preset{}, err
		}
		if _, ok := fields["sha256"]; ok && len(b.SHA256) != 64 {
			return Preset{}, errors.New("sha256 が不正です")
		}
		if _, ok := fields["branch"]; ok && b.Branch == "" {
			return Preset{}, errors.New("branch が空です")
		}
		if _, ok := fields["size"]; ok && b.Size == "" {
			return Preset{}, errors.New("size が不正です")
		}
		if strings.TrimSpace(b.File) == "" || strings.TrimSpace(b.ID) == "" {
			return Preset{}, errors.New("block に file と id が必要です")
		}
		switch b.Role {
		case "room", "reverb":
			if b.Kind != "ir" {
				return Preset{}, errors.New("room / reverb は IR 専用です")
			}
		case "", "unknown", "amp_head", "amp_cab", "cab", "pedal", "preamp", "power_amp", "eq":
		default:
			return Preset{}, fmt.Errorf("不明な role %q", b.Role)
		}
		if !filepath.IsAbs(b.File) {
			b.File = dir + b.File
		}
		r.Blocks = append(r.Blocks, b)
	}
	if _, err := r.SplitIndex(); err != nil {
		return Preset{}, err
	}
	source, err := filepath.Abs(path)
	if err != nil {
		return Preset{}, err
	}
	return Preset{RigPath: source, RigHash: fmt.Sprintf("%x", sha256.Sum256(value)), Name: raw.Name, InputDB: *raw.Input, OutputDB: *raw.Output, Rig: r}, nil
}

func (p Preset) HasEffects() bool { return p.ModelFile != "" || p.Rig != nil }
func (p Preset) DoubleCab() bool {
	if p.Rig == nil {
		return false
	}
	for _, side := range []string{"left", "right"} {
		prev := ""
		for _, b := range p.Rig.Blocks {
			if b.Branch != "" && b.Branch != "post" && b.Branch != side {
				continue
			}
			if b.Kind == "ir" && b.Role == "cab" && prev == "amp_cab" {
				return true
			}
			prev = b.Role
		}
	}
	return false
}

// JSON array decoding clears elements. Apply partial objects to each band's defaults.
func decodeBands(data []byte, bands *[6]dsp.Band) error {
	var raw [6]jsontext.Value
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*bands = dsp.DefaultEQ().Bands
	for i, v := range raw {
		if err := json.Unmarshal(v, &bands[i], json.RejectUnknownMembers(true)); err != nil {
			return err
		}
	}
	return nil
}
