package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

// A is the last load/save. B owns the edits. Only the comparison screen
// accepts keys while the audible settings can differ from the editor.
type toneCompare struct {
	edited              ampState
	history             ampHistory
	presets             fxPresetState
	changes             saveChanges
	top                 int
	onA, loading, leave bool
	// With different assets this is an unopened, muted B, never the old stream.
	back   *AmpRestart
	cancel context.CancelFunc
	levels []string
}

type toneReady struct {
	owner *toneCompare
	a, b  AmpRestart
	err   error
}

func (p panel) canCompareTone() bool {
	return p.baseline != nil && p.page == 0 && p.canSaveRig() && p.rigSlots == nil && p.browser == nil
}

func (p panel) startTone() (tea.Model, tea.Cmd) {
	p.refreshRecording()
	switch {
	case p.take.Busy():
		p.saveNotice = recordingBlocked
	case p.controls.Bypassed():
		p.saveNotice = p.display.bound("b") + " Resume effects before Tone A/B"
	case !p.ampUnsaved():
		p.saveNotice = "Tone A/B · No edits to compare"
	default:
		if p.chainChanged {
			return p.guardPractice("Restart for Tone A/B", panel.beginTone)
		}
		return p.beginTone()
	}
	return p, nil
}

func (p panel) beginTone() (tea.Model, tea.Cmd) {
	p.tone = &toneCompare{edited: p.ampState(), history: p.edits, presets: p.fxPresetState, changes: p.saveChanges()}
	if di := p.diLoop(); di != nil {
		p.muteFor("DI A/B")
		return p.prepareDI(di)
	}
	return p.switchTone(false)
}

func (p *panel) cancelToneLoad() {
	if p.tone != nil && p.tone.loading {
		if p.tone.cancel != nil {
			p.tone.cancel()
		}
		p.tone = nil
		p.saveNotice = "Tone A/B canceled"
	}
}

func (p panel) toneKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	t := p.tone
	key := msg.Keystroke()
	if key == "ctrl+c" {
		return p.quitAmp()
	}
	if key == "m" {
		p.muteFor("Manual")
	}
	if t.loading {
		if key == "esc" || key == "q" {
			p.cancelToneLoad()
		}
		return p, nil
	}
	switch key {
	case "up", "down", "pgup", "pgdown":
		_, t.top = p.tonePage(p.contentWidth(), key)
	case "r":
		p.clearPeaks()
	case "u":
		if !msg.IsRepeat {
			p.saveNotice = ""
			p.mute(false)
		}
	case "z", "esc", "q":
		if !msg.IsRepeat && !p.blurred && !p.small() {
			if di := p.diLoop(); di != nil {
				if key == "z" {
					t.onA = !t.onA
					di.Preview.Load().Second.Store(!t.onA)
				} else {
					p.muteFor("DI edit")
					di.Preview.Store(nil)
					p.tone = nil
				}
				p.clearPeaks()
				return p, nil
			}
			return p.switchTone(key != "z")
		}
	}
	return p, nil
}

func (p panel) switchTone(leave bool) (tea.Model, tea.Cmd) {
	t := p.tone
	p.muteFor("Tone A/B")
	p.saveNotice = ""
	if leave && !t.onA {
		p.tone = nil
		return p, nil
	}
	if t.back != nil {
		next := *t.back
		return p.restartTone(next, nil, leave)
	}
	if p.chainChanged {
		return p.prepareTone()
	}

	// Same assets: publish validated settings while muted. Never add a
	// history entry, move the saved baseline or change the gain memories.
	state := t.edited
	if !t.onA {
		b := p.baseline
		state.input, state.output, state.edit = b.input, b.output, b.edit
	}
	if p.demoTick == nil && state.edit != p.controls.Settings() {
		if err := p.controls.UpdateEffects(state.edit); err != nil {
			p.failureNotice("Tone switch failed · unchanged")
			return p, nil
		}
	}
	p.controls.SetGains(state.input, state.output)
	p.clearPeaks()
	t.onA = !t.onA
	if leave {
		p.tone = nil
	}
	return p, nil
}

func (p panel) savedTone() config.Preset {
	b := p.baseline
	saved := library.Clone(config.Preset{Name: "Tone A", Rig: b.rig, InputDB: b.input, OutputDB: b.output, GainMemory: b.memory})
	library.ApplyRigSettings(saved.Rig, b.edit)
	return saved
}

