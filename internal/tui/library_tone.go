package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

type proposalView struct {
	*libraryPaths
	batch   toneplan.Batch
	presets []config.Preset
	losses  [][]string
	changes []string
	confirm int // 1-based slot, zero while browsing
}

func describePreset(p config.Preset) []string {
	r := p.Rig
	lines := []string{fmt.Sprintf("%q  IN %+d / OUT %+d dB", p.Name, p.InputDB, p.OutputDB),
		fmt.Sprintf("Final EQ %+d / %+d / %+d dB  DC %t", r.Master.Bass, r.Master.Middle, r.Master.Treble, r.Master.DC),
		fmt.Sprintf("Gate %t  Pitch %+d  Mixer %t", r.Gate.Enabled, r.Pitch.Semitones, r.Mixer != nil)}
	lines = append(lines, proposalFXDetails(r, 80)...)
	for _, b := range r.Blocks {
		lines = append(lines, fmt.Sprintf("%s %q %q  IN %+d OUT %+d Mix %.2f bypass %t", b.Kind, b.Role, filepath.Base(b.File), b.InDB, b.OutDB, b.Mix, b.Bypass),
			fmt.Sprintf("Author %q Source %q Terms %q", b.Author, b.Source, b.License), "SHA256 "+b.SHA256)
		if b.Calibrate || b.SendCalibrated || b.Normalize {
			lines = append(lines, fmt.Sprintf("Input cal %t Send cal %t Normalize %t", b.Calibrate, b.SendCalibrated, b.Normalize))
		}
		if g := b.AmpGain; g != (dsp.AmpGain{}) {
			lines = append(lines, fmt.Sprintf("Amp Gain %+d dB  Level trim %s", g.DB, on(g.Compensate)),
				fmt.Sprintf("Other Gain %+d dB  Level trim %s", g.OtherDB, on(g.OtherCompensate)))
		}
		if b.Size == "smallest" {
			lines = append(lines, "NAM size smallest")
		}
		if b.AmpTone != (dsp.AmpTone{}) {
			lines = append(lines, fmt.Sprintf("Presence %+d dB  Resonance %+d dB", b.AmpTone.Presence, b.AmpTone.Resonance))
		}
		for _, band := range b.EQ.Bands {
			if band.Enabled {
				lines = append(lines, fmt.Sprintf("%q EQ %q %.1f Hz %+.1f dB Q %.2f", b.EQ.Position, band.Kind, band.Hz, band.DB, band.Q))
			}
		}
	}
	return lines
}

// detachedCatalog gives a proposal worker its own entries. Esc releases
// busy before the worker returns, and the UI keeps updating Favorite and
// Recent on the shared entries meanwhile.
func detachedCatalog(c *library.Catalog) *library.Catalog {
	if c == nil {
		return nil
	}
	snapshot := *c
	snapshot.Entries = slices.Clone(c.Entries)
	return &snapshot
}

