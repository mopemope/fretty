package tui

import (
	"regexp"

	"charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

var midiPath = regexp.MustCompile(`^/dev/snd/midiC[0-9]+D[0-9]+$`)

func ValidMIDIPath(path string) bool { return midiPath.MatchString(path) }

type midiEvent struct {
	program                bool
	number, value, channel byte
}

const (
	ccRig1 = 82 + iota
	ccRig2
	ccRig3
	ccDrums
	ccClick
	ccRecord
)

func (e midiEvent) playPedal() bool {
	return !e.program && e.number >= ccRig1 && e.number <= ccRecord
}

// midiLost reports that the RawMIDI input could not be opened or stopped
// delivering. The session keeps running without MIDI until the next start.
type midiLost struct{}

// The UI filters channels after decoding. Realtime messages may split any message,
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
	case d.status&0xf0 == 0xc0:
		return midiEvent{program: true, number: v, channel: d.status & 15}, true
	case d.status&0xf0 == 0xb0:
		if d.pending {
			d.pending = false
			return midiEvent{number: d.cc, value: v, channel: d.status & 15}, true
		}
		d.cc, d.pending = v, true
	}
	return midiEvent{}, false
}

func (p panel) midi(e midiEvent) (tea.Model, tea.Cmd) {
	b := p.browser
	if b == nil || b.session.Offline || b.session.Return != nil || p.rigSlots != nil || p.blurred || p.small() || p.comparison != nil || p.rig == nil {
		return p, nil
	}
	on := e.value >= 64
	if e.playPedal() {
		if !on || !p.playingView() || !p.canNavigate() || p.menuOpen || p.rhythm != nil || p.pendingInput != nil || !b.inactive() {
			return p, nil
		}
		switch e.number {
		case ccRig1, ccRig2, ccRig3:
			return p.quickRig(int(e.number - ccRig1))
		case ccDrums, ccClick:
			if p.latest != nil {
				key := "d"
				if e.number == ccClick {
					key = "k"
				}
				p.rhythmKey(key, false)
			}
		case ccRecord:
			p.saveNotice = ""
			p.toggleTake(false, false)
		}
		return p, nil
	}
	selectRig := e.program || (e.number == 80 || e.number == 81) && on
	if p.rhythm != nil && (selectRig || e.number == 64) {
		return p, nil
	}
	// Only another preset selection can supersede MIDI preparation. Once
	// published to the callback, the fade owns both processors until ack.
	canReplace := selectRig && b.midiTarget != nil && b.cancel != nil && !b.interrupted && b.poll == nil
	if (b.visible || b.busy) && !canReplace {
		return p, nil
	}
	if !e.program && e.number == 64 {
		if on != p.tuning() && p.latest != nil {
			p.switchTuner()
		}
		return p, nil
	}
	if p.tuning() {
		return p, nil
	}
	switch {
	case selectRig:
		if p.take.Busy() {
			p.saveNotice = recordingBlocked
			return p, nil
		}
		current := b.original.RigPath
		if b.midiTarget != nil {
			current = b.midiTarget.Path
		}
		var target *library.Entry
		if ref, i := b.session.Show.Program(int(e.number)); e.program && i >= 0 {
			entry, status := b.session.ResolveRig(ref)
			if status != library.RigSlotReady {
				p.saveNotice = "PC Rig " + string(status)
				return p, nil
			}
			target = &entry
		} else {
			target = midiRig(b.session.Entries, current, e)
		}
		if target == nil {
			return p, nil
		}
		if b.midiTarget != nil {
			if target.Path != current {
				b.midiTarget = target
				b.queued = "p"
				b.cancel()
			}
			return p, nil
		}
		return p.applyRig(target)
	case e.number >= 20 && e.number < 28:
		i := int(e.number) - 20
		if i < len(p.rig.Blocks) {
			v := p.controls.Settings()
			if v.Blocks[i].Bypass == !on {
				return p, nil
			}
			v.Blocks[i].Bypass = !on
			if err := p.controls.UpdateLiveEffects(v); err != nil {
				return p, nil
			}
			p.edits = ampHistory{}
		}
	case e.number == 7 || e.number == 11:
		p.expressionGain(e, e.number == 7, dsp.MinGainDB, dsp.MaxGainDB)
	}
	return p, nil
}

// Use the full catalog, independent of the browser filter. Equal hashes
// at different paths still occupy different slots. Return a snapshot so
// the worker never reads mutable catalog entries.
func midiRig(entries []library.Entry, current string, e midiEvent) *library.Entry {
	first, previous := -1, -1
	slot := 0
	for i := range entries {
		if entries[i].Kind != "rig" {
			continue
		}
		if e.program {
			if slot == int(e.number) {
				return new(entries[i])
			}
			slot++
			continue
		}
		if first < 0 {
			first = i
		}
		if previous >= 0 {
			if e.number == 80 && entries[previous].Path == current {
				return new(entries[i])
			}
			if e.number == 81 && entries[i].Path == current {
				return new(entries[previous])
			}
		}
		previous = i
	}
	if e.program || first < 0 {
		return nil
	}
	if e.number == 80 {
		return new(entries[first])
	}
	return new(entries[previous])
}

// Once picked up, the last pedal value equals the live target. Any other
// edit moves the target away and requires another match or crossing.
type outputPedal struct {
	cc              byte
	seen            bool
	last, low, high int
}

func (p *panel) expressionGain(e midiEvent, output bool, low, high int) {
	gain := low + (int(e.value)*(high-low)+63)/127
	target := &p.input
	if output {
		target = &p.output
		opts := p.browser.session.MIDIOutput
		if opts.MaxDB != nil {
			high = min(high, *opts.MaxDB)
			gain = min(gain, high)
		}
		if opts.Pickup {
			if !p.canPerform() {
				return
			}
			prev := p.outputPedal
			p.outputPedal = outputPedal{cc: e.number, seen: true, last: gain, low: low, high: high}
			if *target < low || *target > high {
				return
			}
			crossed := prev.seen && min(prev.last, gain) <= *target && *target <= max(prev.last, gain)
			if gain != *target && !crossed {
				return
			}
		}
	}
	if gain != *target {
		*target = gain
		if p.publishGains() {
			p.edits = ampHistory{}
		}
	}
}