// Prepare both sides before leaving B. Missing or changed files must
// never strand the user in A with no way to recover unsaved edits.
func (p panel) prepareTone() (tea.Model, tea.Cmd) {
	saved := p.savedTone()
	edited := p.ampSnapshot()
	restart := p.amp.RestartNAM
	if p.rig == nil {
		if restart == nil {
			p.saveNotice = "Tone A/B unavailable"
			return p, nil
		}
		edited = p.rigSource
		edited.ModelFile = p.amp.ModelFile
		edited.InputDB, edited.OutputDB, edited.GainMemory = p.input, p.output, p.savedGainMemory()
	}
	p.tone.loading = true
	result := toneReady{owner: p.tone, b: AmpRestart{Preset: edited, Audition: p.amp.Audition}}
	return p, func() tea.Msg {
		a, err := library.Prepare(saved)
		if err != nil {
			result.err = err
			return result
		}
		result.a.Preset, result.a.Mono = a.Preset, a.Mono
		if edited.Rig != nil {
			ready, err := library.Prepare(edited)
			if err != nil {
				result.err = err
				return result
			}
			result.b.Preset, result.b.Mono = ready.Preset, ready.Mono
		} else {
			result.b.Mono, result.err = restart()
			if result.err == nil {
				result.b.Mono.SetGains(edited.InputDB, edited.OutputDB)
			}
		}
		return result
	}
}

func (p panel) finishTone(msg toneReady) (tea.Model, tea.Cmd) {
	if p.tone == nil || msg.owner != p.tone || !p.tone.loading {
		return p, nil
	}
	p.tone.loading = false
	if msg.err != nil {
		p.failureNotice("Load failed · B edits kept")
		return p, nil
	}
	return p.restartTone(msg.a, &msg.b, false)
}

func (p panel) restartTone(next AmpRestart, back *AmpRestart, leave bool) (tea.Model, tea.Cmd) {
	port := p.amp
	next.PreviousRig = p.rigSource
	next.PreviousRig.GainMemory = p.savedGainMemory()
	next.PreviousAI = port.AI
	after := *p.tone
	after.back, after.onA, after.leave = back, back != nil, leave
	port.toneNext, port.toneRollback = &after, p.tone
	port.resume, port.rollback = p.baseline, p.baseline
	port.Next = &next
	p.quitting = true
	return p, tea.Quit
}

func (p panel) toneLevels(w int) []string {
	if w >= 54 && p.height >= 14 {
		return p.tone.levels
	}
	return nil
}

func (p panel) tonePage(w int, key string) ([]string, int) {
	t := p.tone
	return t.changes.page(w, p.height-8-len(p.toneLevels(w)), t.top, key)
}

func (p panel) toneLines(w int, state string) []string {
	t := p.tone
	title := "Tone B · Edited"
	if t.onA {
		title = "Tone A · Loaded"
	}
	header := accent.Render(title) + "  " + state
	if t.loading {
		return []string{header, "Preparing A and B…", "Esc Cancel"}
	}
	in, out := p.controls.GainTargets()
	lines := []string{header, fmt.Sprintf("INPUT %+d dB   OUTPUT %+d dB", in, out),
		p.meterRow("PRE", p.current.Input, p.held.Input, w),
		p.meterRow("POST", p.current.Output, p.held.Output, w)}
	page, _ := p.tonePage(w, "")
	if di := p.diLoop(); di != nil {
		lines[1] = di.Preview.Load().label
		lines = append(lines, p.toneLevels(w)...)
	} else if w >= 54 && p.height-len(page)-7 >= 6 {
		// Render the selected side without moving the editor focus.
		p.stageMix = stageMixFocus{}
		p.input, p.output = in, out
		if p.demoTick != nil && t.onA {
			d := p.baseline.demo
			p.demoIndex, p.demoCab, p.demoNoAmp = d.index, d.cab, d.noAmp
			p.demoPedals, p.demoPre, p.demoStages = d.pedals, d.pre, d.stages
		}
		lines = append(lines, p.signalRack(w, 6)...)
	}
	lines = append(lines, page...)
	hint := "A Loaded → [B Edited] · Unsaved"
	if t.onA {
		hint = "[A Loaded] → B Edited · Unsaved"
	}
	if p.interrupted() {
		hint = p.muteReason
	}
	if p.saveNotice != "" {
		hint = p.saveNotice
	}
	if clip := p.warningLine(); clip != "" {
		hint = clip
	}
	return append(lines, hint, "z Switch  Esc Back to edits", "m Mute  u Unmute  r Clear peaks")
}
