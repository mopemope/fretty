// Package tui provides the keyboard controls for a single amp session.
package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/recording"
	"github.com/mopemope/fretty.go/internal/tuner"
)

type panel struct {
	recorder   Recorder
	take       recording.Status
	browser    *browser
	comparison *Comparison
	editor
	tunerDisplay

	bpm                      int
	clicking                 bool
	otherInput, otherOutput  int
	memoryB                  bool
	latest                   func() tuner.Reading
	generation               uint64
	tunerNow                 func() time.Time
	tunerA4                  int
	controls                 *dsp.Controls
	demoTick                 func()
	hasEffects               bool
	name                     string
	current, held            dsp.Peaks
	heldOutputWithEffects    bool
	meterModeChanged         bool
	width, height            int
	input, output            int
	outputSelected           bool
	muted, quitting, blurred bool
}

func newPanel(controls *dsp.Controls, name string, preset config.Preset) panel {
	controls.SetMuted(true)
	return panelFor(controls, name, preset, true)
}

func panelFor(controls *dsp.Controls, name string, preset config.Preset, muted bool) panel {
	// The audio thread already has these gains before the device starts.
	if preset.Name != "" {
		name = preset.Name + " / " + name
	}
	if controls.OversampleDelay() > 0 {
		name = "NAM 2x / " + name
	}
	// Preset names, file names and model metadata are external terminal text.
	name = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, name)
	return panel{
		tunerNow: time.Now, tunerA4: tuner.DefaultA4,
		editor: editor{rig: preset.Rig}, bpm: 120, controls: controls, hasEffects: preset.HasEffects(), name: name, muted: muted,
		input: preset.InputDB, output: preset.OutputDB,
		otherInput: preset.InputDB, otherOutput: preset.OutputDB,
	}
}

func Run(ctx context.Context, in io.Reader, out io.Writer, controls *dsp.Controls, name string, preset config.Preset, latest func() tuner.Reading, session *library.Session, comparison *Comparison, rec Recorder) error {
	model := newPanel(controls, name, preset)
	model.latest = latest
	if session == nil && comparison == nil {
		model.recorder = rec
	}
	model.comparison = comparison
	model.outputSelected = comparison != nil
	if session != nil {
		session.EnableBackup()
		model.attachLibrary(session, preset)
		model.browser.consumeRestartNotice()
	}
	ctx, cancel := context.WithCancel(ctx)
	p := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithoutSignalHandler(),
		tea.WithWindowSize(80, 24)) // Fallback for non-TTY tests. A terminal supplies its own size.
	if session != nil && session.MIDIDevice != "" {
		stop := startMIDI(ctx, session.MIDIDevice, p.Send)
		defer stop()
	}
	defer cancel()
	final, err := p.Run()
	if last, ok := final.(panel); ok {
		last.browser.interruptSwitch()
		last.mute(true)
	} else {
		controls.SetMuted(true)
	}
	return err
}

type meterTick struct{}

func (p panel) Init() tea.Cmd {
	if p.browser != nil {
		p.browser.session.EnableAsyncSelection()
	}
	return nextMeterTick()
}

func nextMeterTick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return meterTick{} })
}

func (p panel) small() bool { return p.width < 38 || p.height < 10 }

func (p *panel) mute(on bool) {
	if on {
		p.stopRecording()
		p.clicking = false
		if b := p.browser; b != nil && b.poll != nil {
			b.pending.fade.Mono.SetMuted(true)
		}
	}
	p.muted = on
	p.controls.SetMuted(on)
}

