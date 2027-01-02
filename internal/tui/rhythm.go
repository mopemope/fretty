package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
)

var drumPatterns = [dsp.PatternCount]struct{ name, detail string }{
	dsp.Rock8:       {"Rock 8", "Straight eighths"},
	dsp.Heavy:       {"Rock 8 Heavy", "Extra kicks"},
	dsp.Rock16:      {"Rock 16", "Sixteenth hats"},
	dsp.Shuffle:     {"Shuffle", "Swing eighths"},
	dsp.HalfTime:    {"Half Time", "Snare on 3"},
	dsp.Pocket:      {"Pocket", "Syncopated kick"},
	dsp.Funk16:      {"Funk 16", "Ghost snares"},
	dsp.FourFloor:   {"Four Floor", "Offbeat hats"},
	dsp.Punk:        {"Punk", "Double time"},
	dsp.Train:       {"Train", "Rolling snare"},
	dsp.Blues12:     {"Blues 12", "Triplet hats"},
	dsp.JazzSwing:   {"Jazz Swing", "Light skip beat"},
	dsp.HardRock:    {"Hard Rock", "Quarter hats"},
	dsp.Gallop:      {"Gallop", "Kick bursts"},
	dsp.OneDrop:     {"One Drop", "Drop on 3"},
	dsp.HalfShuffle: {"Half Shuffle", "Triplet ghosts"},
}

var kitNames = [dsp.KitCount]string{"Rock", "Dry", "Warm", "Deep", "Bright"}

type rhythmPanel struct {
	help      bool
	editDrums bool
	entryBPM  int
	digits    string
	tempoTaps
}

type tempoTaps struct {
	taps []time.Time
}

// Average the last four intervals. A long pause starts a fresh estimate.
func (r *tempoTaps) tap(now time.Time) int {
	if n := len(r.taps); n > 0 {
		gap := now.Sub(r.taps[n-1])
		// Allow 10% timing variation near the fastest beat. Dropping
		// a slightly early tap would halve the estimated tempo.
		if gap < (time.Minute/dsp.MaxBPM)*9/10 {
			return 0
		}
		// Allow the same margin for a late tap at the slowest tempo.
		if gap > (time.Minute/dsp.MinBPM)*11/10 {
			r.taps = nil
		}
		if len(r.taps) == 5 {
			r.taps = r.taps[1:]
		}
	}
	r.taps = append(r.taps, now)
	if len(r.taps) < 2 {
		return 0
	}
	elapsed := now.Sub(r.taps[0])
	bpm := int((time.Minute*time.Duration(len(r.taps)-1) + elapsed/2) / elapsed)
	return max(dsp.MinBPM, min(bpm, dsp.MaxBPM))
}

func (p *panel) syncRhythm() {
	p.controls.SetDelayTempo(p.click.BPM)
	p.clickHint = true
	if !p.clicking {
		p.controls.SetMetronome(0)
		return
	}
	p.controls.SetRhythmGains(p.click.GainDB, p.click.DrumGainDB)
	if p.drums {
		p.controls.SetDrumKit(p.click.BPM, p.click.Pattern, p.click.Kit, p.click.CountIn)
	} else {
		p.controls.SetClick(p.click.BPM, p.click.Meter)
	}
}

func (p panel) canOpenRhythm() bool {
	return p.latest != nil && p.page == 0 && !p.menuOpen && p.rigSlots == nil && p.canNavigate()
}

