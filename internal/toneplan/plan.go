// Package toneplan resolves a small, path-free proposal language against local assets.
package toneplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

const MaxJSON = 16 << 10

var (
	ConfigError  = errors.New("config_error")
	libraryError = errors.New("library_error")
	Invalid      = errors.New("invalid_request")
	Changed      = errors.New("asset_missing_or_changed")
	Unknown      = errors.New("role_confirmation_required")
	Double       = errors.New("double_cab")
	Missing      = errors.New("cab_required")
	Unsupported  = errors.New("invalid_rig")
)

type Result struct {
	*GuideResult `json:",inline"`
	Measurements []Measurement `json:"measurements,omitempty"`
	Batch        string        `json:"batch,omitempty"`
	Version      int           `json:"version"`
	Count        int           `json:"count"`
	Code         string        `json:"code"`
	Hints        []string      `json:"hints,omitempty"`
	Assets       []Asset       `json:"assets,omitempty"`
	Plans        []PlanSpec    `json:"plans,omitempty"`
}

func Failure(err error) Result {
	// Never serialize arbitrary errors, even when they wrap a public code.
	r := Result{Version: 1, Code: "internal_error"}
	switch err {
	case Changed, Unknown, Missing, Unsupported, NoMatch:
		r.Code = err.Error()
		r.Hints = []string{map[error]string{
			Changed:     "Search again and reselect the current file.",
			Unknown:     "Confirm whether the capture includes a cabinet.",
			Missing:     "Select a confirmed cabinet IR for this Head.",
			Unsupported: "Check model compatibility and Rig settings.",
			NoMatch:     "Try fewer search terms or check your local folders.",
		}[err]}
	case baseUnavailable, outOfRange, Invalid, Double, ConfigError, libraryError, importFailed, cancelled:
		r.Code = err.Error()
	}
	return r
}

var NoMatch = errors.New("no_matching_asset")

type Ref struct {
	ID   string `json:"id"`
	SHA  string `json:"sha256"`
	Role string `json:"role"`
}
type Credit struct {
	Author  string `json:"author,omitempty"`
	Source  string `json:"source,omitempty"`
	License string `json:"license,omitempty"`
}
type Asset struct {
	Ref
	Credit
	Name string `json:"name,omitempty"`
	Kind string `json:"kind"`
}
type Query struct {
	Query string `json:"query"`
	Kind  string `json:"kind"`
}

var label = regexp.MustCompile(`^[\pL\pN ._()+#&,'-]{1,96}$`)
var sensitive = regexp.MustCompile(`(?i)(bearer +|password +|token +|gh[pousr]_|github_pat_|sk-[a-z0-9_-]{12,}|[a-f0-9]{32,})`)
var page = regexp.MustCompile(`^https://(www\.)?tone3000\.com/tones/[a-zA-Z0-9_-]{1,160}$`)

func clean(s string) string {
	if !label.MatchString(s) || strings.TrimSpace(s) == "" || sensitive.MatchString(s) {
		return ""
	}
	return s
}
func id(e library.Entry) string                 { return fmt.Sprintf("%x", sha256.Sum256([]byte(e.Path))) }
func Search(c *library.Catalog, q Query) Result { return SearchLocal(c, q, config.Audio{}) }

func mentionsDevice(s string, a config.Audio) bool {
	return a.InputDevice != "" && strings.Contains(s, a.InputDevice) || a.OutputDevice != "" && strings.Contains(s, a.OutputDevice)
}

func safeField(s string, audio config.Audio) string {
	if mentionsDevice(s, audio) {
		return ""
	}
	return clean(s)
}

func searchFields(e library.Entry, audio config.Audio) []string {
	field := func(s string) string { return safeField(s, audio) }
	fields := []string{field(e.Name), field(e.Make), field(e.Gear), field(e.Model)}
	for _, tag := range e.Tags {
		if t := field(tag); t != "" {
			fields = append(fields, t)
		}
	}
	return fields
}

func candidate(e library.Entry, name string, audio config.Audio) (Asset, error) {
	cr, err := credit(e)
	if err != nil {
		return Asset{}, err
	}
	cr.Author, cr.License = safeField(cr.Author, audio), safeField(cr.License, audio)
	if mentionsDevice(cr.Source, audio) {
		cr.Source = ""
	}
	return Asset{Ref: Ref{id(e), e.Hash, "要確認"}, Kind: e.Kind, Name: name, Credit: cr}, nil
}

// SearchLocal excludes device names even when copied into model metadata.
func SearchLocal(c *library.Catalog, q Query, audio config.Audio) Result {
	if q.Kind != "" && q.Kind != "nam" && q.Kind != "ir" || clean(q.Query) != q.Query {
		return Failure(Invalid)
	}
	words := strings.Fields(strings.ToLower(q.Query))
	r := Result{Version: 1, Code: "ok"}
	miss := NoMatch
entries:
	for _, e := range c.Entries {
		if e.Kind != "nam" && e.Kind != "ir" || q.Kind != "" && q.Kind != e.Kind {
			continue
		}
		fields := searchFields(e, audio)
		text := strings.ToLower(strings.Join(fields, " "))
		for _, w := range words {
			if !strings.Contains(text, w) {
				continue entries
			}
		}
		a, err := candidate(e, fields[0], audio)
		if err != nil {
			miss = Changed
			continue
		}
		r.Assets = append(r.Assets, a)
		r.Count++
		if r.Count == 5 {
			break
		}
	}
	if r.Count == 0 {
		return Failure(miss)
	}
	return r
}