func (p panel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if p.quitting {
		return p, nil
	}
	switch msg := msg.(type) {
	case midiEvent:
		return p.midi(msg)
	case rescanResult:
		p.browser.finishRescan(msg)
		return p, nil
	case libraryResult:
		return p.finishLibrary(msg)
	case meterTick:
		p.refreshRecording()
		if b := p.browser; b != nil && b.visible && !b.busy && b.exitAction == "" && (b.showList() || b.prompt == "Filter") {
			if err := b.session.SelectionError(); err != nil {
				b.saveReturnPrompt = b.prompt
				b.prompt, b.status = "SelectionSaveError", err.Error()
			}
		}
		if b := p.browser; b != nil && b.poll != nil {
			if done, applied := b.poll(); done {
				result := b.pending
				b.poll = nil
				b.pending = libraryResult{}
				if applied {
					p = p.adopt(result)
				} else if b.interrupted {
					p.mute(true)
					return p.finishCanceledFade()
				} else {
					return p.restart(result)
				}
			}
		}
		if p.demoTick != nil {
			p.demoTick()
		}
		if p.tuning() {
			p.updatePitch(p.latest())
		}
		p.current = p.controls.TakePeaks()
		p.held.Input = max(p.held.Input, p.current.Input)
		// Keep the hint with the peak, even after a bypass or tuner switch.
		if p.current.Output > p.held.Output {
			p.held.Output = p.current.Output
			// A peak spanning a mode change has no per-sample mode tag.
			p.heldOutputWithEffects = !p.meterModeChanged && p.hasEffects &&
				!p.tuning() && !p.controls.Bypassed() && p.comparison == nil
		}
		p.meterModeChanged = false
		return p, nextMeterTick()
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		if p.small() {
			p.browser.interruptSwitch()
			p.editNotice = ""
			p.mute(true)
		}
	case tea.FocusMsg:
		p.blurred = false
	case tea.BlurMsg:
		p.browser.interruptSwitch()
		p.blurred = true
		p.mute(true)
	case tea.KeyPressMsg:
		key := msg.Keystroke()
		if (p.small() || p.blurred) && key != "q" && key != "esc" && key != "ctrl+c" {
			return p, nil
		}
		if b := p.browser; b != nil && !b.switching {
			b.notice, b.restartLabel = "", ""
		}
		if p.comparison != nil {
			switch key {
			case "c":
				if !msg.IsRepeat {
					p.comparison.Second.Store(!p.comparison.Second.Load())
				}
				return p, nil
			case "u":
				if p.muted && !msg.IsRepeat {
					// A gain ramp interrupted by mute must not leak into the new take.
					p.controls.SetGains(0, p.output)
					p.comparison.Generation.Add(1)
				}
			case "q", "ctrl+c", "esc", "m", "r", "left", "right", "0":
			default:
				return p, nil
			}
		}
		if p.tuning() {
			switch key {
			case "0", "1", "2", "3", "4", "5", "6":
				p.selectTarget(int(key[0] - '0'))
				return p, nil
			case "d":
				p.selectTarget(dropD)
				return p, nil
			case "f7", "f8", "f9":
				if !msg.IsRepeat {
					p.adjustReference(key)
				}
				return p, nil
			case "f6":
				if !msg.IsRepeat {
					p.selectTarget(guide)
				}
				return p, nil
			case "q", "ctrl+c", "esc", "r", "t", "m", "u":
				// Shared transport and safety controls below.
			default:
				return p, nil
			}
		} else {
			if p.browser != nil && key != "ctrl+c" {
				if key == "m" && p.browser.visible && (!p.muted || p.browser.midiTarget != nil) {
					p.browser.interruptSwitch()
					p.mute(true)
					return p, nil
				}
				if p.browser.visible || key == "i" || key == "g" || p.browser.session.Return != nil && (key == "y" || key == "n") {
					return p.libraryKey(msg)
				}
			}
			if p.rig != nil && key == "e" && !msg.IsRepeat && p.page == 0 {
				p.stopRecording()
			}
			if p.rig != nil && p.editKey(key, msg.IsRepeat, p.controls) {
				return p, nil
			}
		}
		switch key {
		case "q", "ctrl+c", "esc":
			p.mute(true)
			p.quitting = true
			return p, tea.Quit
		case "r":
			p.controls.TakePeaks()
			p.current, p.held = dsp.Peaks{}, dsp.Peaks{}
			p.heldOutputWithEffects, p.meterModeChanged = false, false
		case "t":
			if p.latest != nil && !msg.IsRepeat {
				p.stopRecording()
				p.toggleTuner()
			}
		case "v":
			if !msg.IsRepeat {
				p.toggleRecording()
			}
		case "k", "[", "]":
			if p.latest != nil {
				switch key {
				case "k":
					if msg.IsRepeat || p.muted {
						return p, nil
					}
					p.clicking = !p.clicking
				case "[":
					p.bpm = max(dsp.MinBPM, p.bpm-1)
				case "]":
					p.bpm = min(dsp.MaxBPM, p.bpm+1)
				}
				if p.clicking {
					p.controls.SetMetronome(p.bpm)
				} else {
					p.controls.SetMetronome(0)
				}
			}
		case "a":
			if p.hasEffects && !msg.IsRepeat {
				p.swapMemory()
			}
		case "b":
			if p.hasEffects && !msg.IsRepeat {
				p.controls.SetBypass(!p.controls.Bypassed())
				p.meterModeChanged = true
			}
		case "m":
			p.mute(true)
		case "u":
			if !msg.IsRepeat {
				p.mute(false)
			}
		case "tab", "shift+tab":
			p.outputSelected = !p.outputSelected
		case "up":
			p.outputSelected = false
		case "down":
			p.outputSelected = true
		case "left", "right", "0":
			// A held chromatic-mode key can repeat after leaving the tuner.
			if key == "0" && msg.IsRepeat {
				return p, nil
			}
			gain := &p.input
			if p.outputSelected {
				gain = &p.output
			}
			switch key {
			case "left":
				*gain = max(dsp.MinGainDB, *gain-1)
			case "right":
				*gain = min(dsp.MaxGainDB, *gain+1)
			case "0":
				*gain = 0
			}
			if p.demoTick != nil {
				// The silent demo processes only one sample per meter tick.
				p.controls.SetGains(p.input, p.output)
			} else {
				p.controls.SetGainTarget(p.input, p.output)
			}
		}
	}
	return p, nil
}