func (p *panel) rhythmKey(key string, repeat bool) {
	c := p.click
	switch key {
	case "k", "d":
		p.clickHint = true
		if repeat || p.muted {
			return
		}
		drums := key == "d"
		if drums && dsp.MeterBeats(c.Meter) != 4 {
			p.editNotice = "Drums need 4/4"
			if p.canOpenRhythm() {
				p.editNotice += " · F10 → b"
			}
			return
		}
		p.clicking = !p.clicking || p.drums != drums
		p.drums = drums
		if p.rhythm != nil {
			p.rhythm.editDrums = drums
		}
		p.resumeBeat = false
	case "D", "shift+d", "right", "left":
		if repeat {
			return
		}
		p.patternHint = true
		delta := dsp.DrumPattern(1)
		if key == "left" {
			delta = dsp.PatternCount - 1
		}
		c.Pattern = (c.Pattern + delta) % dsp.PatternCount
	case ",", ".":
		drums := p.drums
		if p.rhythm != nil {
			drums = p.rhythm.editDrums
		}
		gain := &c.GainDB
		if drums {
			gain = &c.DrumGainDB
		}
		if key == "," {
			*gain = max(dsp.MinGainDB, *gain-1)
		} else {
			*gain = min(dsp.MaxGainDB, *gain+1)
		}
	case "[", "down":
		c.BPM = max(dsp.MinBPM, c.BPM-1)
	case "]", "up":
		c.BPM = min(dsp.MaxBPM, c.BPM+1)
	case "{", "shift+[":
		c.BPM = max(dsp.MinBPM, c.BPM-10)
	case "}", "shift+]":
		c.BPM = min(dsp.MaxBPM, c.BPM+10)
	default:
		return
	}
	p.syncRhythm()
}

func (p *panel) rhythmPanelKey(msg tea.KeyPressMsg) {
	r, key := p.rhythm, shortcut(msg)
	if r.help {
		switch key {
		case "esc", "?", "f10":
			if !msg.IsRepeat {
				r.help = false
			}
			return
		case "m", "v":
		default:
			return
		}
	} else if key == "?" && r.digits == "" && !msg.IsRepeat {
		r.help = true
		return
	}
	switch key {
	case "esc", "f10":
		if !msg.IsRepeat {
			if key == "esc" && r.digits != "" {
				r.digits = ""
				return
			}
			p.rhythm = nil
			p.clickHint = true
		}
	case "m":
		p.muteFor("Manual")
		r.digits = ""
	case "u":
		if !msg.IsRepeat && r.digits == "" {
			p.mute(false)
		}
	case "v":
		if !msg.IsRepeat && (p.take.Active || p.take.Preparing) {
			p.stopRecording()
		}
	case "tab", "shift+tab":
		if !msg.IsRepeat && r.digits == "" {
			r.editDrums = !r.editDrums
		}
	case "b":
		if !msg.IsRepeat && r.digits == "" {
			r.taps = nil
			p.click.Meter = dsp.NextMeter(p.click.Meter)
			if p.drums {
				p.clicking, p.drums, p.resumeBeat = false, false, false
			}
			r.editDrums = false
			p.editNotice = ""
			p.syncRhythm()
		}
	case "j", "l":
		if msg.IsRepeat || r.digits != "" {
			return
		}
		step := dsp.DrumKit(1)
		if key == "j" {
			step = dsp.KitCount - 1
		}
		p.click.Kit = (p.click.Kit + step) % dsp.KitCount
		p.syncRhythm()
	case "c":
		if !msg.IsRepeat {
			p.click.CountIn = !p.click.CountIn
		}
	case "h", "x", "r":
		if msg.IsRepeat || r.digits != "" {
			return
		}
		r.taps = nil
		switch key {
		case "h":
			p.click.BPM = max(dsp.MinBPM, (p.click.BPM+1)/2)
		case "x":
			p.click.BPM = min(dsp.MaxBPM, p.click.BPM*2)
		case "r":
			p.click.BPM = r.entryBPM
		}
		p.syncRhythm()
	case "backspace":
		if len(r.digits) > 0 {
			r.digits = r.digits[:len(r.digits)-1]
		}
	case "enter":
		if bpm, _ := strconv.Atoi(r.digits); bpm >= dsp.MinBPM && bpm <= dsp.MaxBPM {
			p.click.BPM = bpm
			r.digits = ""
			p.syncRhythm()
		}
	case "space", " ":
		if !msg.IsRepeat {
			r.digits = ""
			if bpm := r.tap(time.Now()); bpm != 0 {
				p.click.BPM = bpm
				p.syncRhythm()
			}
		}
	default:
		if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
			if !msg.IsRepeat && len(r.digits) < 3 {
				r.digits += key
				r.taps = nil
			}
			return
		}
		if r.digits != "" && key != "d" && key != "k" {
			return
		}
		r.taps = nil
		p.rhythmKey(key, msg.IsRepeat)
	}
}

