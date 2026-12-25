package tui

import (
	"fmt"
	"path/filepath"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/recording"
)

type Recorder interface {
	Start(extraDirs ...string)
	StartDI(extraDirs ...string)
	StartPair(extraDirs ...string)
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

func (p panel) canRecord() bool {
	return p.recorder != nil && p.page == 0 && p.demoTick == nil && (p.browser == nil || !p.browser.session.Offline && p.browser.inactive())
}

func (p *panel) toggleTake(di, pair bool) {
	if !p.canRecord() || p.muted {
		return
	}
	if p.take.Busy() {
		p.stopRecording()
		return
	}
	p.recLostFocus = false
	// A live Rig change can introduce assets outside the stream's initial roots.
	var dirs []string
	if p.browser != nil && p.rig != nil {
		dirs = append(dirs, p.browser.session.Dir)
		if path := p.browser.original.RigPath; path != "" {
			dirs = append(dirs, filepath.Dir(path))
		}
		for _, block := range p.rig.Blocks {
			if block.File != "" {
				dirs = append(dirs, filepath.Dir(block.File))
			}
		}
	}
	if pair {
		p.recorder.StartPair(dirs...)
	} else if di {
		p.recorder.StartDI(dirs...)
	} else {
		p.recorder.Start(dirs...)
	}
	p.refreshRecording()
}

func (p panel) recordingLines(w int) []string {
	s := p.take
	if p.recorder == nil {
		return nil
	}
	stop := "  v Stop"
	if p.inputNotice != "" || p.helpSearch != nil || p.pendingInput != nil || p.chooser != nil && p.chooser.editing != "" {
		stop = ""
	}
	reason := ""
	if p.recLostFocus {
		reason = "Focus lost · "
	} else if (s.DI || s.Pair) && s.Frames == recording.MaxDIFrames {
		reason = "DI 30s max "
	} else if s.Frames == recording.MaxFrames {
		reason = "10m max "
	}
	kind := ""
	if s.Pair {
		kind = "Mix+DI "
	} else if s.DI {
		kind = "DI "
	}
	if stop != "" && (s.Active || s.Preparing) {
		if w >= 48 {
			stop += "  m Mute stops REC"
		} else if s.Active && !s.DI {
			stop += "  m stops REC"
		}
	}
	switch {
	case s.Preparing:
		return []string{"Preparing " + kind + "recording" + stop}
	case s.Active:
		seconds := s.Frames / recording.Rate
		return []string{fmt.Sprintf("● REC %s%02d:%02d", kind, seconds/60, seconds%60) + stop}
	case s.Saving:
		return []string{reason + "Saving recording…"}
	case s.Err != nil:
		return []string{ansi.Truncate(fmt.Sprintf("%sWAV error %q", reason, s.Err.Error()), w, "…")}
	case s.Path != "":
		file := cleanLabel(filepath.Base(s.Path))
		if !p.help && !p.menuOpen && !p.tuning() && (p.page == 0 || p.browser != nil && p.browser.session.Return != nil) {
			prefix := reason + "Saved "
			if s.Pair {
				prefix = reason + "Mix+DI saved "
			}
			return []string{prefix + ansi.TruncateLeft(file, max(0, ansi.StringWidth(file)+ansi.StringWidth(prefix)-w+1), "…")}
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

// Reserve warnings before sizing a chooser list. A saved path remains
// available on Amp without reducing the number of visible choices.
func (p panel) chooserAlerts(w int) []string {
	var lines []string
	if p.take.Busy() || p.take.Err != nil {
		lines = p.recordingLines(w)
	}
	if hint := p.clipHint(); hint != "" {
		lines = append(lines, "CLIP "+hint)
	}
	return lines
}

func (p panel) blockedHint() string {
	if p.take.Saving {
		return "Wait for save  Esc Back"
	}
	return "Stop REC first  Esc Back"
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
	title := fmt.Sprintf("TUNER / DRY A4=%d", p.tunerA4)
	lines[0] = ansi.Truncate(title+"  "+notice+" "+state, w, "")
}
