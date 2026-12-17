package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

type proposalView struct {
	*libraryPaths
	batch   toneplan.Batch
	presets []config.Preset
	losses  []string
	confirm int // 1-based slot, zero while browsing
}

func describePreset(p config.Preset) []string {
	r := p.Rig
	lines := []string{fmt.Sprintf("%q  IN %+d / OUT %+d dB", p.Name, p.InputDB, p.OutputDB),
		fmt.Sprintf("最終 EQ %+d / %+d / %+d dB  DC %t", r.Master.Bass, r.Master.Middle, r.Master.Treble, r.Master.DC),
		fmt.Sprintf("Gate %t  Pitch %+d  Mixer %t", r.Gate.Enabled, r.Pitch.Semitones, r.Mixer != nil)}
	for _, b := range r.Blocks {
		lines = append(lines, fmt.Sprintf("%s %q %q  IN %+d OUT %+d Mix %.2f bypass %t", b.Kind, b.Role, filepath.Base(b.File), b.InDB, b.OutDB, b.Mix, b.Bypass),
			fmt.Sprintf("作者 %q 配布 %q 条件 %q", b.Author, b.Source, b.License), "SHA256 "+b.SHA256)
		if b.Calibrate || b.SendCalibrated || b.Normalize {
			lines = append(lines, fmt.Sprintf("入力校正 %t 送出校正 %t 正規化 %t", b.Calibrate, b.SendCalibrated, b.Normalize))
		}
		for _, band := range b.EQ.Bands {
			if band.Enabled {
				lines = append(lines, fmt.Sprintf("%q EQ %q %.1f Hz %+.1f dB Q %.2f", b.EQ.Position, band.Kind, band.Hz, band.DB, band.Q))
			}
		}
	}
	return lines
}

// Use the same cancellation identity as draft validation, without adding
// an undo step or retaining a prepared processor while reviewing.
func (b *browser) reviewProposals(after string) tea.Cmd {
	c := b.session.Catalog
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
	heading := fmt.Sprintf("提案 %d/%d組 Tab 次組", index+1, len(batches))
	view := &proposalView{libraryPaths: &libraryPaths{key: "f4", heading: heading}, batch: batch}
	view.fixed = []string{"枠     NAM Cab  ΔIN ΔEQ低/中/高 dB"}
	view.text = []string{"ID " + batch.ID, "番号で採用。NAM/Cabは提案の指定。先頭段IN・EQは差分(dB)", "現在の下書き（全段・各段 EQ・Gate・Pitch・Mixer を置換）"}
	view.text = append(view.text, describePreset(base)...)
	for i, s := range batch.Plans {
		p, err := toneplan.Resolve(c, s, base)
		view.presets = append(view.presets, p)
		status := "可  "
		if err != nil {
			status = "不可"
		} else if view.losses == nil {
			view.losses = proposalLosses(base, p)
		}
		nam, cab := "無", "無  "
		if s.Amp.ID != "" {
			nam = "有"
		}
		if s.Cab != nil {
			cab = "IR  "
		} else if s.Amp.Role == "amp_cab" {
			cab = "内蔵"
		}

		// Batches already validated the settings, including all refinement steps.
		next, gain, _, settingsErr := s.Settings()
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
		if err != nil {
			view.text = append(view.text, fmt.Sprintf("%d 利用不可。素材・用途を確認して F5", i+1))
		}
		view.text = append(view.text, fmt.Sprintf("%d %q", i+1, s.Reason))
		for _, w := range s.Warnings {
			view.text = append(view.text, fmt.Sprintf("注意 %q", w))
		}
		view.text = append(view.text, fmt.Sprintf("最終 EQ 差分 低 %+d 中 %+d 高 %+d dB", low, mid, high))
		if err == nil {
			view.text = append(view.text, describePreset(p)...)
		}
	}
	return view, nil
}

// All resolved proposals start with the same fresh serial signal chain.
func proposalLosses(base, next config.Preset) []string {
	old, fresh := base.Rig, next.Rig
	lost := []string{}
	if old.Gate != fresh.Gate {
		lost = append(lost, "Gate")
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
	var eq, normalize, bypass, mix, gain bool
	for i, block := range old.Blocks {
		normalize = normalize || block.Normalize
		bypass = bypass || block.Bypass
		mix = mix || block.Mix != 1
		gain = gain || block.OutDB != 0 || (i > 0 && block.InDB != 0)
		for _, band := range block.EQ.Bands {
			eq = eq || band.Enabled
		}
	}
	if eq {
		lost = append(lost, "段EQ")
	}
	if normalize {
		lost = append(lost, "正規化")
	}
	if bypass {
		lost = append(lost, "Bypass")
	}
	if mix {
		lost = append(lost, "Mix")
	}
	if gain {
		lost = append(lost, "段ゲイン")
	}
	return lost
}

func (v *proposalView) confirmation(title string, dirty bool, width int) []string {
	question := "Rig を置き換えますか？"
	if dirty {
		question = "未保存の " + question
	}
	lines := []string{title, fmt.Sprintf("提案 %d", v.confirm), question, v.fixed[0], v.fixed[v.confirm]}
	if len(v.losses) > 0 {
		lines = append(lines, "次の設定は引き継がれません")
		row := v.losses[0]
		for _, name := range v.losses[1:] {
			if ansi.StringWidth(row+" / "+name) > width {
				lines = append(lines, row)
				row = name
			} else {
				row += " / " + name
			}
		}
		lines = append(lines, row)
	}
	return append(lines, "y 全段読込  n / Esc 取消")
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
	if b.unsaved() || len(v.losses) > 0 {
		v.confirm = i + 1
		return nil
	}
	return b.acceptProposal(v, i)
}

func (b *browser) acceptProposal(v *proposalView, i int) tea.Cmd {
	b.paths = nil
	c := b.session.Catalog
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
		return errors.New("提案が変更されたか期限切れです")
	})
}