// Keep the active number readable without color and separate the two
// groups of three eighths in compound time.
func beatStrip(beats, current int) string {
	var strip strings.Builder
	for i := 1; i <= beats; i++ {
		if beats == 6 && i == 4 {
			strip.WriteString(" │ ")
		}
		if i == current {
			strip.WriteString(focus.Render("[" + strconv.Itoa(i) + "]"))
		} else {
			strip.WriteString(" " + strconv.Itoa(i) + " ")
		}
	}
	return strip.String()
}

func barLabel(pos dsp.RhythmPosition) string {
	if pos.Bar > 0 {
		return fmt.Sprintf("BAR %03d", pos.Bar)
	}
	if pos.Beat > 0 {
		return "COUNT IN"
	}
	return ""
}

// Show the sounding pattern until the quarter-note latch. When stopped,
// playing a click or counting in, preview the selection without a playhead.
func (p panel) drumRows(w int, pos dsp.RhythmPosition) []string {
	c := p.click
	playing := p.drums && pos.Bar > 0
	pattern := c.Pattern
	title := fmt.Sprintf("PATTERN  ← →  %02d/%d", c.Pattern+1, dsp.PatternCount)
	if playing {
		pattern = pos.Pattern
		if pattern != c.Pattern || pos.Kit != c.Kit {
			title += "  NEXT BEAT"
		}
	}
	// Reserve space for volume, transport, warnings, recording and mute.
	showGrid := p.height >= 18 && dsp.MeterBeats(c.Meter) == 4
	columns := 1
	if w >= 66 {
		columns = 2
	}
	total := (len(drumPatterns) + columns - 1) / columns
	rows := p.height - 12
	legend := showGrid && p.height >= 21
	if showGrid {
		rows -= 4
	}
	// Keep all sixteen choices visible at 80×24, even with a pending change.
	const marks = "X Accent x Light g Ghost · Rest"
	if legend {
		if columns == 2 {
			title += "  " + marks
		} else {
			rows--
		}
	}
	lines := []string{section(title, w)}
	rows = min(total, rows)
	start := min(max(0, int(c.Pattern)/columns-1), total-rows)
	for i := start; i < start+rows; i++ {
		var row string
		for j := i * columns; j < min((i+1)*columns, len(drumPatterns)); j++ {
			info := drumPatterns[j]
			entry := fmt.Sprintf("%-13s %-17s", info.name, info.detail)
			if dsp.DrumPattern(j) == c.Pattern {
				row += focus.Render("› " + entry)
			} else {
				row += "  " + entry
			}
		}
		lines = append(lines, row)
	}
	kit := fmt.Sprintf("j/l Kit  %d/%d  %s", c.Kit+1, dsp.KitCount, kitNames[c.Kit])
	if w >= 48 {
		kit = "j/l Kit "
		for i, name := range kitNames {
			if dsp.DrumKit(i) == c.Kit {
				kit += focus.Render(" [" + name + "]")
			} else {
				kit += "  " + name + " "
			}
		}
	}
	lines = append(lines, kit)
	if showGrid {
		if !playing {
			pos = dsp.RhythmPosition{}
		}
		lines = append(lines, drumLanes(w, pattern.Grid(), pos)...)
		if legend && columns == 1 {
			lines = append(lines, marks)
		}
	}
	return lines
}

