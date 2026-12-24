package tui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/tuner"
)

const (
	guide       = -1
	chromatic   = 0
	dropD       = 7 // direct shortcut, independent of the selected set
	inTuneCents = 3
	guideCents  = 100
)

var tunings = [...]struct {
	name    string
	strings [6]int // MIDI notes, first to sixth
}{
	{"Standard", [6]int{64, 59, 55, 50, 45, 40}},
	{"Drop D", [6]int{64, 59, 55, 50, 45, 38}},
	{"Half down", [6]int{63, 58, 54, 49, 44, 39}},
}

type tunerDisplay struct {
	set, target int
	stringNo    int
	seen        time.Time
	history     [3]tuner.Reading // newest first
}

func (p *panel) switchTuner() {
	p.stopRecording()
	p.toggleTuner()
}

func (p *panel) toggleTuner() {
	p.menuOpen = false
	p.editNotice = ""
	p.resumeBeat = p.resumeBeat || p.clicking
	p.clicking = false
	p.generation = p.controls.ToggleTuner()
	if p.setTuning != nil {
		p.setTuning(p.tuning())
	}
	p.meterModeChanged = true
	p.tunerDisplay = tunerDisplay{set: p.set, target: p.target}
}

func (p *panel) selectTarget(target int) {
	d := &p.tunerDisplay
	if target == guide && d.target == guide {
		d.set = (d.set + 1) % len(tunings)
	} else if target == d.target {
		return
	}
	d.target = target
	p.resetTunerHistory()
}

func (p *panel) adjustReference(key string) {
	a4 := tuner.DefaultA4
	switch key {
	case "f7":
		a4 = max(tuner.MinA4, p.tunerA4-1)
	case "f8":
		a4 = min(tuner.MaxA4, p.tunerA4+1)
	}
	if a4 == p.tunerA4 {
		return
	}
	p.tunerA4 = a4
	if p.browser != nil {
		p.browser.session.TunerA4 = a4
	}
	p.resetTunerHistory()
}

func (p *panel) resetTunerHistory() {
	// Ignore even measurements not yet polled when the target changed.
	p.tunerDisplay = tunerDisplay{set: p.set, target: p.target, seen: p.tunerNow()}
}

func (d *tunerDisplay) tuningSet() int {
	if d.target == dropD {
		return 1
	}
	return d.set
}

func (d *tunerDisplay) stringFor(hz float64, a4 int) int {
	switch d.target {
	case dropD:
		return 6
	case guide:
		if hz <= 0 {
			return 0
		}
		match := 0
		for i, s := range tunings[d.set].strings {
			if math.Abs(tuner.CentsFrom(hz, a4, s)) <= guideCents+1e-9 { // allow for log2 rounding at a semitone
				if match != 0 {
					return 0
				}
				match = i + 1
			}
		}
		return match
	default:
		return d.target
	}
}

func (p *panel) fresh(r tuner.Reading, now time.Time) bool {
	age := now.Sub(r.At)
	return r.Generation == p.generation && age >= 0 && age < tuner.MaxAge && r.Hz > 0 && r.Note != ""
}

func (p *panel) updatePitch(r tuner.Reading) {
	now := p.tunerNow()
	r.Pitch = tuner.PitchAt(r.Hz, p.tunerA4)
	if !p.fresh(r, now) || r.At.Before(p.seen) {
		if r.Generation == p.generation && r.At.After(p.seen) && !r.At.After(now) {
			p.seen = r.At
		}
		p.history = [3]tuner.Reading{}
		p.stringNo = 0
		return
	}
	if r.At.Equal(p.seen) {
		return
	}
	p.seen = r.At
	n := p.stringFor(r.Hz, p.tunerA4)
	if n != p.stringNo || r.Note != p.history[0].Note || !p.fresh(p.history[0], now) {
		p.history = [3]tuner.Reading{}
	}
	p.stringNo = n
	if n != 0 {
		r.Cents = tuner.CentsFrom(r.Hz, p.tunerA4, tunings[p.tuningSet()].strings[n-1])
	}
	p.history = [3]tuner.Reading{r, p.history[0], p.history[1]}
}

func (p panel) displayedPitch() tuner.Pitch {
	now := p.tunerNow()
	if !p.fresh(p.history[0], now) {
		return tuner.Pitch{}
	}
	r := p.history[0]
	if p.fresh(p.history[2], now) {
		// Sort the view's copy, leaving the measurement order intact.
		slices.SortFunc(p.history[:], func(a, b tuner.Reading) int { return cmp.Compare(a.Cents, b.Cents) })
		r = p.history[1]
	}
	r.Cents = math.Round(r.Cents*10) / 10
	if r.Cents == 0 {
		r.Cents = 0 // avoid displaying -0.0
	}
	return r.Pitch
}

