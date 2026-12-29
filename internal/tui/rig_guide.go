package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func known(s string) string {
	if strings.TrimSpace(s) == "" {
		return "Unknown"
	}
	return cleanLabel(s)
}

// Only explicit metadata can identify the type of a capture.
func assetRole(e library.Entry) string {
	if e.Kind != "nam" {
		return "Unknown"
	}
	switch strings.ToLower(strings.TrimSpace(e.Gear)) {
	case "amp_head", "amp head", "head":
		return "Head"
	case "amp_cab", "amp-cab", "amp+cab", "amp + cab", "full rig", "full-rig":
		return "Amp+Cab"
	case "pedal", "preamp", "power_amp", "cab", "eq":
		return strings.ToLower(strings.TrimSpace(e.Gear))
	}
	return "Unknown"
}

func (b *browser) newRig() bool {
	return b.session.Offline && len(b.draft.Preset.Rig.Blocks) == 0 && len(b.savedPreset.Rig.Blocks) == 0
}

// Use the existing filtered tabs. Nothing touches the draft until the
// complete selection has been validated, so Esc needs no compensating edit.
type rigStarter struct {
	full, dual bool
	left       library.Entry
	head       library.Entry
	cursor     int
	status     string
}

func (s *rigStarter) tab(b *browser) *libraryTab {
	if s.head.Path != "" {
		return &b.tabs[2]
	}
	return &b.tabs[1]
}
func (s *rigStarter) lines(b *browser, w, h int) []string {
	t := s.tab(b)
	lines := []string{"Head + Cab · Select Head NAM", "Input → Head NAM → Cab IR → Output"}
	if s.full {
		lines = []string{"Full Rig · Select Amp+Cab NAM", "Input → Amp+Cab NAM → Output"}
	}
	if s.head.Path != "" {
		lines = []string{"Head + Cab · Select Cab IR (.wav)", "Head " + cleanLabel(filepath.Base(s.head.Path))}
	}
	if s.dual {
		switch {
		case s.head.Path == "":
			lines = []string{"Dual Cab · Select Head NAM", "One Head → two mono Cab IRs"}
		case s.left.Path == "":
			lines[0] = "Dual Cab · Select left mono Cab IR"
		default:
			lines = []string{"Dual Cab · Select right mono Cab IR", "Left " + cleanLabel(filepath.Base(s.left.Path))}
		}
	}
	if len(t.ids) == 0 {
		lines = append(lines, "No matches · check filters / F2")
	} else {
		lines = append(lines, t.list.lines(s.cursor, w, min(h-6, len(t.ids)), func(id, _ int) string {
			e := b.session.Entries[id]
			return b.labels[e.Path] + cleanLabel(filepath.Base(e.Path))
		})...)
	}
	if s.dual && s.head.Path != "" {
		lines = append(lines, "c Mix after adding both cabs")
	} else if s.head.Path != "" {
		lines = append(lines, "h Head only · Cab IR missing")
	} else if len(t.ids) > 0 {
		lines = append(lines, "Role "+assetRole(b.session.Entries[t.ids[s.cursor]])+" · confirm intended use")
	}
	action := "Enter Add to draft  Esc Back"
	if !s.full && s.head.Path == "" {
		action = "Enter Choose Head  Esc Back"
	}
	if s.dual && s.head.Path != "" && s.left.Path == "" {
		action = "Enter Choose left  Esc Back"
	}
	if len(t.ids) == 0 {
		action = "Esc Back"
	}
	return append(lines, s.status, action)
}
func (b *browser) starterKey(msg tea.KeyPressMsg, height int) tea.Cmd {
	s := b.starter
	t := s.tab(b)
	key := msg.Keystroke()
	switch key {
	case "up", "down", "pgup", "pgdown", "home", "end":
		if len(t.ids) > 0 {
			s.cursor = t.list.move(msg, s.cursor, height-6)
			s.status = ""
		}
		return nil
	}
	if msg.IsRepeat {
		return nil
	}
	var ir library.Entry
	switch key {
	case "esc":
		b.starter = nil
		return nil
	case "h":
		if s.dual || s.head.Path == "" {
			return nil
		}
	case "enter":
		if len(t.ids) == 0 {
			return nil
		}
		e := b.session.Entries[t.ids[s.cursor]]
		if s.head.Path == "" {
			role := assetRole(e)
			if role != "Unknown" && !(s.full && role == "Amp+Cab" || !s.full && role == "Head") {
				s.status = "Role conflict · use Advanced"
				return nil
			}
			s.head = e
			if !s.full {
				s.cursor = 0
				s.status = ""
				return nil
			}
		} else {
			if s.dual && s.left.Path == "" {
				s.left = e
				if len(t.ids) > 1 {
					s.cursor = (s.cursor + 1) % len(t.ids)
				}
				return nil
			}
			ir = e
		}
	default:
		return nil
	}
	b.starter = nil
	return b.validateEdit(false, func(d *library.Draft) error {
		q := library.Clone(d.Preset)
		amp := s.head.Block("amp")
		amp.Role = "amp_head"
		if s.full {
			amp.Role = "amp_cab"
		}
		q.Rig.Blocks = []dsp.Block{amp}
		if s.dual {
			left, right := s.left.Block("cab-l"), ir.Block("cab-r")
			left.Role, left.Branch = "cab", "left"
			right.Role, right.Branch = "cab", "right"
			q.Rig.Blocks = append(q.Rig.Blocks, left, right)
			q.Rig.Mixer = &dsp.Mixer{Left: dsp.Lane{Pan: -35}, Right: dsp.Lane{Pan: 35}, AutoAlign: true}
			// Validate both hashes and the complete split, including mono placement.
			if _, err := q.Rig.Prepare(); err != nil {
				return err
			}
			d.Change(q)
			return nil
		}
		if ir.Path != "" && !s.full {
			cab := ir.Block("cab")
			cab.Role = "cab"
			q.Rig.Blocks = append(q.Rig.Blocks, cab)
		}
		for i, block := range q.Rig.Blocks {
			data, _, err := q.Rig.ReadBlockAsset(i)
			if err != nil {
				return err
			}
			if block.Kind == "nam" {
				err = dsp.CheckNAMBytes(data)
			} else {
				err = block.ValidateIR(data)
			}
			if err != nil {
				return err
			}
		}
		d.Change(q)
		return nil
	})
}

