package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

type proposalView struct {
	*libraryPaths
	batch   toneplan.Batch
	presets []config.Preset
}

func describePreset(p config.Preset) []string {
	r := p.Rig
	lines := []string{fmt.Sprintf("%q  IN %+d / OUT %+d dB", p.Name, p.InputDB, p.OutputDB),
		fmt.Sprintf("最終 EQ %+d / %+d / %+d dB  DC %t", r.Master.Bass, r.Master.Middle, r.Master.Treble, r.Master.DC),
		fmt.Sprintf("Gate %t  Pitch %+d  Mixer %t", r.Gate.Enabled, r.Pitch.Semitones, r.Mixer != nil)}
	for _, b := range r.Blocks {
		lines = append(lines, fmt.Sprintf("%s %q %q  IN %+d OUT %+d Mix %.2f bypass %t", b.Kind, b.Role, filepath.Base(b.File), b.InDB, b.OutDB, b.Mix, b.Bypass),
			fmt.Sprintf("作者 %q 配布 %q 条件 %q", b.Author, b.Source, b.License), "SHA256 "+b.SHA256)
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
	batch := batches[0]
	for i, v := range batches {
		if v.ID == after {
			batch = batches[(i+1)%len(batches)]
		}
	}
	view := &proposalView{libraryPaths: &libraryPaths{key: "f4", heading: "提案を読み込む  1–3 選択"}, batch: batch}
	view.text = []string{"Tab 次の組 / " + batch.ID, "現在の下書き（全段・各段 EQ・Gate・Pitch・Mixer を置換）"}
	view.text = append(view.text, describePreset(base)...)
	for i, s := range batch.Plans {
		p, err := toneplan.Resolve(c, s, base)
		view.presets = append(view.presets, p)
		if err != nil {
			view.text = append(view.text, fmt.Sprintf("%d 利用不可。素材・用途を確認して F5", i+1))
			continue
		}
		view.text = append(view.text, fmt.Sprintf("%d %q", i+1, s.Reason))
		for _, w := range s.Warnings {
			view.text = append(view.text, fmt.Sprintf("注意 %q", w))
		}
		view.text = append(view.text, describePreset(p)...)
	}
	return view, nil
}
func (b *browser) proposalKey(key string) tea.Cmd {
	v := b.paths.proposal
	if key == "tab" {
		return b.reviewProposals(v.batch.ID)
	}
	i := int(key[0] - '1')
	if i >= len(v.presets) || v.presets[i].Rig == nil {
		return nil
	}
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