func drumLanes(w int, grid dsp.DrumGrid, pos dsp.RhythmPosition) []string {
	steps := grid.StepsPerBeat()
	head := "1e+a2e+a3e+a4e+a"
	if steps == 3 {
		head = "1+a2+a3+a4+a"
	}
	// Six label cells, plus brackets and a trailing space per beat.
	free := w - 6 - 4*(steps+3)
	spacing := strings.Repeat(" ", min(2, max(0, free)/(4*(steps-1))))
	var lines []string
	for _, lane := range []struct{ label, marks string }{
		{"Beat", head}, {"Kick", grid.Kick}, {"Snare", grid.Snare}, {"Hat", grid.Hat},
	} {
		var line strings.Builder
		fmt.Fprintf(&line, "%-6s", lane.label)
		for beat := 1; beat <= 4; beat++ {
			active := pos.Beat == beat
			if active {
				line.WriteByte('[')
			} else {
				line.WriteByte(' ')
			}
			for step := 0; step < steps; step++ {
				if step != 0 {
					line.WriteString(spacing)
				}
				mark := string(lane.marks[(beat-1)*steps+step])
				if mark == "." {
					mark = "·"
				}
				if active && pos.Step == step {
					if lane.label == "Beat" {
						mark = "▼"
					}
					mark = focus.Render(mark)
				}
				line.WriteString(mark)
			}
			if active {
				line.WriteString("] ")
			} else {
				line.WriteString("  ")
			}
		}
		lines = append(lines, line.String())
	}
	return lines
}

func (p panel) rhythmLines(w int, state string) []string {
	r, c := p.rhythm, p.click
	if r.help {
		lines := p.appendWarning([]string{"Rhythm Help  " + state})
		lines = append(lines, p.recordingLines(w)...)
		return append(lines, "k Click   d Drums (4/4)  b Meter",
			"←→ Pattern  j/l Kit  c Count-in",
			"Tab Target   , . Volume",
			"Space Tap   BPM + Enter",
			"↑↓ ±1   { } ±10   r Reset 120",
			"h Half   x Double",
			"m Mute   ? / Esc Back")
	}
	transport := "k Click    d Drums"
	if p.clicking {
		if p.drums {
			transport = "k Click    d Stop drums"
		} else {
			transport = "k Stop click    d Drums"
		}
	}
	if dsp.MeterBeats(c.Meter) != 4 {
		transport = "k Click · Drums 4/4 only"
	}
	count := "OFF"
	if c.CountIn {
		count = "1 bar"
	}
	pos := p.controls.RhythmPosition()
	beats := dsp.MeterBeats(c.Meter)
	tempo := fmt.Sprintf("%d BPM  %s", c.BPM, beatStrip(beats, pos.Beat))
	if beats == 4 {
		if w >= 44 {
			tempo += "   c Count-in " + count
		} else {
			tempo += "  c In " + count
		}
	}
	click := fmt.Sprintf("Click %+ddB", c.GainDB)
	drums := fmt.Sprintf("Drums %+ddB", c.DrumGainDB)
	if r.editDrums {
		drums = "[" + drums + "]"
	} else {
		click = "[" + click + "]"
	}
	edit := "Type BPM + Enter   Space Tap"
	if r.digits != "" {
		edit = "BPM " + r.digits + "_  Enter Set  Esc Cancel"
		if n, _ := strconv.Atoi(r.digits); n < dsp.MinBPM || n > dsp.MaxBPM {
			edit = "BPM " + r.digits + "_  40–240 only  Esc Cancel"
		}
	} else if len(r.taps) > 0 {
		edit = "Space Tap again   Type BPM + Enter"
	}
	meter := c.Meter
	if meter == "" {
		meter = "4/4"
	}
	header := accent.Render("RHYTHM") + "   " + state + "  b " + meter
	if pos.Beat > 0 && p.gapDeadline.IsZero() && p.saveNotice != gapMarked {
		header += "   " + accent.Render(barLabel(pos))
	}
	lines := []string{header, strong.Render(tempo)}
	if r.digits != "" {
		lines = append(lines, drumPatterns[c.Pattern].name, edit, "Backspace Erase   Space Tap", click+"  "+drums, transport)
	} else {
		if p.height >= 16 {
			lines = append(lines, p.drumRows(w, pos)...)
			label := fmt.Sprintf("CONTROLS   h Half  x Double  r Restore %d", r.entryBPM)
			if w < 48 {
				label = fmt.Sprintf("CONTROLS  h ½  x 2×  r %d", r.entryBPM)
			}
			lines = append(lines, section(label, w))
		} else {
			lines = append(lines, "← → "+accent.Render(drumPatterns[c.Pattern].name)+"   j/l Kit "+kitNames[c.Kit])
		}
		lines = append(lines,
			"↑ ↓ BPM ±1   { } ±10   , . Volume",
			edit,
			"Tab  "+click+"  "+drums,
			transport,
		)
	}
	lines = p.appendWarning(lines)
	lines = append(lines, p.recordingLines(w)...)
	if r.digits != "" {
		return append(lines, "m Mute   F10 Back   q Quit")
	}
	return append(lines, p.muteKey()+"  Esc Back  q Quit ?")
}