func (p *panel) swapMemory() {
	p.input, p.otherInput = p.otherInput, p.input
	p.output, p.otherOutput = p.otherOutput, p.output
	p.memoryB = !p.memoryB
	p.controls.SetGainTarget(p.input, p.output)
}

func gainRow(label string, db int, selected bool, width int) string {
	// Place unity at the same position on both scales.
	n := width - 22
	pos := (db - dsp.MinGainDB) * (n - 1) / (dsp.MaxGainDB - dsp.MinGainDB)
	bar := strings.Repeat("━", pos) + "●" + strings.Repeat("─", n-1-pos)
	row := fmt.Sprintf("  %-6s  %s  %+3d dB", label, bar, db)
	if selected {
		return "\x1b[1;36m›" + row[1:] + "\x1b[0m"
	}
	return row
}

func (p panel) contentWidth() int {
	if b := p.browser; b != nil && b.visible && b.showList() && p.width-2 >= minPaneWidth && !p.tuning() && p.comparison == nil {
		return min(139, p.width-2)
	}
	return max(0, min(68, p.width-2))
}

func (p panel) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.ReportFocus = true
	if p.recorder != nil || p.latest != nil || p.hasEffects || p.comparison != nil {
		v.KeyboardEnhancements.ReportEventTypes = true
		v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	}
	if p.height <= 0 || p.width <= 0 {
		return v
	}
	if p.small() {
		v.SetContent(ansi.Truncate("Muted • Resize to 38×10  q Quit", max(0, p.width), ""))
		return v
	}
	w := p.contentWidth()
	state := "\x1b[1;32m●  Live\x1b[0m"
	if p.demoTick != nil {
		state = "\x1b[1;32m●  DEMO\x1b[0m"
	}
	if p.muted {
		state = "\x1b[1;33m■  Muted\x1b[0m"
	}
	if p.tuning() {
		lines := p.tunerLines(w, state)
		p.recordingNotice(lines, w)
		v.SetContent(p.layout(lines))
		return v
	}
	v.SetContent(p.layout(p.ampLines(w, state)))
	return v
}

func (p panel) muteKey() string {
	if p.muted {
		return "m Mute u Unmute"
	}
	return "m Mute"
}

