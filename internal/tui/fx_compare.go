package tui

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
)

// Slot numbers are one-based. A zero source means no preset was recalled.
// Each page owns only its inactive effect. The active one always comes from
// stageSettings so taps, numeric entry, MIDI and ordinary edits stay in sync.
type fxSource struct {
	slot    int
	factory bool
}

type fxPair struct {
	b                   bool
	other               dsp.FX
	source, otherSource fxSource
}

type fxPairs [len(fxNames)]fxPair

func (p *panel) compareFX(copyOnly bool) {
	pair := p.pairs[p.page-delayPage]
	v := p.stageSettings()
	current := v.FX.WithDefaults()
	next := pair
	p.copyFX(&next.other, current)
	next.otherSource = pair.source
	if !copyOnly {
		next.b = !pair.b
		if p.hasPreset(pair.other) {
			p.copyFX(&v.FX, pair.other)
			next.source = pair.otherSource
		}
	}
	if !p.muted && (p.page == compressorPage || p.page == drivePage) {
		before := p.ampState()
		after := before
		after.edit = v
		if !p.edits.confirmGain("a", "a", before.raisesGain(&after)) {
			p.editNotice = ""
			return
		}
	}
	if p.applyFX(v, next) {
		p.editNotice = ""
		if copyOnly {
			p.editNotice = "Copied FX A → B"
			if pair.b {
				p.editNotice = "Copied FX B → A"
			}
		}
	}
}

func (p panel) fxComparisonLine(w int, current dsp.FX) string {
	i := p.page - delayPage
	pair := p.pairs[i]
	label := "FX [A] B"
	if pair.b {
		label = "FX A [B]"
	}
	ref := pair.source
	if ref.slot != 0 {
		var selected fxPreset
		if ref.factory {
			selected = factoryPresets[i][ref.slot-1]
		} else if p.fxBank != nil {
			selected = p.userPreset(p.fxBank, ref.slot-1)
		}
		if p.hasPreset(selected.fx) {
			name := selected.name
			if name == "" {
				name = fmt.Sprintf("User %d", ref.slot)
			}
			var active, saved dsp.FX
			p.copyFX(&active, current.WithDefaults())
			p.copyFX(&saved, selected.fx)
			mark := ""
			if active != saved {
				mark = " *"
			}
			label += "  " + ansi.Truncate(name, w-len(label)-2-len(mark), "…") + mark
		}
	}
	if p.fxView != fxNormal {
		return label
	}
	keys := "   a Switch  x Copy  w Graph"
	if named := "   a " + p.pageName() + " A/B  x Copy  w Graph"; ansi.StringWidth(label+named) <= w {
		keys = named
	}
	if ansi.StringWidth(label+keys) <= w {
		label += keys
	} else if ansi.StringWidth(label+"  a A/B") <= w {
		label += "  a A/B"
	}
	return label
}
