package tui

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/tuner"
)

const (
	maxTailWindows = (tuner.Window + tuner.Hop - 1) / tuner.Hop
	guide          = -1
	chromatic      = 0
	dropD          = 7 // direct shortcut, independent of the selected set
	inTuneCents    = 3
	guideCents     = 100
	stableDuration = 160 * time.Millisecond
)

var tunings = [...]struct {
	name    string
	strings [6]int // MIDI notes, first to sixth
}{
	{"Standard", [6]int{64, 59, 55, 50, 45, 40}},
	{"Drop D", [6]int{64, 59, 55, 50, 45, 38}},
	{"Half down", [6]int{63, 58, 54, 49, 44, 39}},
	{"Full down", [6]int{62, 57, 53, 48, 43, 38}},
	{"Drop C", [6]int{62, 57, 53, 48, 43, 36}},
	{"Open G", [6]int{62, 59, 55, 50, 43, 38}},
	{"DADGAD", [6]int{62, 57, 55, 50, 45, 38}},
}

// Divide one meter interval into three pitch reads. Each meter tick
// replaces the token, so delayed commands cannot start parallel chains.
const pitchInterval = meterInterval / 3

type tunerTick struct {
	generation uint64
	last       bool
}

func (p panel) pollTuner() bool {
	return p.tuning() && !p.help && !p.small() && !p.blurred
}

func (p *panel) nextTunerTick(last bool) tea.Cmd {
	tick := &tunerTick{generation: p.generation, last: last}
	p.pendingPitch = tick
	return tea.Tick(pitchInterval, func(time.Time) tea.Msg { return tick })
}

type tunerDisplay struct {
	autoStep               bool
	tailWindows            int
	armed                  bool
	quietSince, driftSince time.Time
	recheck                int
	pendingPitch           *tunerTick
	set, target            int
	stringNo               int
	confirmed              uint8 // one bit per string in the current tuning set
	seen                   time.Time
	inRangeSince           time.Time
	history                [3]tuner.Reading // newest first
}

func (p *panel) switchTuner() {
	if !p.tuning() && p.silentTuner && !p.muted {
		p.mute(true)
	} else {
		p.stopRecording()
	}
	p.tunerNotice = ""
	if p.tuning() && p.browser != nil {
		p.browser.session.Tuner = p.tunerSettings()
	}
	p.toggleTuner()
}

func (p *panel) toggleTuner() {
	p.menuOpen = false
	p.editNotice = ""
	p.resumeBeat = p.resumeBeat || p.clicking
	p.clicking = false
	p.generation = p.controls.ToggleTuner()
	p.clearFXPeaks()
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
		d.confirmed = 0
	} else if target == d.target {
		return
	}
	if target < 1 || target > 6 {
		d.autoStep = false
	}
	d.target = target
	p.resetTunerHistory()
}

// Start at the low string in automatic modes and after the independent
// D2 shortcut. A numbered lock continues toward the high strings.
func (d tunerDisplay) nextUnchecked() int {
	n := max(1, d.target)
	for range 6 {
		n--
		if n == 0 {
			n = 6
		}
		if d.confirmed&(1<<(n-1)) == 0 {
			return n
		}
	}
	return 0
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
	p.confirmed = 0
	p.resetTunerHistory()
}

func (p *panel) resetTunerHistory() {
	// Ignore even measurements not yet polled when the target changed.
	p.tunerDisplay = tunerDisplay{set: p.set, target: p.target, autoStep: p.autoStep, confirmed: p.confirmed, seen: p.tunerNow()}
}

