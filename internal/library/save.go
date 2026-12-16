package library

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func Clone(p config.Preset) config.Preset {
	if p.Rig != nil {
		r := *p.Rig
		if r.Mixer != nil {
			r.Mixer = new(*r.Mixer)
		}
		r.Blocks = slices.Clone(r.Blocks)
		p.Rig = &r
	}
	return p
}

// Pin binds previously unhashed references and rejects drift before reuse.
func Pin(p config.Preset) (config.Preset, error) {
	return pin(p, false)
}

// Draft imports do not run the full playback probe. Check explicit size
// restrictions against the bytes being pinned before recording an edit.
func pin(p config.Preset, checkSizes bool) (config.Preset, error) {
	if p.Rig == nil {
		return config.Preset{}, errors.New("Rig が必要です")
	}
	p = Clone(p)
	for i, b := range p.Rig.Blocks {
		data, hash, err := b.ReadAsset()
		if err != nil {
			return config.Preset{}, fmt.Errorf("%q: %w", b.ID, err)
		}
		b.SHA256 = hash
		if checkSizes && b.Size != "" {
			if b.Kind != "nam" {
				return config.Preset{}, fmt.Errorf("%q: size は NAM 専用です", b.ID)
			}
			if b.Size != "default" && b.Size != "full" {
				if _, err := dsp.NewSizedNAM(data, b.Size); err != nil {
					return config.Preset{}, fmt.Errorf("%q: %w", b.ID, err)
				}
			}
		}
		if b.Kind == "nam" {
			var e Entry
			if e.metadata(data) == nil {
				if b.Author == "" {
					b.Author = e.Author
				}
				if b.Source == "" {
					b.Source = e.Source
				}
				if b.License == "" {
					b.License = e.License
				}
				if len(b.Tags) == 0 {
					b.Tags = e.Tags
				}
			}
		}
		p.Rig.Blocks[i] = b
	}
	return p, nil
}

// SaveAs publishes a fully written file by creating a new hard link. An
// existing destination, including a symlink, makes Link fail atomically.
func SaveAs(dir, filename string, p config.Preset) error {
	if !filepath.IsLocal(filename) || filename != filepath.Base(filename) || !strings.HasSuffix(filename, ".json") {
		return errors.New("保存先はフォルダー直下の .json が必要です")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	p, err = Pin(p)
	if err != nil {
		return err
	}
	for i := range p.Rig.Blocks {
		b := &p.Rig.Blocks[i]
		b.Calibrate, b.SendCalibrated = false, false
		if b.Source != "" {
			u, err := url.Parse(b.Source)
			if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
				return errors.New("source に認証情報やクエリを含められません")
			}
		}
		abs, err := filepath.Abs(b.File)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, abs)
		if err != nil {
			return err
		}
		b.File = rel
	}
	data, err := json.Marshal(struct {
		Version int         `json:"schema_version"`
		Name    string      `json:"name"`
		Input   int         `json:"input_db"`
		Output  int         `json:"output_db"`
		Pitch   dsp.Pitch   `json:"pitch,omitzero"`
		Gate    dsp.Gate    `json:"gate"`
		Master  dsp.Master  `json:"master"`
		Mixer   *dsp.Mixer  `json:"mixer,omitempty"`
		Blocks  []dsp.Block `json:"blocks"`
	}{1, p.Name, p.InputDB, p.OutputDB, p.Rig.Pitch, p.Rig.Gate, p.Rig.Master, p.Rig.Mixer, p.Rig.Blocks})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".fretty-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	check, err := config.LoadRig(f.Name())
	if err != nil {
		return err
	}
	if err := probeRig(check); err != nil {
		return err
	}
	return os.Link(f.Name(), filepath.Join(dir, filename))
}
