package tui

import (
	"strconv"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
)

func (b *browser) switchTarget(key string, target *library.Entry) library.SwitchRequest {
	req := library.SwitchRequest{Action: "Apply", Target: b.draft.Preset.Name}
	switch key {
	case recallRigSlot:
		req.Action = recallRigSlot
	case "v":
		req.Action = "Preview"
	case "n":
		req.Action, req.Target = "Revert", b.session.Return.Preset.Name
	}
	if target != nil {
		req.Target = target.Name
	}
	return req
}

func (b *browser) recallingRigSlot() bool {
	return b != nil && b.switching && b.request.Action == recallRigSlot
}

func (b *browser) beginRequest(key string, target *library.Entry) library.SwitchRequest {
	b.session.SwitchID++
	b.request = b.switchTarget(key, target)
	b.request.ID = b.session.SwitchID
	b.notice, b.restartLabel, b.status = "", "", ""
	return b.request
}

// Only Run, after a successful stream open, consumes this handoff.
// A gapless adoption creates a panel without starting a new stream.
func (b *browser) consumeRestartNotice() {
	s := b.session
	notice := s.RestartNotice
	s.RestartNotice = nil
	if notice != nil && notice.ID == s.SwitchID {
		b.notice = "Switched, Muted / u Unmute"
		b.restartLabel = "Restarted  " + notice.Action + " " + strconv.Quote(notice.Target)
	}
}

func (p panel) switchLines(w int) []string {
	b := p.browser
	req := b.request
	if b.poll != nil {
		req = b.pending.request
	} else if b.queued != "" {
		req = b.switchTarget(b.queued, b.midiTarget)
	}
	state := "Library Live"
	muted := p.muted || p.controls.Muted()
	if muted {
		state = "Library Muted"
	}
	if b.recallingRigSlot() && b.session.Offline {
		state = "Library Offline"
	}
	phase := req.Action + " preparing"
	if b.poll != nil {
		phase = req.Action + " Switching"
	}
	keys := ""
	if !b.interrupted {
		keys = "Esc Back"
	} else {
		phase = "Checking switch result"
	}
	if !muted && !p.blurred {
		if keys != "" {
			keys += "  "
		}
		keys += "m Mute"
	}
	lines := []string{state, phase, ansi.Truncate(strconv.Quote(req.Target), w, "…")}
	if p.clicking && !muted {
		lines = append(lines, p.clickLines(w)[0])
	}
	return append(lines, keys)
}

func (p panel) clearSwitchNotice() {
	if b := p.browser; b != nil && !b.switching {
		b.notice, b.restartLabel = "", ""
	}
}
