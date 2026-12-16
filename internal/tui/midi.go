package tui

import (
	"regexp"

	"charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tuner"
)

var midiPath = regexp.MustCompile(`^/dev/snd/midiC[0-9]+D[0-9]+$`)

func ValidMIDIPath(path string) bool { return midiPath.MatchString(path) }

type midiEvent struct {
	program       bool
	number, value byte
}

// Listen on channel 1 only. Realtime messages may split any message,
// even when running status omits the status byte.
type midiParser struct {
	status, cc byte
	pending    bool
}

func (d *midiParser) feed(v byte) (midiEvent, bool) {
	switch {
	case v >= 0xf8:
	case v >= 0x80:
		d.status, d.pending = v, false
	case d.status == 0xc0:
		return midiEvent{program: true, number: v}, true
	case d.status == 0xb0:
		if d.pending {
			d.pending = false
			return midiEvent{number: d.cc, value: v}, true
		}
		d.cc, d.pending = v, true
	}
	return midiEvent{}, false
}

func (p panel) midi(e midiEvent) (tea.Model, tea.Cmd) {
	b := p.browser
	if b == nil || b.visible || b.busy || b.session.Offline || b.session.Return != nil || p.blurred || p.small() || p.comparison != nil || p.rig == nil {
		return p, nil
	}
	on := e.value >= 64
	if !e.program && e.number == 64 {
		if on != p.tuning() && p.latest != nil {
			p.clicking = false
			p.generation = p.controls.ToggleTuner()
			p.reading = tuner.Reading{}
		}
		return p, nil
	}
	if p.tuning() {
		return p, nil
	}
	switch {
	case e.program || (e.number == 80 || e.number == 81) && on:
		// Use the full catalog, independently of the browser filter.
		var rigs []library.Entry
		current := -1
		for _, entry := range b.session.Entries {
			if entry.Kind == "rig" {
				// Identical files can occupy different program slots.
				if entry.Path == b.original.RigPath {
					current = len(rigs)
				}
				rigs = append(rigs, entry)
			}
		}
		if len(rigs) == 0 {
			return p, nil
		}
		i := int(e.number)
		if !e.program {
			if e.number == 80 {
				i = (current + 1) % len(rigs)
			} else {
				i = (max(current, 0) + len(rigs) - 1) % len(rigs)
			}
		}
		if i >= len(rigs) {
			return p, nil
		}
		// Reuse library validation and the normal measured switch path.
		p.openLibrary(true)
		return p.prepareTarget("p", &rigs[i])
	case e.number >= 20 && e.number < 28:
		i := int(e.number) - 20
		if i < len(p.rig.Blocks) {
			v := p.controls.Settings()
			v.Blocks[i].Bypass = !on
			if err := p.controls.UpdateEffects(v); err != nil {
				return p, nil
			}
		}
	case e.number == 7 || e.number == 11:
		gain := dsp.MinGainDB + (int(e.value)*(dsp.MaxGainDB-dsp.MinGainDB)+63)/127
		if e.number == 7 {
			p.output = gain
		} else {
			p.input = gain
		}
		p.controls.SetGainTarget(p.input, p.output)
	}
	return p, nil
}
