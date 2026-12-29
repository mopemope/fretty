package tui

import (
	"context"
	"fmt"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/practice"
)

type practiceTakes struct {
	timing                   *takeTiming
	audio                    *practice.Takes
	plan                     *practice.Plan
	index                    int
	playing, discard, saving bool
	saved                    [practice.TakeCount]string
}

type practiceSaver interface {
	SavePractice(context.Context, [2][]float32, ...string) (string, error)
}

type practiceSaved struct {
	owner *practiceTakes
	index int
	path  string
	err   error
}

func (p *panel) practiceSaved(msg practiceSaved) {
	if p.practice == nil || p.practice.takes != msg.owner {
		return
	}
	v := msg.owner
	v.saving = false
	if msg.err != nil {
		p.practice.hint = "Save failed · check recordings folder"
		return
	}
	v.saved[msg.index] = filepath.Base(msg.path)
	p.practice.hint = "Saved · fretty recording list"
}

func (p *panel) finishTakePlayback() {
	if !p.practicing() || p.muted {
		return
	}
	m := p.practice
	v := m.takes
	if v != nil && (v.audio.Count() == practice.TakeCount && !v.playing || v.playing && !m.player.Status().Playing) {
		p.muteFor("Practice finished")
	}
}

func (p panel) practiceTakeKey(key string, repeat bool) (tea.Model, tea.Cmd) {
	m := p.practice
	v := m.takes
	if repeat || v.saving || p.small() || p.blurred {
		return p, nil
	}
	m.hint = ""
	if key == "X" || key == "shift+x" {
		p.clearPeaks()
		return p, nil
	}
	if key == "m" || !p.muted && (key == "esc" || key == "q" || key == " " || key == "space") {
		p.muteFor("Practice stopped")
		return p, nil
	}
	if !p.muted {
		return p, nil
	}
	if v.timing != nil {
		m.timingKey(key)
		return p, nil
	}
	if v.discard {
		v.discard = false
		if key == "y" {
			m.takes = nil
		}
		return p, nil
	}
	if key == "esc" || key == "q" || key == "ctrl+p" {
		for i := range v.audio.Count() {
			if v.saved[i] == "" {
				v.discard = true
				return p, nil
			}
		}
		m.takes = nil
		return p, nil
	}
	if v.plan != nil {
		if key == "u" {
			m.player.Start(v.plan)
			v.plan = nil
			p.mute(false)
		}
		return p, nil
	}
	switch key {
	case "t":
		m.analyzeTiming()
	case "1", "2", "3":
		i := int(key[0] - '1')
		if i < v.audio.Count() {
			v.index = i
		}
	case " ", "space":
		if plan := v.audio.Listen(v.index); plan != nil {
			v.playing = true
			m.player.Start(plan)
			p.mute(false)
		}
	case "s":
		if v.saved[v.index] != "" {
			break
		}
		saver, ok := p.recorder.(practiceSaver)
		if !ok {
			m.hint = "Recording unavailable"
			break
		}
		ctx := p.scanCtx
		if ctx == nil {
			ctx = context.Background()
		}
		v.saving = true
		index, dirs := v.index, p.recordingDirs()
		audio := v.audio.Audio(index)
		return p, func() tea.Msg {
			path, err := saver.SavePractice(ctx, audio, dirs...)
			return practiceSaved{v, index, path, err}
		}
	}
	return p, nil
}

func (p panel) practiceTakeLines(state string) []string {
	m := p.practice
	v := m.takes
	if v.timing != nil {
		return m.timingLines(state)
	}
	count := v.audio.Count()
	lines := []string{state + "  Practice takes", fmt.Sprintf("A/B · %s · %d%% · guitar only", frameTime(v.audio.Frames()), m.settings.Speed)}
	if v.plan != nil {
		return append(lines, "Record 3 laps in memory", "Count-in "+on(m.settings.CountIn)+" · no backing in takes", "u Start recording   Esc Cancel")
	}
	if !p.muted {
		status := m.player.Status()
		action := fmt.Sprintf("Recording %d/3", min(3, status.Lap))
		if status.Counting {
			action = "Count-in"
		}
		if v.playing {
			action = fmt.Sprintf("Listening to %d · -18 dB", v.index+1)
		}
		return append(lines, action+"  "+frameTime(status.Frame), p.practiceWarning(status), "m Stop and mute")
	}
	for i := range count {
		mark := " "
		if i == v.index {
			mark = "›"
		}
		name := v.saved[i]
		if name == "" {
			name = "In memory"
		}
		lines = append(lines, fmt.Sprintf("%s %d %s", mark, i+1, name))
	}
	if v.saving {
		return append(lines, "Saving…")
	}
	if v.discard {
		return append(lines, "Discard unsaved takes? y / n")
	}
	return append(lines, fmt.Sprintf("1–%d Select  Space Listen", count), "s Save WAV  t Timing  Esc Back", m.hint)
}