// Use the same cancellation identity as draft validation, without adding
// an undo step or retaining a prepared processor while reviewing.
func (b *browser) reviewProposals(after string) tea.Cmd {
	c := detachedCatalog(b.session.Catalog)
	token := &library.Draft{Preset: b.draft.Preset}
	b.validating, b.busy = token, true
	b.paths = nil
	return func() tea.Msg {
		view, err := readProposals(c, token.Preset, after)
		return libraryResult{edited: token, review: view, err: err}
	}
}
func readProposals(c *library.Catalog, base config.Preset, after string) (*proposalView, error) {
	batches, err := toneplan.Batches()
	if err != nil {
		return nil, err
	}
	index := 0
	for i, v := range batches {
		if v.ID == after {
			index = (i + 1) % len(batches)
			break
		}
	}
	batch := batches[index]
	heading := fmt.Sprintf("Set %d/%d Tab Next set", index+1, len(batches))
	view := &proposalView{libraryPaths: &libraryPaths{key: "f4", heading: heading}, batch: batch}
	view.fixed = []string{"Slot   NAM Cab  ΔIN ΔEQ L/M/H dB"}
	view.text = []string{"ID " + batch.ID, "Pick a number. NAM/Cab are proposed roles. First input and EQ show changes in dB.", "Draft Rig (replaces stages, stage EQ, Gate, Pitch, FX and Mixer)"}
	view.text = append(view.text, describePreset(base)...)
	// Place the saved amp values before the longer asset descriptions.
	// Even at 38x10 there is one detail row per slot for a full set.
	var summaries []string
	for i, s := range batch.Plans {
		p, err := toneplan.Resolve(c, s, base)
		view.presets = append(view.presets, p)
		var losses []string
		status := "OK"
		if err != nil {
			status = "No"
		} else {
			losses = proposalLosses(base, p)
		}
		view.losses = append(view.losses, losses)
		nam, cab := "N", "None"
		if s.Amp.ID != "" {
			nam = "Y"
		}
		if s.Cab != nil {
			cab = "IR  "
		} else if s.Amp.Role == "amp_cab" {
			cab = "Full"
		}

		// Batches already validated the settings, including all refinement steps.
		next, gain, gate, _, settingsErr := s.Settings()
		if settingsErr != nil {
			return nil, settingsErr
		}
		delta := "  -"
		if len(base.Rig.Blocks) > 0 {
			delta = fmt.Sprintf("%+3d", gain-base.Rig.Blocks[0].InDB)
		}
		old := base.Rig.Master
		low, mid, high := next.Bass-old.Bass, next.Middle-old.Middle, next.Treble-old.Treble
		view.fixed = append(view.fixed, fmt.Sprintf("%d %s %s  %s %s  %+d/%+d/%+d", i+1, status, nam, cab, delta, low, mid, high))
		view.changes = append(view.changes, fmt.Sprintf("%s ΔIN %s ΔEQ %+d/%+d/%+d", cab, delta, low, mid, high))
		if err == nil && s.Controls != nil {
			summaries = append(summaries, fmt.Sprintf("%d %s", i+1, proposalAmpSummary(p.Rig.Blocks[0])))
		}
		if err != nil {
			view.text = append(view.text, fmt.Sprintf("%d Check assets and roles, then F5", i+1))
		}
		// Keep signed-off machine annotations intact. Derive display text only
		// after Settings has validated the full sequence of adjustments.
		reason := "Baseline"
		switch label := s.ShapeLabel(); {
		case label != "":
			reason = label
		case len(s.Steps) > 0:
			step := s.Steps[len(s.Steps)-1]
			label, value := "NAM input", gain
			var controls toneplan.AmpControls
			if s.Controls != nil {
				controls = *s.Controls
			}
			switch step.Field {
			case "gain_db":
				label, value = "Amp GAIN", controls.GainDB
			case "presence_db":
				label, value = "Presence", controls.Presence
			case "resonance_db":
				label, value = "Resonance", controls.Resonance
			case "gate_threshold_db":
				label, value = "Gate threshold", gate.Threshold
			case "bass_db":
				label, value = "Final EQ bass", next.Bass
			case "middle_db":
				label, value = "Final EQ middle", next.Middle
			case "treble_db":
				label, value = "Final EQ treble", next.Treble
			}
			reason = fmt.Sprintf("%s %+d dB (now %+d dB)", label, step.Delta, value)
		case s.Style != "":
			reason = s.Style + " / " + s.Variant
		case s.Version == 5:
			reason = "Custom amp controls"
		case s.Version == 4:
			reason = "Custom gain, EQ, Gate and FX"
		case s.Version == 3:
			reason = "Custom gain, EQ and Gate"
		case s.Bass != 0:
			reason = "Compare bass in the final EQ"
		case s.Treble != 0:
			reason = "Compare treble in the final EQ"
		case s.Gain != 0:
			reason = "Compare amp drive"
		}
		view.text = append(view.text, fmt.Sprintf("%d %s", i+1, reason))
		if gate.Enabled {
			view.text = append(view.text, fmt.Sprintf("Gate threshold %+d dB", gate.Threshold))
		}
		if len(s.Warnings) > 0 {
			view.text = append(view.text, "Warning: roles are self-reported. Check volume and tone separately.")
		}
		view.text = append(view.text, fmt.Sprintf("Final EQ change L %+d M %+d H %+d dB", low, mid, high))
		if err == nil {
			view.text = append(view.text, describePreset(p)...)
		}
	}
	view.text = append(summaries, view.text...)
	return view, nil
}