func (p panel) tunerLines(w int, state string) []string {
	center := func(s string) string {
		return strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s
	}
	header := fmt.Sprintf("TUNER / DRY  A4=%d Hz", p.tunerA4)
	set := tunings[p.tuningSet()]
	pitch := p.displayedPitch()
	n := p.stringNo
	if pitch.Hz == 0 {
		n = p.stringFor(0, p.tunerA4)
	}
	label := "Chromatic Auto"
	if p.target == chromatic {
		if pitch.Hz > 0 {
			label += "  " + pitch.Note
		}
	} else {
		mode := "Fixed"
		if p.target == guide {
			mode = "Guide"
		}
		label = set.name + " " + mode
		if n != 0 {
			label += fmt.Sprintf("  S%d  %s", n, tuner.NoteName(set.strings[n-1]))
		}
	}
	lines := []string{
		"\x1b[1m" + header + "\x1b[0m" + strings.Repeat(" ", max(0, w-ansi.StringWidth(header)-ansi.StringWidth(state))) + state,
		center("\x1b[36mTarget  " + label + "\x1b[0m"),
	}
	if p.height >= 14 {
		var notes []string
		for i := 6; i >= 1; i-- {
			notes = append(notes, fmt.Sprintf("%d:%s", i, tuner.NoteName(set.strings[i-1])))
		}
		lines = append(lines, center(strings.Join(notes, " ")), section("PITCH", w))
	}

	value, hint := "Pitch  Waiting for input", "Play one string at a time"
	if pitch.Hz > 0 {
		value = fmt.Sprintf("Pitch \x1b[1m%s\x1b[0m  %.2f Hz", pitch.Note, pitch.Hz)
		if p.target == guide && n == 0 {
			hint = "Select a string (1–6)"
			pitch = tuner.Pitch{}
		} else {
			value += fmt.Sprintf("  %+.1f cents", pitch.Cents)
			hint = tunerHint(pitch.Cents)
		}
	}
	lines = append(lines, center(value))
	if p.height >= 12 {
		lines = append(lines, center("-50"+strings.Repeat(" ", w/2-5)+"0"+strings.Repeat(" ", w/2-5)+"+50"))
	}
	clip := p.clipHint()
	gauge := tunerGauge(pitch, w)
	if p.height == 10 && clip != "" {
		gauge = tunerGauge(pitch, w-ansi.StringWidth(clip)-2) + "  " + clip
	}
	if pitch.Hz == 0 && p.interrupted() {
		hint = "Muted · " + p.muteReason
	}
	lines = append(lines, center(gauge), center(hint))
	if p.height >= 12 || (p.height == 11 && clip != "") {
		if clip == "" {
			lines = append(lines, section("LEVELS", w))
		} else {
			lines = append(lines, center(clip))
		}
	}
	keys := p.muteKey()
	if w >= 52 {
		keys += " r Clear peaks"
	}
	if p.canGoBack() {
		keys += " Esc Back"
	} else {
		keys += " t Back"
	}
	if p.canHelp() {
		if ansi.StringWidth(keys+" ? Help q Quit") <= w {
			keys += " ? Help"
		} else {
			keys += " ?"
		}
	}
	keys += " q Quit"
	lines = append(lines,
		p.meterRow("PRE", p.current.Input, p.held.Input, w),
		p.meterRow("POST", p.current.Output, p.held.Output, w),
	)
	hints := []string{center("F6 Guide 0 Chromatic 1–6 Lock"), center("F7− F8+ F9=440 Hz d Drop D  t Back")}
	// A preview needs its own return instructions on compact terminals.
	if p.take.Path != "" && p.take.Err == nil && !p.take.Busy() && p.recorder != nil && (p.browser == nil || p.browser.session.Return == nil) {
		saved := p.recordingLines(w)
		lines = append(lines, saved[1:]...)
		if len(lines)+2 <= p.height {
			lines = append(lines, saved[0])
		}
	}
	if b := p.browser; b != nil && b.session.Return != nil {
		lines = append(lines, "Preview y Keep / n Revert after t")
	}
	lines = append(lines, hints[:min(len(hints), max(0, p.height-len(lines)-1))]...)
	return append(lines, center(keys))
}

func tunerHint(cents float64) string {
	switch {
	case math.Abs(cents) >= 300:
		return "\x1b[1;33mCheck string and target note\x1b[0m"
	case math.Abs(cents) <= inTuneCents:
		return "\x1b[1;32mOK  In tune\x1b[0m"
	case cents < 0:
		return "\x1b[1;33mFlat  →  Tune up\x1b[0m"
	default:
		return "\x1b[1;33mTune down  ←  Sharp\x1b[0m"
	}
}

func tunerGauge(pitch tuner.Pitch, w int) string {
	half := max(0, (w-5)/2)
	bar := []rune(strings.Repeat("─", 2*half+1))
	bar[half] = '│'
	if pitch.Hz > 0 {
		pos := int(math.Round(pitch.Cents * float64(half) / 50))
		color := "\x1b[1;33m"
		if math.Abs(pitch.Cents) <= inTuneCents {
			color = "\x1b[1;32m"
			pos = 0
		}
		i := half + max(-half, min(half, pos))
		return "− " + string(bar[:i]) + color + "●\x1b[0m" + string(bar[i+1:]) + " +"
	}
	return "− " + string(bar) + " +"
}
