package tui

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/toneplan"
)

// Positions are rows in the current filtered tab. The modal keeps the
// filter and catalog fixed, and owns no audio stream or draft settings.
type similarView struct {
	ctx                           context.Context
	cancel                        context.CancelFunc
	models                        toneplan.NAMSet // exact reference first
	next, skipped, selected, goal int
	picked                        bool
	failure                       string
	reference                     toneplan.Profile
	matches                       []rankedNAM
}

type rankedNAM struct {
	row   int
	match toneplan.ToneMatch
}

type similarResult struct {
	owner      *similarView
	index, row int
	profile    toneplan.Profile
	err        error
}

var toneGoals = toneplan.SimilarGoals()

func (b *browser) closeSimilar() {
	if b != nil && b.similar != nil {
		b.similar.cancel()
		b.similar = nil
	}
}

func (p panel) openSimilar() tea.Cmd {
	b := p.browser
	ref := b.entry()
	if !p.muted && !b.session.Offline {
		b.status = "m Mute before Similar"
		return nil
	}
	if ref.Kind != "nam" || b.reselect {
		b.status = "Select a NAM first"
		return nil
	}
	parent := p.scanCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	v := &similarView{ctx: ctx, cancel: cancel}
	v.models.Add(b.cursor, ref)
	for row, i := range b.ids {
		e := b.session.Entries[i]
		if e.Hash != ref.Hash {
			v.models.Add(row, e)
		}
	}
	b.similar = v
	return b.measureNext()
}

// The worker only reads the immutable snapshot of filtered entries.
func (b *browser) measureNext() tea.Cmd {
	v := b.similar
	if v.next == v.models.Len() {
		v.cancel()
		return nil
	}
	i := v.next
	return func() tea.Msg {
		profile, row, err := v.models.Measure(v.ctx, i, config.Audio{})
		return similarResult{v, i, row, profile, err}
	}
}

func compareNAM(a, b rankedNAM) int { return toneplan.CompareMatches(a.match, b.match) }

func (b *browser) finishSimilar(msg similarResult) tea.Cmd {
	if b == nil || b.similar == nil || b.similar != msg.owner {
		return nil
	}
	v := b.similar
	if msg.index != v.next || v.ctx.Err() != nil {
		return nil
	}
	v.next++
	if msg.index == 0 {
		if msg.err != nil {
			v.failure = msg.err.Error()
			v.cancel()
			return nil
		}
		v.reference = msg.profile
	} else if msg.err != nil {
		v.skipped++
	} else {
		x := rankedNAM{msg.row, toneplan.MatchTone(v.reference.Features, msg.profile, toneGoals[v.goal])}
		at, _ := slices.BinarySearchFunc(v.matches, x, compareNAM)
		if v.picked && at <= v.selected {
			v.selected++
		}
		v.matches = slices.Insert(v.matches, at, x)
	}
	return b.measureNext()
}

func (b *browser) similarKey(msg tea.KeyPressMsg) {
	key, v := msg.Keystroke(), b.similar
	if msg.IsRepeat && key != "up" && key != "down" {
		return
	}
	switch key {
	case "esc", "f9":
		b.closeSimilar()
	case "tab", "shift+tab":
		step := 1
		if key == "shift+tab" {
			step = -1
		}
		v.goal = (v.goal + step + len(toneGoals)) % len(toneGoals)
		for i, x := range v.matches {
			v.matches[i].match = toneplan.MatchTone(v.reference.Features, x.match.Profile, toneGoals[v.goal])
		}
		slices.SortFunc(v.matches, compareNAM)
		v.selected, v.picked = 0, false
	case "up", "down", "home", "end":
		if len(v.matches) == 0 {
			return
		}
		v.picked = true
		switch key {
		case "up":
			v.selected = max(0, v.selected-1)
		case "down":
			v.selected = min(len(v.matches)-1, v.selected+1)
		case "home":
			v.selected = 0
		case "end":
			v.selected = len(v.matches) - 1
		}
	case "enter":
		if len(v.matches) == 0 {
			return
		}
		b.cursor = v.matches[v.selected].row
		b.reselect = false
		b.closeSimilar()
		b.remember()
		b.saveSelection("")
	}
}

func (b *browser) similarLines(height int) []string {
	v := b.similar
	label := func(row int) string {
		e := b.session.Entries[b.ids[row]]
		return b.labels[e.Path] + cleanLabel(e.Name)
	}
	lines := []string{fmt.Sprintf("Similar NAM  %d/%d  Skip %d", v.next, v.models.Len(), v.skipped),
		"Ref  " + label(b.cursor), "Tab Goal · " + toneGoals[v.goal]}
	if v.failure != "" {
		return append(lines, "Reference unavailable", v.failure, "Esc Back · F5 Rescan in Library")
	}
	if len(v.matches) == 0 {
		hint := "Measuring local NAMs…"
		if v.next == v.models.Len() {
			hint = "No distinct usable NAM in view"
		}
		return append(lines, hint, "Esc Back")
	}
	count := min(len(v.matches), height-7)
	start := min(max(0, v.selected-count/2), len(v.matches)-count)
	for i := start; i < start+count; i++ {
		x := v.matches[i]
		text := fmt.Sprintf("%2d  %.2f dB  %s", i+1, x.match.Distance, label(x.row))
		if i == v.selected {
			text = focus.Render("› " + text)
		} else {
			text = "  " + text
		}
		lines = append(lines, text)
	}
	x := v.matches[v.selected].match
	d := x.Delta
	warn := ""
	if x.TruePeak >= 1 || v.reference.TruePeak >= 1 {
		warn = " CLIP"
	}
	return append(lines, fmt.Sprintf("ΔdB L%+.1f M%+.1f H%+.1f%s", d.Low, d.Mid, d.High, warn),
		fmt.Sprintf("Palm %+.1f  Pick %+.1f", d.PalmLow, d.Picking),
		fmt.Sprintf("Sustain %+.1f  Crest %+.1f", d.Sustain, d.Crest),
		"↑↓ Pick  Enter Locate  Esc Back")
}
