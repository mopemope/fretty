package tui

import (
	"fmt"
	"path/filepath"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/recording"
)

type Recorder interface {
	Start()
	Stop()
	Status() recording.Status
}

func (p *panel) refreshRecording() {
	if p.recorder != nil {
		if event := p.recorder.Status(); event.Generation >= p.take.Generation {
			p.take = event
		}
	}
}

func (p *panel) stopRecording() {
	if p.recorder != nil {
		p.recorder.Stop()
		p.refreshRecording()
	}
}

func (p *panel) toggleRecording() {
	if p.recorder == nil || p.muted || p.page != 0 || p.browser != nil || p.demoTick != nil {
		return
	}
	if p.take.Busy() {
		p.stopRecording()
		return
	}
	p.recorder.Start()
	p.refreshRecording()
}

func (p panel) recordingLines(lines []string, w int) {
	s := p.take
	if p.recorder == nil {
		return
	}
	reason := ""
	if s.Frames == recording.MaxFrames {
		reason = "10m max "
	}
	switch {
	case s.Preparing:
		lines[1] = "Preparing recording  v Stop"
	case s.Active:
		seconds := s.Frames / recording.Rate
		lines[1] = fmt.Sprintf("● REC %02d:%02d  v Stop", seconds/60, seconds%60)
	case s.Saving:
		lines[1] = reason + "Saving recording…"
	case s.Err != nil:
		lines[1] = ansi.Truncate(fmt.Sprintf("%sWAV error %q", reason, s.Err.Error()), w, "…")
	case s.Path != "":
		lines[1] = ansi.Truncate(filepath.Base(s.Path), w, "…")
		dir := filepath.Dir(s.Path)
		if ansi.StringWidth(dir) <= w {
			lines[8] = dir
		} else {
			lines[8] = ansi.Truncate(ansi.TruncateLeft(dir, ansi.StringWidth(dir)-w+1, "…"), w, "…")
		}
	}
	if !s.Busy() {
		keys := "[t] Tuner"
		if p.rig != nil {
			keys += " [e] Edit"
		}
		if s.Path != "" {
			keys = reason + "Saved [t]"
			if p.rig != nil {
				keys += " [e]"
			}
		}
		lines[2] = keys + "  v Record"
	}
}

// Preserve the mode-specific controls when entering another screen.
func (p panel) recordingNotice(lines []string, w int) {
	if !p.take.Saving && p.take.Err == nil {
		return
	}
	notice := "Saving WAV"
	if p.take.Err != nil {
		notice = "WAV error"
	}
	// Keep the mute indicator and avoid covering meters or pitch.
	state := "Live"
	if p.muted {
		state = "Muted"
	}
	title := "Rig"
	if p.tuning() {
		title = fmt.Sprintf("TUNER A4=%d", p.tunerA4)
	}
	lines[0] = ansi.Truncate(title+"  "+notice+"  "+state, w, "")
}