func (p panel) ampLines(w int, state string) []string {
	if b := p.browser; b != nil && b.visible && b.switching && !p.quitting {
		return p.switchLines(w)
	}
	header := "\x1b[1mFRETTY\x1b[0m"
	rule := "\x1b[2m" + strings.Repeat("─", w) + "\x1b[0m"
	upper, lower := rule, rule
	if p.latest != nil {
		upper = "[t] Tuner"
	}
	if p.hasEffects {
		mode := "\x1b[1;36mNAM\x1b[0m"
		if p.rig != nil {
			mode = "RIG"
		}
		if p.controls.Bypassed() {
			mode = "\x1b[1;33mBYPASS\x1b[0m"
		}
		header += "  " + mode + "  [b] Switch"
	}
	label := "MODEL   "
	if p.hasEffects {
		label = "GAIN A  MODEL "
		if p.memoryB {
			label = "GAIN B  MODEL "
		}
		lower = "[a] Gain A/B"
	}
	if p.latest != nil {
		status := "OFF"
		if p.clicking {
			status = "ON"
		}
		lower = fmt.Sprintf("[k] %s %3d BPM [ ]", status, p.bpm)
		if p.hasEffects {
			lower += "  [a] Gain A/B"
		}
	}
	lines := []string{
		header + strings.Repeat(" ", max(0, w-ansi.StringWidth(header)-ansi.StringWidth(state))) + state,
		label + ansi.Truncate(p.name, w-len(label), "…"),
		upper,
		gainRow("INPUT", p.input, !p.outputSelected, w),
		meterRow("PRE", p.current.Input, p.held.Input, w),
		gainRow("OUTPUT", p.output, p.outputSelected, w),
		meterRow("POST", p.current.Output, p.held.Output, w),
		lower,
		"↑↓ / Tab Select   ←→ 1 dB   0 Reset",
		p.muteKey() + " r Clear peaks q Quit",
	}
	if p.rig != nil {
		lines[2] = "[t] Tuner  [e] Edit Rig"
		if p.page != 0 {
			p.renderEdit(lines, w, p.controls)
		}
	}
	if p.browser != nil {
		if p.browser.visible {
			lines = p.browser.lines(w, p.height, p.muted)
			b := p.browser
			if b.showList() && !b.busy {
				hint := "  ? Keys"
				if len(b.ids) > 0 {
					hint = "  a Info" + hint
					if ansi.StringWidth(lines[0]+hint) > w {
						hint = " a Info ?"
					}
				}
				if ansi.StringWidth(lines[0]+hint) > w {
					hint = " ?"
				}
				for _, extra := range []string{"  F2 Paths  F5 Rescan", "  F2 Paths F5 Scan", "  F2 Paths"} {
					if ansi.StringWidth(lines[0]+hint+extra) <= w {
						hint += extra
						break
					}
				}
				lines[0] += hint
			}
		} else if p.browser.session.Return != nil {
			lines[2] = "Preview   y Keep / n Revert"
			if p.browser.status != "" {
				lines[7] = ansi.Truncate(fmt.Sprintf("%q", p.browser.status), w, "…")
			}
		} else if p.page == 0 {
			lines[2] = "[t] Tune  [e] Rig  [i] Library"
			if !p.muted && p.browser.session.Evaluate != nil {
				lines[2] = "[t]Tune [e]Rig [i]Library [g]Live"
			}
		}
	}
	if b := p.browser; b != nil && b.notice != "" {
		if b.visible {
			// Use the tab row for a transient result. Leave the selected
			// file, draft and the full preparation error in their own rows.
			lines[1] = b.notice
		} else {
			lines[7] = b.notice
			if b.restartLabel != "" {
				lines[1] = ansi.Truncate(b.restartLabel, w, "…")
			}
		}
	}
	if p.comparison != nil {
		lines = p.comparisonLines(w, state)
	}
	if p.page == 0 {
		p.recordingLines(lines, w)
	} else {
		p.recordingNotice(lines, w)
	}
	if p.browser != nil && p.browser.visible {
		return lines
	}
	if hint := p.clipHint(); hint != "" {
		switch {
		case p.height > len(lines):
			lines = append(lines, hint)
		case ansi.StringWidth(lines[8]+"  "+hint) <= w:
			lines[8] += "  " + hint
		case p.page == 0 && p.take.Path != "" && p.take.Err == nil:
			// Keep the save location and the clip warning on a ten-row screen.
			label := "Saved [v]"
			if p.take.Frames == recording.MaxFrames {
				label = "10m max " + label
			}
			lines[0] = label + "  " + state
			lines[2] = lines[8]
			lines[8] = "↑↓ ←→ 0  " + hint
		case p.comparison != nil:
			lines[8] = p.muteKey() + " " + hint
		case p.page == 1 || p.page == 3:
			lines[8] = "j/l ↑↓ ←→  " + hint
		case p.page != 0:
			lines[8] = "↑↓ ←→  " + hint
		default:
			lines[8] = "↑↓ ←→ 0  " + hint
		}
	}
	return lines
}

func (p panel) layout(lines []string) string {
	w := p.contentWidth()
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w, "…")
	}
	pad := strings.Repeat(" ", max(0, (p.width-w)/2))
	return strings.Repeat("\n", max(0, min(3, (p.height-len(lines))/2))) + pad + strings.Join(lines, "\n"+pad)
}

func (p panel) tuning() bool { return p.generation%2 != 0 }
