package tui

import (
	"strconv"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
)

func (b *browser) switchTarget(key string, target *library.Entry) library.SwitchRequest {
	req := library.SwitchRequest{Action: "適用", Target: b.draft.Preset.Name}
	switch key {
	case "v":
		req.Action = "試聴"
	case "n":
		req.Action, req.Target = "復帰", b.session.Return.Preset.Name
	}
	if target != nil {
		req.Target = target.Name
	}
	return req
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
		b.notice = "切替済み・消音中 / u で発音"
		b.restartLabel = "停止式で切替  " + notice.Action + " " + strconv.Quote(notice.Target)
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
	state := "LIBRARY   LIVE"
	muted := p.muted || p.controls.Muted()
	if muted {
		state = "LIBRARY   MUTED 消音中"
	}
	phase := req.Action + "を準備中"
	if b.poll != nil {
		phase = req.Action + " 切替中"
	}
	keys := ""
	if !b.interrupted {
		keys = "Esc 取消"
	} else {
		phase = "切替結果を確認中"
	}
	if !muted && !p.blurred {
		if keys != "" {
			keys += "  "
		}
		keys += "m 消音"
	}
	return []string{state, phase, ansi.Truncate(strconv.Quote(req.Target), w, "…"), keys}
}