// All resolved proposals start with the same fresh serial signal chain.
func proposalLosses(base, next config.Preset) []string {
	old, fresh := base.Rig, next.Rig
	lost := []string{}
	if old.Gate != fresh.Gate {
		lost = append(lost, "Gate")
	}
	if old.FX.WithDefaults() != fresh.FX.WithDefaults() {
		lost = append(lost, "FX")
	}
	if old.Pitch != fresh.Pitch {
		lost = append(lost, "Pitch")
	}
	if old.Mixer != nil {
		lost = append(lost, "Mixer")
	}
	if old.Master.DC != fresh.Master.DC {
		lost = append(lost, "DC")
	}
	// The first input gain is already compared in the summary. All other
	// stage gains, mix, bypass, normalization and band settings are reset.
	var eq, normalize, bypass, mix, gain, tone, ampGain, small bool
	for i, block := range old.Blocks {
		if block.AmpGain != (dsp.AmpGain{}) && (i != 0 || len(fresh.Blocks) == 0 || block.AmpGain != fresh.Blocks[0].AmpGain) {
			ampGain = true
		}
		small = small || block.Size == "smallest"
		if block.AmpTone != (dsp.AmpTone{}) && (i != 0 || len(fresh.Blocks) == 0 || block.AmpTone != fresh.Blocks[0].AmpTone) {
			tone = true
		}
		normalize = normalize || block.Normalize
		bypass = bypass || block.Bypass
		mix = mix || block.Mix != 1
		gain = gain || block.OutDB != 0 || (i > 0 && block.InDB != 0)
		for _, band := range block.EQ.Bands {
			eq = eq || band.Enabled
		}
	}
	if tone {
		lost = append(lost, "Presence / Resonance")
	}
	if eq {
		lost = append(lost, "Stage EQ")
	}
	if normalize {
		lost = append(lost, "Normalize")
	}
	if bypass {
		lost = append(lost, "Bypass")
	}
	if mix {
		lost = append(lost, "Mix")
	}
	if small {
		lost = append(lost, "NAM size")
	}
	if gain {
		lost = append(lost, "Stage gain")
	}
	if ampGain {
		lost = append(lost, "Amp Gain A/B + trim")
	}
	return lost
}

func (v *proposalView) confirmation(title string, dirty bool, width int) []string {
	question := fmt.Sprintf("Proposal %d · Replace Rig?", v.confirm)
	if dirty {
		question = fmt.Sprintf("Proposal %d · Lose unsaved changes?", v.confirm)
	}
	lines := []string{title, question, v.fixed[0], v.fixed[v.confirm]}
	// Keep the two-row budget so all replacement warnings remain visible.
	if i := v.confirm - 1; v.batch.Plans[i].Controls != nil {
		lines[2], lines[3] = v.changes[i], proposalAmpSummary(v.presets[i].Rig.Blocks[0])
	}
	if losses := v.losses[v.confirm-1]; len(losses) > 0 {
		lines = append(lines, "These settings will be lost")
		row := losses[0]
		for _, name := range losses[1:] {
			if ansi.StringWidth(row+" / "+name) > width {
				lines = append(lines, row)
				row = name
			} else {
				row += " / " + name
			}
		}
		lines = append(lines, row)
	}
	return append(lines, "y Load all stages  n / Esc Back")
}

func (b *browser) proposalKey(key string) tea.Cmd {
	v := b.paths.proposal
	if v.confirm != 0 {
		switch key {
		case "n", "esc":
			v.confirm = 0
		case "y":
			return b.acceptProposal(v, v.confirm-1)
		}
		return nil
	}
	if key == "tab" {
		return b.reviewProposals(v.batch.ID)
	}
	i := int(key[0] - '1')
	if i >= len(v.presets) || v.presets[i].Rig == nil {
		return nil
	}
	if b.unsaved() || len(v.losses[i]) > 0 {
		v.confirm = i + 1
		return nil
	}
	return b.acceptProposal(v, i)
}

func (b *browser) acceptProposal(v *proposalView, i int) tea.Cmd {
	b.paths = nil
	c := detachedCatalog(b.session.Catalog)
	return b.validateEdit(false, func(d *library.Draft) error {
		batches, err := toneplan.Batches()
		if err != nil {
			return err
		}
		for _, batch := range batches {
			if !reflect.DeepEqual(batch, v.batch) {
				continue
			}
			p, err := toneplan.Resolve(c, batch.Plans[i], d.Preset)
			if err != nil || !reflect.DeepEqual(p, v.presets[i]) {
				return toneplan.Changed
			}
			d.Preset = p
			return nil
		}
		return errors.New("Proposal changed or expired")
	})
}
