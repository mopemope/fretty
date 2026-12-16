package config

import (
	"bytes"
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
	if err := readJSON(path, &raw); err != nil {
		return Preset{}, err
	}
	valid := func(v *int) bool { return v != nil && *v >= dsp.MinGainDB && *v <= dsp.MaxGainDB }
	if raw.Version != 1 || strings.TrimSpace(raw.Name) == "" || !valid(raw.Input) || !valid(raw.Output) || len(raw.Blocks) < 1 || len(raw.Blocks) > 8 {
		return Preset{}, errors.New("rig の version、名前、ゲイン、ブロック数が不正です")
	}
	dir, _ := filepath.Split(path)
	r := &dsp.Rig{}
	for i, data := range raw.Blocks {
		dec := jsontext.NewDecoder(bytes.NewReader(data))
		for {
			tok, err := dec.ReadToken()
			if err == io.EOF {
				break
			}
			if err != nil || tok.Kind() == 'n' {
				return Preset{}, fmt.Errorf("block %d: null または JSON が不正です", i)
			}
		}
		b := dsp.Block{Mix: 1}
		if err := json.Unmarshal(data, &b, json.RejectUnknownMembers(true)); err != nil {
			return Preset{}, fmt.Errorf("block %d: %w", i, err)
		}
		if strings.TrimSpace(b.File) == "" || strings.TrimSpace(b.ID) == "" {
			return Preset{}, errors.New("block に file と id が必要です")
		}
		switch b.Role {
		case "", "unknown", "amp_head", "amp_cab", "cab", "pedal", "preamp", "power_amp", "eq":
		default:
			return Preset{}, fmt.Errorf("不明な role %q", b.Role)
		}
		if !filepath.IsAbs(b.File) {
			b.File = dir + b.File
		}
		r.Blocks = append(r.Blocks, b)
	}
	return Preset{Name: raw.Name, InputDB: *raw.Input, OutputDB: *raw.Output, Rig: r}, nil
}

func (p Preset) HasEffects() bool { return p.ModelFile != "" || p.Rig != nil }
func (p Preset) DoubleCab() bool {
	if p.Rig != nil {
		for i, b := range p.Rig.Blocks {
			if i > 0 && b.Kind == "ir" && b.Role == "cab" && p.Rig.Blocks[i-1].Role == "amp_cab" {
				return true
			}
		}
	}
	return false
}
