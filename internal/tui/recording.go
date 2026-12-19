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
	p.recLostFocus = false
	p.recorder.Start()
	p.refreshRecording()
}

func (p panel) recordingLines(w int) []string {
	s := p.take
	if p.recorder == nil {
		return nil
	}
	stop := "  v Stop"
	if p.pendingInput != nil || p.chooser != nil && p.chooser.editing != "" {
		stop = ""
	}
	reason := ""
	if p.recLostFocus {
		reason = "Focus lost · "
	} else if s.Frames == recording.MaxFrames {
		reason = "10m max "
	}
	switch {
	case s.Preparing:
		return []string{"Preparing recording" + stop}
	case s.Active:
		seconds := s.Frames / recording.Rate
		return []string{fmt.Sprintf("● REC %02d:%02d", seconds/60, seconds%60) + stop}
	case s.Saving:
		return []string{reason + "Saving recording…"}
	case s.Err != nil:
		return []string{ansi.Truncate(fmt.Sprintf("%sWAV error %q", reason, s.Err.Error()), w, "…")}
	case s.Path != "":
		file := cleanLabel(filepath.Base(s.Path))
		if !p.help && !p.menuOpen && !p.tuning() && p.page == 0 {
			prefix := reason + "Saved "
			return []string{prefix + ansi.TruncateLeft(file, max(0, ansi.StringWidth(file)+len(prefix)-w+1), "…")}
		}
		file = ansi.Truncate(file, w, "…")
		dir := cleanLabel(filepath.Dir(s.Path))
		if ansi.StringWidth(dir) > w {
			dir = ansi.TruncateLeft(dir, ansi.StringWidth(dir)-w+1, "…")
		}
		return []string{reason + "Saved", file, dir}
	}
	return nil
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
	title := fmt.Sprintf("TUNER A4=%d", p.tunerA4)
	lines[0] = ansi.Truncate(title+"  "+notice+"  "+state, w, "")
}
