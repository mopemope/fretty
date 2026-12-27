package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

// Compare the named pairs, even when a switch changed which pair is active.
func gainPairs(in, out int, m config.GainMemory) (string, [4]int) {
	switch m.Active {
	case "B":
		return "B", [4]int{m.OtherInput, m.OtherOutput, in, out}
	case "A":
		return "A", [4]int{in, out, m.OtherInput, m.OtherOutput}
	default:
		return "A", [4]int{in, out, in, out}
	}
}

type saveChanges []string

func (d *saveChanges) add(label, before, after string) {
	if before != after {
		*d = append(*d, fmt.Sprintf("%-11s  %s → %s", label, before, after))
	}
}

func (d *saveChanges) db(label string, before, after int) {
	if before != after {
		*d = append(*d, fmt.Sprintf("%-11s  %+d → %+d dB", label, before, after))
	}
}

// Amp and the muted save prompt share the same comparison against the baseline.
func (p panel) saveChanges() saveChanges {
	if !p.ampUnsaved() {
		return nil
	}
	var d saveChanges
	b := p.baseline
	old, x := gainPairs(b.input, b.output, b.memory)
	active, y := gainPairs(p.input, p.output, p.savedGainMemory())
	d.add("Gain A/B", old, active)
	for i, label := range []string{"Input A", "Output A", "Input B", "Output B"} {
		d.db(label, x[i], y[i])
	}
	a, v := b.edit, p.ampState().edit
	if a.Pitch.Semitones != v.Pitch.Semitones {
		d = append(d, fmt.Sprintf("%-11s  %+d → %+d st", "Pitch", a.Pitch.Semitones, v.Pitch.Semitones))
	}
	mix := func(v float32) string { return fmt.Sprintf("%.2f%%", v*100) }
	d.add("Pitch Mix", mix(a.Pitch.Mix), mix(v.Pitch.Mix))
	d.fx(a.FX, v.FX)
	d.add("Gate", on(a.Gate.Enabled), on(v.Gate.Enabled))
	d.db("Threshold", a.Gate.Threshold, v.Gate.Threshold)
	d.db("Range", a.Gate.Range, v.Gate.Range)
	ms := func(n int) string { return fmt.Sprintf("%d ms", n) }
	d.add("Hold", ms(a.Gate.Hold), ms(v.Gate.Hold))
	d.add("Release", ms(a.Gate.Release), ms(v.Gate.Release))
	d.add("DC block", on(a.Master.DC), on(v.Master.DC))
	d.db("Bass", a.Master.Bass, v.Master.Bass)
	d.db("Middle", a.Master.Middle, v.Master.Middle)
	d.db("Treble", a.Master.Treble, v.Master.Treble)

	// Stage numbers refer to positions in the chain, as in Rig edit.
	from, to := b.rig.Blocks, p.switchBlocks()
	if p.amp == nil && p.demoTick == nil && p.rig != nil {
		to = p.rig.Blocks
	}
	for i := range max(len(from), len(to)) {
		label := fmt.Sprintf("Stage %d", i+1)
		switch {
		case i >= len(to):
			d.add(label, stageAsset(from[i]), "Removed")
		case i >= len(from):
			stage := v.Blocks[i]
			d.add(label, "Added", fmt.Sprintf("%s (%s, In %+d dB, Out %+d dB, Mix %.2f%%)",
				stageAsset(to[i]), on(!stage.Bypass), stage.InDB, stage.OutDB, stage.Mix*100))
		default:
			left, right := from[i], to[i]
			l, r := stageAsset(left), stageAsset(right)
			if l == r && left.File != right.File {
				l, r = cleanLabel(left.File), cleanLabel(right.File)
			} else if l == r && !strings.EqualFold(left.SHA256, right.SHA256) {
				r += " (updated)"
			}
			d.add(label, l, r)
			d.stage(i+1, a.Blocks[i], v.Blocks[i])
			before, after := a.Blocks[i].AmpGain, v.Blocks[i].AmpGain
			if old == "B" {
				before = before.Swapped()
			}
			if active == "B" {
				after = after.Swapped()
			}
			for _, slot := range []string{"A", "B"} {
				prefix := fmt.Sprintf("S%d ", i+1)
				d.db(prefix+"GAIN "+slot, before.DB, after.DB)
				d.add(prefix+"Trim "+slot, on(before.Compensate), on(after.Compensate))
				before, after = before.Swapped(), after.Swapped()
			}
		}
	}
	if len(d) == 0 {
		d = append(d, "Chain settings changed")
	}
	return d
}

func stageAsset(b dsp.Block) string {
	kind := b.Kind
	if k := switchKind(b); k >= 0 {
		kind = switchNames[k]
	}
	return cleanLabel(kind + " " + filepath.Base(b.File))
}

func (d *saveChanges) stage(n int, a, b dsp.BlockEdit) {
	if a == b {
		return
	}
	prefix := fmt.Sprintf("S%d ", n)
	d.add(prefix+"Bypass", on(a.Bypass), on(b.Bypass))
	d.db(prefix+"Presence", a.AmpTone.Presence, b.AmpTone.Presence)
	d.db(prefix+"Resonance", a.AmpTone.Resonance, b.AmpTone.Resonance)
	d.db(prefix+"In", a.InDB, b.InDB)
	d.db(prefix+"Out", a.OutDB, b.OutDB)
	mix := func(v float32) string { return fmt.Sprintf("%.2f%%", v*100) }
	d.add(prefix+"Mix", mix(a.Mix), mix(b.Mix))
	d.add(prefix+"EQ", a.EQ.Position, b.EQ.Position)
	for i, x := range a.EQ.Bands {
		y := b.EQ.Bands[i]
		if x == y {
			continue
		}
		label := fmt.Sprintf("%sEQ%d", prefix, i+1)
		d.add(label, on(x.Enabled), on(y.Enabled))
		d.add(label+" Kind", x.Kind, y.Kind)
		d.add(label+" Hz", fmt.Sprint(x.Hz), fmt.Sprint(y.Hz))
		d.add(label+" dB", fmt.Sprintf("%+g", x.DB), fmt.Sprintf("%+g", y.DB))
		d.add(label+" Q", fmt.Sprintf("%.2f", x.Q), fmt.Sprintf("%.2f", y.Q))
	}
}

// Keep the title, destination divider, save controls and any error visible.
func (p panel) changeRoom() int {
	if p.chooser.overwrite {
		return p.height - 2 - 4
	}
	return p.height - 2 - 5
}

func (p panel) changePage(w int, key string) ([]string, int) {
	return p.chooser.changes.page(w, p.changeRoom()-1, p.chooser.changeTop, key)
}

func (changes saveChanges) page(w, room, offset int, key string) ([]string, int) {
	var rows []string
	for _, row := range changes {
		if ansi.StringWidth(row) > w {
			// Break long asset comparisons before the arrow when possible.
			row = strings.Replace(row, " → ", "\n  → ", 1)
			row = ansi.Hardwrap(row, w, true)
		}
		rows = append(rows, strings.Split(row, "\n")...)
	}
	last := max(0, len(rows)-room)
	top := scrollTop(key, min(offset, last), room, last)
	end := min(top+room, len(rows))
	title := fmt.Sprintf("CHANGES · %d", len(changes))
	if last > 0 {
		title += fmt.Sprintf(" ↑↓ PgUp/PgDn %d/%d", end, len(rows))
	}
	return append([]string{section(title, w)}, rows[top:end]...), top
}