func (d *tunerDisplay) tuningSet() int {
	if d.target == dropD && tunings[d.set].strings[5] != 38 {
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

func (p *panel) recentReading(r tuner.Reading, now time.Time) bool {
	age := now.Sub(r.At)
	return r.Generation == p.generation && age >= 0 && age < tuner.MaxAge
}

func (p *panel) updatePitch(r tuner.Reading) {
	now := p.tunerNow()
	if h := r.Previous; h != nil && p.recentReading(r, now) && r.At.After(p.seen) {
		// Find unconsumed measurements, respecting the target-change cutoff.
		n := 0
		for n < len(h) && h[n].At.After(p.seen) {
			n++
		}
		if n == len(h) || !h[n].At.Equal(p.seen) {
			// Worker reset or history overrun: continuity cannot be assumed.
			p.clearPitch()
		}
		target := p.target
		for i := n - 1; i >= 0; i-- {
			p.consumePitch(tuner.Reading{
				Generation: r.Generation, At: h[i].At, Level: h[i].Level,
				Pitch: tuner.Pitch{Hz: h[i].Hz}, Candidate: h[i].Candidate,
			}, now)
			if p.target != target {
				// An automatic target change discards the rest of this snapshot.
				return
			}
		}
	}
	r.Previous = nil
	p.consumePitch(r, now)
}

func (p *panel) toggleStep() {
	if !p.autoStep && (p.target < 1 || p.target > 6) {
		next := p.nextUnchecked()
		if next == 0 {
			return
		}
		p.selectTarget(next)
	}
	p.autoStep = !p.autoStep
	p.resetTunerHistory()
}

func (p *panel) clearPitch() {
	p.armed = false
	p.tailWindows = 0
	p.quietSince, p.driftSince = time.Time{}, time.Time{}
	p.inRangeSince = time.Time{}
	p.history = [3]tuner.Reading{}
	p.stringNo = 0
}

func (p *panel) consumePitch(r tuner.Reading, now time.Time) {
	if p.target > 0 && r.Candidate > 0 {
		n := p.stringFor(r.Hz, p.tunerA4)
		target := tunings[p.tuningSet()].strings[n-1]
		if math.Abs(tuner.CentsFrom(r.Candidate, p.tunerA4, target)) <= guideCents {
			r.Hz = r.Candidate
		}
	}
	r.Pitch = tuner.PitchAt(r.Hz, p.tunerA4)
	current := p.recentReading(r, now) && !r.At.Before(p.seen)
	if current && r.At.Equal(p.seen) && (r.Hz != 0 || p.history[0].Hz == 0) {
		return
	}
	if !current || r.Hz == 0 {
		// Only real, consecutive quiet measurements can release a held note.
		armed := current && r.At.After(p.seen) && p.armed && p.pollTuner() && p.recentReading(p.history[0], now)
		since := p.quietSince
		// At most two overlapping windows can contain the damped
		// note. Never count them toward silence or bridge a new attack.
		tail := p.tailWindows
		p.clearPitch()
		if armed {
			switch {
			case r.Level == tuner.Present && since.IsZero() && tail < maxTailWindows:
				p.armed = true
				p.tailWindows = tail + 1
			case r.Level == tuner.Silent || r.Level == tuner.Weak:
				p.armed = true
				p.quietSince = since
				if since.IsZero() {
					p.quietSince = r.At
				} else if r.At.Sub(since) >= stableDuration {
					if next := p.nextUnchecked(); next != 0 {
						p.selectTarget(next)
						return
					}
				}
			}
		}
		if current {
			// Keep the level for input guidance, never the old pitch.
			p.seen = r.At
			p.history[0] = r
		}
		return
	}
	p.quietSince = time.Time{}
	p.seen = r.At
	n := p.stringFor(r.Hz, p.tunerA4)
	if n != p.stringNo || !p.recentReading(p.history[0], now) {
		p.clearPitch()
	} else if r.Note != p.history[0].Note {
		// The nearest semitone can change while the same string drifts.
		p.history = [3]tuner.Reading{}
		p.inRangeSince = time.Time{}
	}
	p.stringNo = n
	if n != 0 {
		r.Cents = tuner.CentsFrom(r.Hz, p.tunerA4, tunings[p.tuningSet()].strings[n-1])
	}
	// Only new, consecutive measurements can confirm tuning. A median
	// that lags an excursion must never keep the confirmation alive.
	if (p.target == guide && n == 0) || math.Abs(displayCents(r.Cents)) > inTuneCents {
		p.inRangeSince = time.Time{}
	} else if p.inRangeSince.IsZero() {
		p.inRangeSince = r.At
	}
	p.history = [3]tuner.Reading{r, p.history[0], p.history[1]}
	// Damping can also bias the last identifiable pitch by a few cents.
	if p.armed && !p.stablePitch() && p.pollTuner() && math.Abs(r.Cents) <= 10 && p.tailWindows < maxTailWindows {
		p.tailWindows++
	} else {
		p.tailWindows = 0
		p.armed = p.autoStep && p.stablePitch() && p.pollTuner()
	}
	// Reopen only a sustained miss near this string. A different open
	// string or an isolated bad reading must not undo the check mark.
	offset := math.Abs(displayCents(r.Cents))
	if n != 0 && p.tuningSet() == p.set && p.confirmed&(1<<(n-1)) != 0 && offset >= 5 && offset < guideCents {
		if p.driftSince.IsZero() {
			p.driftSince = r.At
		} else if r.At.Sub(p.driftSince) >= stableDuration {
			p.confirmed &^= 1 << (n - 1)
			p.recheck = n
		}
	} else {
		p.driftSince = time.Time{}
	}
	if n != 0 && p.stablePitch() {
		if p.recheck == n {
			p.recheck = 0
		}
		// The D2 shortcut can retune string six away from the selected set.
		if p.tuningSet() == p.set {
			p.confirmed |= 1 << (n - 1)
		} else {
			p.confirmed &^= 1 << (n - 1)
		}
	}
}

func (d tunerDisplay) stablePitch() bool {
	return !d.inRangeSince.IsZero() && d.seen.Sub(d.inRangeSince) >= stableDuration
}

func (p panel) displayedPitch() tuner.Pitch {
	now := p.tunerNow()
	if !p.recentReading(p.history[0], now) {
		return tuner.Pitch{}
	}
	r := p.history[0]
	if p.recentReading(p.history[2], now) {
		// Sort the view's copy, leaving the measurement order intact.
		slices.SortFunc(p.history[:], func(a, b tuner.Reading) int { return cmp.Compare(a.Cents, b.Cents) })
		r = p.history[1]
	}
	r.Cents = displayCents(r.Cents)
	return r.Pitch
}

func displayCents(c float64) float64 {
	rounded := math.Round(c*10) / 10
	if rounded == 0 {
		return 0 // avoid displaying -0.0
	}
	return rounded
}

func (p panel) inputStatus() (string, string) {
	if r := p.history[0]; p.recentReading(r, p.tunerNow()) {
		switch r.Level {
		case tuner.Silent:
			return "No signal", "Check input · Play one string"
		case tuner.Weak:
			return "Signal too low", "Pluck one string more firmly"
		case tuner.Present:
			return "No clear pitch", "Mute other strings · Play one string"
		}
	}
	return "Waiting for input", "Play one string at a time"
}

func (p panel) stringRow(n, w int) string {
	if p.target == dropD {
		return "[6:D2] only · 1–6 " + tunings[p.set].name
	}
	set := tunings[p.set]
	var notes []string
	for i := 6; i >= 1; i-- {
		note := fmt.Sprintf("%d:%s", i, tuner.NoteName(set.strings[i-1]))
		if i == n {
			note = "[" + note + "]"
		}
		if p.target != chromatic && w >= 43 && p.confirmed&(1<<(i-1)) != 0 {
			note += "✓"
		}
		notes = append(notes, note)
	}
	row := strings.Join(notes, " ")
	if p.target == chromatic {
		if ansi.StringWidth(row)+5 > w {
			return "1–6 Lock · " + set.name
		}
		return "Keys " + row
	}
	if ansi.StringWidth(row) > w {
		// All six half-down names include accidentals.
		row = strings.Replace(row, " [", "[", 1)
		row = strings.Replace(row, "] ", "]", 1)
	}
	return row
}

func (p panel) tunerTarget(pitch tuner.Pitch, w int) (string, int) {
	set := tunings[p.tuningSet()]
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
		if p.autoStep {
			mode = "Step"
		}
		if p.target == guide {
			mode = "Guide"
		}
		label = set.name + " " + mode
		progress := ""
		if p.tuningSet() == p.set {
			progress = fmt.Sprintf(" %d/6", bits.OnesCount8(p.confirmed))
		}
		if n != 0 {
			midi := set.strings[n-1]
			label += fmt.Sprintf("  S%d  %s", n, tuner.NoteName(midi))
			hz := fmt.Sprintf("  %.2f Hz", float64(p.tunerA4)*math.Exp2(float64(midi-69)/12))
			if ansi.StringWidth("Target  "+label+hz+progress) <= w {
				label += hz
			}
		}
		label += progress
	}
	return label, n
}

// The most recent meter interval may be quiet even with a held peak.
func (p panel) tunerClipHint(w int) string {
	v := p.levelWarning()
	clip := v.advice
	switch v.channel {
	case "PRE":
		clip = "PRE " + v.when + ": interface gain ↓"
	case "POST":
		clip = strings.Replace(clip, "POST:", "POST "+v.when+":", 1)
	}
	if clip != "" && w < 52 {
		clip += "  r Clear"
	}
	return clip
}

func (p panel) tunerHeader(w int, state string) (string, bool) {
	title := fmt.Sprintf("TUNER / DRY  A4=%d Hz", p.tunerA4)
	if notice := p.tunerRecordingNotice(); notice != "" {
		title += " · " + notice
		if ansi.StringWidth(title+" "+state) > w {
			// Drop decoration first. Even the longest partial failure
			// fits beside the reference and mute state at 38 columns.
			state = "Live"
			if p.muted {
				state = "Muted"
			}
			title = fmt.Sprintf("TUNER / DRY A4=%d %s", p.tunerA4, notice)
			if ansi.StringWidth(title+" "+state) > w {
				title = strings.TrimPrefix(title, "TUNER / ")
			}
		}
		if p.canHelp() && ansi.StringWidth(title+"  ? Details "+state) <= w {
			title += "  ? Details"
		}
	}
	listening := p.muted && ansi.StringWidth(title+" · Listening "+state) <= w
	if listening {
		title += " · Listening"
	}
	gap := w - ansi.StringWidth(title) - ansi.StringWidth(state)
	return "\x1b[1m" + title + "\x1b[0m" + strings.Repeat(" ", max(0, gap)) + state, listening
}

func (p panel) tunerLines(w int, state string) []string {
	center := func(s string) string {
		return strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s
	}
	header, showListening := p.tunerHeader(w, state)
	pitch := p.displayedPitch()
	label, n := p.tunerTarget(pitch, w)
	lines := []string{
		header,
		center("\x1b[36mTarget  " + label + "\x1b[0m"),
	}
	if p.height >= 14 {
		lines = append(lines, center(p.stringRow(n, w)), section("PITCH", w))
	}

	measured := pitch.Note
	var value, hint string
	stable := false
	if pitch.Hz == 0 {
		value, hint = p.inputStatus()
		if p.muted && !showListening {
			value += " · Listening"
		}
	} else {
		value = fmt.Sprintf("Input \x1b[1m%s\x1b[0m  %.2f Hz", pitch.Note, pitch.Hz)
		if p.target == guide && n == 0 {
			hint = "Select a string (1–6)"
			pitch = tuner.Pitch{}
		} else {
			value += fmt.Sprintf("  %+.1f cents", pitch.Cents)
			stable = p.stablePitch() && math.Abs(pitch.Cents) <= inTuneCents
			switch {
			case stable:
				hint = "\x1b[1;32mOK  In tune\x1b[0m"
			case p.target == chromatic && math.Abs(pitch.Cents) >= 48:
				hint = "Between notes · 1–6 Lock"
				pitch = tuner.Pitch{}
			default:
				hint = tunerHint(pitch.Cents)
			}
		}
	}
	if p.largeTuner() {
		lines = append(lines, p.tunerReadout(w, n, measured, pitch, stable)...)
	}
	scale := 50
	if pitch.Hz > 0 && math.Abs(pitch.Cents) <= 10 {
		scale = 10
		if p.height < 12 {
			hint += " ±10"
		}
	}
	if p.recheck != 0 && p.recheck == n && pitch.Hz > 0 && math.Abs(pitch.Cents) < guideCents {
		hint = "Recheck · " + hint
	}
	lines = append(lines, center(value))
	if p.height >= 12 {
		gap := strings.Repeat(" ", (w-5)/2-2)
		lines = append(lines, center(fmt.Sprintf("-%d%s0%s+%d", scale, gap, gap, scale)))
	}
	clip := p.tunerClipHint(w)
	gauge := tunerGauge(pitch, w, scale, stable)
	if p.interrupted() {
		if ansi.StringWidth(p.muteReason+" · "+hint) <= w {
			hint = p.muteReason + " · " + hint
		} else {
			hint = "Muted · " + p.muteReason
		}
	}
	lines = append(lines, center(gauge), center(hint))
	if clip != "" {
		lines = append(lines, center(clip))
	} else if p.height >= 11 {
		lines = append(lines, section("LEVELS", w))
	}
	keys := p.muteKey()
	if p.muted && w >= 56 {
		keys += " dry"
	}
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
	lock := "Lock"
	if p.target == dropD {
		lock = tunings[p.set].name
	}
	f6 := "F6 Guide"
	if p.target == guide {
		f6 = "F6 Next"
	}
	shortcuts := "F7− F8+ F9=440 Hz d S6 D2 only t Back"
	if ansi.StringWidth(shortcuts) > w {
		shortcuts = "F7− F8+ F9=440 Hz d S6 D2 t Back"
	}
	if b := p.browser; b != nil && b.session.Return != nil {
		preview := "Preview y Keep / n Revert after t"
		if len(lines)+2 == p.height {
			preview = "F6 1–6 · y Keep / n Revert after t"
		}
		lines = append(lines, preview)
	}
	beforeShortcuts := len(lines)
	if len(lines)+2 == p.height {
		compact := f6 + " 0 Auto 1–6 F7–F9 t Back"
		if p.target == dropD {
			compact = "F6 0 Auto 1–6 " + lock + " F7–F9 t Back"
		}
		lines = append(lines, center(compact))
	} else if len(lines)+3 <= p.height {
		targets := f6 + " 0 Chromatic 1–6 " + lock
		next := p.nextUnchecked()
		action := "Backspace Reset"
		if next == p.target && next != 0 {
			action = fmt.Sprintf("Last S%d", next)
		} else if next != 0 {
			action = fmt.Sprintf("Tab S%d", next)
		}
		if ansi.StringWidth(targets+" "+action) <= w {
			targets += " " + action
		} else if p.target != dropD {
			targets = "F6 0 Chromatic 1–6 " + action
		}
		if ansi.StringWidth(targets+"  a Auto step") <= w {
			targets += "  a Auto step"
		}
		lines = append(lines, center(targets), center(shortcuts))
	}
	settings := "z Silent " + p.silentLabel() + "  l Layout  s Save"
	if p.tunerNotice != "" && p.tunerNow().Before(p.tunerNoticeUntil) {
		if len(lines)+1 < p.height {
			lines = append(lines, center(p.tunerNotice))
		} else if len(lines) > beforeShortcuts {
			lines[len(lines)-1] = center(p.tunerNotice)
		} else {
			// Keep clip warnings, meters and preview instructions on a short screen.
			lines[1] = center(p.tunerNotice)
		}
	} else if len(lines)+1 < p.height {
		lines = append(lines, center(settings))
	} else if ansi.StringWidth(keys+"  "+settings) <= w {
		keys += "  " + settings
	}
	return append(lines, center(keys))
}

func tunerDirection(cents float64) string {
	switch {
	case math.Abs(cents) >= guideCents:
		return "?"
	case math.Abs(cents) <= inTuneCents:
		return "·"
	case cents < 0:
		return "↑"
	default:
		return "↓"
	}
}

func tunerHint(cents float64) string {
	if math.Abs(cents) > inTuneCents && math.Abs(cents) <= 4 {
		return "Fine tune " + tunerDirection(cents)
	}
	switch tunerDirection(cents) {
	case "?":
		return "\x1b[1;33mCheck string and target note\x1b[0m"
	case "·":
		return "In range · Hold steady"
	case "↑":
		return "\x1b[1;33mFlat  →  Tune up\x1b[0m"
	default:
		return "\x1b[1;33mTune down  ←  Sharp\x1b[0m"
	}
}

func tunerGauge(pitch tuner.Pitch, w, scale int, stable bool) string {
	half := max(0, (w-5)/2)
	bar := []rune(strings.Repeat("─", 2*half+1))
	bar[half] = '│'
	if pitch.Hz > 0 {
		pos := int(math.Round(pitch.Cents * float64(half) / float64(scale)))
		color := "\x1b[1;33m"
		marker := "●"
		switch {
		case stable:
			color, marker, pos = "\x1b[1;32m", "◆", 0
		case math.Abs(pitch.Cents) <= inTuneCents:
			color, pos = "\x1b[1;36m", 0
		case pitch.Cents < -50:
			marker = "<"
		case pitch.Cents > 50:
			marker = ">"
		}
		i := half + max(-half, min(half, pos))
		return "− " + string(bar[:i]) + color + marker + "\x1b[0m" + string(bar[i+1:]) + " +"
	}
	return "− " + string(bar) + " +"
}