func rigRoute(q config.Preset) []string {
	r := q.Rig
	gate, pitch := "Gate BYP", "Pitch BYP"
	if r.Gate.Enabled {
		gate = "Gate"
	}
	if r.Pitch.Semitones != 0 && r.Pitch.Mix != 0 {
		pitch = fmt.Sprintf("Pitch %+dst", r.Pitch.Semitones)
	}
	rows := []string{fmt.Sprintf("Global · Input %+d dB → %s → %s", q.InputDB, gate, pitch)}
	if r.FX.Compressor.Enabled {
		rows = append(rows, "→ Compressor")
	}
	if r.FX.Drive.Enabled {
		rows = append(rows, "→ Drive")
	}
	if d := r.FX.Delay; d.Enabled && d.Pre {
		rows = append(rows, "→ Digital Delay (PRE)")
	}
	split, err := r.SplitIndex()
	if err != nil {
		return append(rows, "Incomplete split · "+cleanLabel(err.Error()))
	}
	stages := func(branch string) {
		for i, x := range r.Blocks {
			if x.Branch != branch {
				continue
			}
			label := strings.ToUpper(x.Kind) + " " + known(x.Role)
			switch x.Role {
			case "cab":
				if x.Kind == "ir" {
					label = "Cab IR"
				}
			case "amp_cab":
				label = "Amp+Cab NAM"
			case "amp_head":
				label = "Head NAM"
			case "unknown":
				label = strings.ToUpper(x.Kind) + " Unknown"
			}
			if x.Bypass {
				label = "BYP " + label
			}
			rows = append(rows, fmt.Sprintf(" %d · %s · %q", i+1, label, filepath.Base(x.File)))
			if x.Bypass {
				continue
			}
			chain := strings.ToUpper(x.Kind)
			for _, band := range x.EQ.Bands {
				if band.Enabled {
					if x.EQ.Position == "pre" {
						chain = "EQ → " + chain
					} else {
						chain += " → EQ"
					}
					break
				}
			}
			if x.AmpTone != (dsp.AmpTone{}) {
				chain += fmt.Sprintf(" → PRES %+d RES %+d", x.AmpTone.Presence, x.AmpTone.Resonance)
			}
			rows = append(rows, fmt.Sprintf(" In %+d → %s → Mix %g → Out %+d", x.InDB, chain, x.Mix, x.OutDB))
		}
	}
	rows = append(rows, "Stages")
	stages("")
	if split < len(r.Blocks) {
		rows = append(rows, "Split ┬ Left")
		stages("left")
		rows = append(rows, "      └ Right")
		stages("right")
		if r.Mixer != nil {
			rows = append(rows, "→ Branch mixer")
		} else {
			rows = append(rows, "→ Stereo L/R")
		}
		stages("post")
	}
	if r.FX.Chorus.Enabled {
		rows = append(rows, "→ Chorus")
	}
	if d := r.FX.Delay; d.Enabled && !d.Pre {
		rows = append(rows, "→ Digital Delay (POST)")
	}
	if r.FX.Tremolo.Enabled {
		rows = append(rows, "→ Tremolo")
	}
	m := r.Master
	dc := ""
	if m.DC {
		dc = "DC block → "
	}
	return append(rows, fmt.Sprintf("Global · %sEQ %d/%d/%d → Output %+d dB", dc, m.Bass, m.Middle, m.Treble, q.OutputDB))
}

func (p panel) rigMap() *libraryPaths {
	b := p.browser
	v := &libraryPaths{key: "f8", heading: "Rig signal flow"}
	if !b.session.Offline {
		v.text = append(v.text, fmt.Sprintf("Playing %q", b.original.Name))
		if p.controls.Bypassed() {
			v.text = append(v.text, "Input → Dry → Output · Rig BYP")
		} else {
			v.text = append(v.text, rigRoute(p.currentPreset())...)
		}
	}
	// A saved Rig can be in the editor without having been applied.
	title := "Draft Rig"
	if b.unsaved() {
		title = "Unsaved draft"
	}
	v.text = append(v.text, fmt.Sprintf("%s %q", title, b.draft.Preset.Name))
	v.text = append(v.text, rigRoute(b.draft.Preset)...)
	return v
}