func (p panel) clickLines(w int) []string {
	return p.clickLinesAt(w, p.controls.RhythmPosition())
}

func (p panel) clickLinesAt(w int, pos dsp.RhythmPosition) []string {
	c := p.click
	status := fmt.Sprintf("k Click/d Drums OFF %d BPM", c.BPM)
	switch {
	case p.muted:
		status = fmt.Sprintf("u → k Click/d Drums %d BPM", c.BPM)
	case p.clicking:
		label := "k Click ON"
		if p.drums {
			label = "d " + drumPatterns[c.Pattern].name
		}
		if pos.Bar == 0 && pos.Beat > 0 {
			label = "d Count-in"
		}
		status = fmt.Sprintf("%s %d BPM", label, c.BPM)
	}
	if p.resumeBeat && !p.clicking && !p.patternHint {
		key := "k Click"
		if p.drums {
			key = "d Drums"
		}
		if p.muted {
			key = "u → " + key
		}
		status = fmt.Sprintf("%s resume %d BPM", key, c.BPM)
	}
	if dsp.MeterBeats(c.Meter) != 4 {
		status = fmt.Sprintf("%s %d BPM k Click", c.Meter, c.BPM)
	}
	target, gain := "k", c.GainDB
	if p.drums {
		target, gain = "d", c.DrumGainDB
	}
	if p.clicking {
		target = ""
	}
	level := fmt.Sprintf(" %s%+ddB", target, gain)
	if p.clicking {
		beats := dsp.MeterBeats(c.Meter)
		dots := []rune(strings.Repeat("○", beats))
		if pos.Beat > 0 && pos.Beat <= beats {
			dots[pos.Beat-1] = '●'
		}
		status += " " + string(dots)
		if pos.Beat > 0 {
			if number := fmt.Sprintf(" %d/%d", pos.Beat, beats); ansi.StringWidth(status+number+level) <= w {
				status += number
			}
			if bar := "  " + barLabel(pos); !p.playView && pos.Bar > 0 && ansi.StringWidth(status+bar+level) <= w {
				status += bar
			}
		}
		if kit := "  Kit " + kitNames[c.Kit]; p.drums && ansi.StringWidth(status+kit+level) <= w {
			status += kit
		}
	}
	status += level
	tempo := "[] BPM"
	if p.stageMix.chain {
		tempo = ""
	}
	hints := strings.TrimSpace(tempo + "  ,. Vol")
	if p.page == 0 {
		if p.patternHint && (!p.clicking || !p.drums) {
			hints = "Shift+D " + drumPatterns[c.Pattern].name
		} else {
			hints += "  Shift+D Next"
		}
		if p.canOpenRhythm() {
			hints += "  F10 Rhythm"
		}
	}
	if dsp.MeterBeats(c.Meter) != 4 {
		hints = "Drums 4/4 only"
		if p.canOpenRhythm() {
			hints = "F10 b Meter · " + hints
		}
	}
	if ansi.StringWidth(hints) > w {
		hints = strings.ReplaceAll(hints, "  ", " ")
	}
	if ansi.StringWidth(hints) > w {
		hints = strings.Replace(hints, "Shift+D", "D", 1)
	}
	if ansi.StringWidth(status+" "+hints) <= w {
		return []string{status + " " + hints}
	}
	return []string{status, hints}
}