type PlanSpec struct {
	Version  int          `json:"version"`
	Amp      Ref          `json:"amp"`
	Cab      *Ref         `json:"cab,omitempty"`
	Bass     int          `json:"bass_db,omitzero"`
	Treble   int          `json:"treble_db,omitzero"`
	Gain     int          `json:"amp_gain_db,omitzero"`
	Steps    []Adjustment `json:"steps,omitempty"`
	Reason   string       `json:"reason,omitempty"`
	Warnings []string     `json:"warnings,omitempty"`
}

func Decode(data []byte, v any) error {
	if len(data) > MaxJSON || jsontext.Value(data).Kind() != '{' {
		return Invalid
	}
	// JSON null otherwise silently clears integers, booleans and optional references.
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		token, err := dec.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil || token.Kind() == 'n' {
			return Invalid
		}
	}
	if json.Unmarshal(data, v, json.RejectUnknownMembers(true)) != nil {
		return Invalid
	}
	return nil
}

func referencedEntry(c *library.Catalog, ref Ref, kind string) (library.Entry, Credit, error) {
	for _, e := range c.Entries {
		if e.Kind == kind && e.Hash == ref.SHA && ref.SHA != "" && id(e) == ref.ID && dsp.DirectAssetPath(e.Path) {
			cr, err := credit(e)
			return e, cr, err
		}
	}
	return library.Entry{}, Credit{}, Changed
}

func block(c *library.Catalog, ref Ref, kind string) (dsp.Block, error) {
	e, cr, err := referencedEntry(c, ref, kind)
	if err != nil {
		return dsp.Block{}, err
	}
	b := e.Block(kind)
	b.Role = ref.Role
	b.ToneAsset = true
	// Search tags are not part of the reviewed proposal.
	b.Tags = nil
	b.Author, b.Source, b.License = cr.Author, cr.Source, cr.License
	return b, nil
}

// Resolve constructs a fresh serial chain. Caller-supplied prose is never displayed.
func Resolve(c *library.Catalog, s PlanSpec, base config.Preset) (config.Preset, error) {
	var zero config.Preset
	master, gain, _, err := s.Settings()
	if err != nil {
		return zero, err
	}
	switch s.Amp.Role {
	case "amp_cab":
		if s.Cab != nil {
			return zero, Double
		}
	case "amp_head":
		if s.Cab == nil {
			return zero, Missing
		}
		if s.Cab.Role != "cab" {
			return zero, Unknown
		}
	default:
		return zero, Unknown
	}
	amp, err := block(c, s.Amp, "nam")
	if err != nil {
		return zero, err
	}
	amp.InDB = gain
	rig := &dsp.Rig{Blocks: []dsp.Block{amp}, Gate: dsp.DefaultGate(), Master: master}
	if base.Rig != nil {
		rig.FullScale = base.Rig.FullScale
		for i, old := range base.Rig.Blocks {
			if old.SendCalibrated || old.Calibrate && i != 0 {
				return zero, Unsupported
			}
			if old.Calibrate {
				rig.Blocks[0].Calibrate = true
			}
		}
	}
	if s.Cab != nil {
		cab, err := block(c, *s.Cab, "ir")
		if err != nil {
			return zero, err
		}
		rig.Blocks = append(rig.Blocks, cab)
	}
	p := config.Preset{Name: "Tone", Rig: rig, InputDB: base.InputDB, OutputDB: base.OutputDB}
	if _, err := rig.Prepare(); err != nil {
		return zero, Unsupported
	}
	return p, nil
}
func (s PlanSpec) annotated() (PlanSpec, error) {
	_, _, reason, err := s.Settings()
	if err != nil {
		return PlanSpec{}, err
	}
	warnings := []string{"収録用途は申告値。音量と音質は別に確認してください"}
	if s.Reason != "" && s.Reason != reason || len(s.Warnings) > 0 && !slices.Equal(s.Warnings, warnings) {
		return PlanSpec{}, Invalid
	}
	s.Reason, s.Warnings = reason, warnings
	return s, nil
}

func Plan(c *library.Catalog, specs []PlanSpec) Result {
	r, _ := resolvePlans(c, specs)
	return r
}
func resolvePlans(c *library.Catalog, specs []PlanSpec) (Result, []config.Preset) {
	if len(specs) < 1 || len(specs) > 3 {
		return Failure(Invalid), nil
	}
	r := Result{Version: 1, Count: len(specs), Code: "ok"}
	var presets []config.Preset
	for _, s := range specs {
		s, err := s.annotated()
		if err != nil {
			return Failure(err), nil
		}
		p, err := Resolve(c, s, config.Preset{})
		if err != nil {
			return Failure(err), nil
		}
		// Keep mutable references private to each returned candidate.
		if s.Cab != nil {
			s.Cab = new(*s.Cab)
		}
		s.Steps = slices.Clone(s.Steps)
		r.Plans = append(r.Plans, s)
		presets = append(presets, p)
	}
	return r, presets
}
