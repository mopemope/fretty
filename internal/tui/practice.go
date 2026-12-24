package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/practice"
)

type practicePanel struct {
	song                                     *library.Song
	player                                   *practice.Player
	track                                    *practice.Track
	settings                                 practice.Settings
	frame                                    int
	open, typing, options, replace, readOnly bool
	path, hint                               string
	input                                    fieldInput
	job                                      *practiceJob
}

type practiceJob struct{ cancel context.CancelFunc }
type practiceResult struct {
	job   *practiceJob
	track *practice.Track
	saved *library.Practice
	plan  *practice.Plan
	err   error
}

func (p panel) practicing() bool { return p.practice != nil && p.practice.open }
func (p panel) canPractice() bool {
	return p.practice != nil && p.page == 0 && p.canNavigate() && !p.menuOpen && !p.stageMix.active &&
		p.rigSlots == nil && p.rhythm == nil && p.show == nil && p.tone == nil && p.chooser == nil && p.confirm == nil && p.pendingInput == nil
}

func (m *practicePanel) stop() {
	if m.job != nil {
		m.job.cancel()
		m.job = nil
	}
	if status := m.player.Stop(); status.Speed != 0 {
		m.frame = status.Frame
	}
}

func (p *panel) closePractice() {
	if !p.practicing() {
		return
	}
	m := p.practice
	m.stop()
	m.open, m.typing, m.replace, m.options = false, false, false, false
	m.path, m.hint = "", ""
}

func (p panel) practiceSong() *library.Song {
	if p.browser != nil {
		s := p.browser.session
		if i := s.SongIndex; i > 0 && i <= len(s.Show.Songs) && s.Show.Songs[i-1].Rig == p.rigRef() {
			return &s.Show.Songs[i-1]
		}
	}
	return nil
}

func (p panel) beginPractice(load bool) tea.Cmd {
	m := p.practice
	ctx := p.scanCtx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	job := &practiceJob{cancel: cancel}
	m.job = job
	path, track, settings, frame := m.path, m.track, m.settings, m.frame
	standalone := p.practiceSong() == nil
	return func() tea.Msg {
		defer cancel()
		v := practiceResult{job: job}
		if load {
			v.track, v.err = practice.Open(ctx, path)
			if v.err == nil && standalone {
				v.saved, v.err = library.LoadPractice(v.track)
			}
		} else {
			v.plan, v.err = track.Prepare(ctx, settings, frame)
		}
		return v
	}
}

func (p *panel) finishPractice(v practiceResult) {
	m := p.practice
	if !p.practicing() || m.job != v.job || v.job == nil {
		return
	}
	m.job = nil
	if p.blurred || p.small() {
		return
	}
	if v.track != nil {
		m.song = p.practiceSong()
		m.track, m.frame, m.options = v.track, 0, false
		m.settings = practice.Default(v.track.Len(), p.click.BPM)
		m.readOnly = v.err != nil
		saved := v.saved
		if song := p.practiceSong(); song != nil {
			saved = song.Practice
			m.settings.BPM = song.BPM
		}
		if saved != nil {
			if saved.Hash == v.track.Hash && saved.Frames == v.track.Len() {
				m.settings = saved.Settings
				if song := p.practiceSong(); song != nil {
					m.settings.BPM = song.BPM
				}
				if m.settings.Loop {
					m.frame = m.settings.A
				}
				m.hint = "Practice restored"
			} else {
				m.hint = "Different WAV · defaults"
			}
		}
	}
	if v.err != nil {
		m.hint = v.err.Error()
		return
	}
	if v.plan != nil && !p.muted && !p.controls.Muted() {
		m.player.Start(v.plan)
	}
}

func (p *panel) savePractice() {
	m := p.practice
	if !p.muted {
		m.hint = "m Mute before saving"
		return
	}
	if m.readOnly {
		m.hint = "Saved settings unreadable"
		return
	}
	v := library.Practice{Hash: m.track.Hash, Frames: m.track.Len(), Settings: m.settings}
	if song := p.practiceSong(); song != nil {
		if song.Practice != nil && song.Practice.Hash != v.Hash && !m.replace {
			m.replace = true
			m.hint = "Replace song WAV link? y / n"
			return
		}
		s := p.browser.session
		show := s.Show
		show.Songs = slices.Clone(show.Songs)
		show.Songs[s.SongIndex-1].Practice = &v
		show.Songs[s.SongIndex-1].BPM = m.settings.BPM
		if err := s.SaveShow(show); err != nil {
			m.hint = "Song save failed"
			return
		}
		m.song = p.practiceSong()
		m.hint = "Saved to " + song.Name
	} else {
		if err := v.Save(); err != nil {
			m.hint = "Practice save failed"
			return
		}
		m.hint = "Saved for this WAV"
	}
}

func (p panel) practiceKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k, m := msg.Keystroke(), p.practice
	if k == "ctrl+c" {
		p.closePractice()
		return p.quitAmp()
	}
	if m.typing {
		switch k {
		case "esc":
			m.typing = false
		case "enter":
			if msg.IsRepeat || strings.TrimSpace(m.path) == "" {
				return p, nil
			}
			m.typing = false
			// Release the last decoded track before loading another. An
			// unsuccessful open must not leave the wrong backing armed.
			m.track = nil
			return p, p.beginPractice(true)
		default:
			m.path = m.input.edit(m.path, msg, 4096)
		}
		return p, nil
	}
	if msg.IsRepeat && !slices.Contains([]string{"left", "right", "up", "down", ",", ".", "[", "]"}, k) {
		return p, nil
	}
	m.hint = ""
	if k == "m" {
		p.muteFor("Practice")
		m.replace = false
		return p, nil
	}
	if m.replace {
		if k == "y" {
			p.savePractice()
		}
		m.replace = false
		return p, nil
	}
	if k == "esc" || k == "ctrl+p" || k == "q" {
		p.closePractice()
		if k == "q" {
			return p.requestQuit(false)
		}
		return p, nil
	}
	if m.job != nil {
		return p, nil
	}
	if k == "o" {
		p.muteFor("Open WAV")
		m.typing, m.path, m.input = true, "", fieldInput{}
		return p, nil
	}
	if m.track == nil {
		return p, nil
	}
	s := &m.settings
	switch k {
	case "tab", "shift+tab":
		m.options = !m.options
	case "u":
		p.mute(false)
	case "s":
		p.savePractice()
	case "space", " ":
		if p.muted {
			m.hint = "u Unmute before playback"
			return p, nil
		}
		if m.player.TogglePause() {
			return p, nil
		}
		m.stop()
		return p, p.beginPractice(false)
	case ",", ".":
		delta := 1
		if k == "," {
			delta = -1
		}
		s.Volume = max(-60, min(0, s.Volume+delta))
		m.player.SetVolume(s.Volume)
	case "up", "down":
		before := p.ampState()
		delta := 1
		if k == "down" {
			delta = -1
		}
		p.output = max(dsp.MinGainDB, min(dsp.MaxGainDB, p.output+delta))
		p.publishGains()
		p.remember(before)
	default:
		m.edit(k)
	}
	return p, nil
}

func (m *practicePanel) edit(k string) {
	switch k {
	case "left", "right", "shift+left", "shift+right", "pgup", "pgdown", "home", "end", "a", "b", "l", "r", "-", "+", "=", "c", "[", "]", "g":
		m.stop()
	default:
		return
	}
	s, n := &m.settings, m.track.Len()
	switch k {
	case "left", "right", "shift+left", "shift+right", "pgup", "pgdown":
		delta := practice.Rate
		if strings.HasPrefix(k, "shift+") {
			delta /= 10
		}
		if k == "pgup" || k == "pgdown" {
			delta *= 10
		}
		if strings.HasSuffix(k, "left") || k == "pgup" {
			delta = -delta
		}
		m.frame = max(0, min(n, m.frame+delta))
	case "home":
		m.frame = s.A
	case "end":
		m.frame = n
	case "a":
		if m.frame > s.B-practice.MinLoop {
			m.hint = "A must be 250 ms before B"
			break
		}
		s.A, s.Loop = m.frame, true
	case "b":
		if m.frame < s.A+practice.MinLoop {
			m.hint = "B must be 250 ms after A"
			break
		}
		s.B, s.Loop = m.frame, true
		m.frame = s.A
	case "l":
		s.Loop = !s.Loop
	case "r":
		s.A, s.B, s.Loop, m.frame = 0, n, false, 0
	case "-":
		s.Speed = max(50, s.Speed-5)
	case "+", "=":
		s.Speed = min(125, s.Speed+5)
	case "c":
		s.CountIn = !s.CountIn
	case "[":
		s.BPM = max(dsp.MinBPM, s.BPM-1)
	case "]":
		s.BPM = min(dsp.MaxBPM, s.BPM+1)
	case "g":
		if s.Speed >= 100 {
			m.hint = "Set speed below 100%"
			s.Step = 0
			break
		}
		s.Step = (s.Step + 5) % 15
		if s.Step > 0 {
			s.Loop = true
		}
	}
	if !s.Loop || s.Speed >= 100 {
		s.Step = 0
	}
}

func frameTime(frame int) string {
	ms := frame / (practice.Rate / 1000)
	return fmt.Sprintf("%02d:%02d.%03d", ms/60000, ms/1000%60, ms%1000)
}

func (p panel) practiceLines(w int, state string) []string {
	m := p.practice
	title := "Practice"
	if song := p.practiceSong(); song != nil {
		title += " · " + song.Name
	}
	lines := []string{state + "  " + title}
	if m.typing {
		return append(lines, "Local WAV path", m.input.view(m.path, w), "Enter Load   Esc Cancel")
	}
	hint := m.hint
	if m.job != nil {
		hint = "Preparing · m Cancel"
	}
	if m.track == nil {
		return append(lines, "o Open local WAV", "44.1 / 48 kHz · mono or stereo", "PCM16 / PCM24 / float32 · max 10m", hint, "Esc Back")
	}
	v, s := m.player.Status(), m.settings
	pos, speed, status := m.frame, s.Speed, "Paused"
	if v.Speed != 0 {
		pos = v.Frame
	}
	if v.Playing {
		speed = v.Speed
		status = fmt.Sprintf("Pass %d", v.Lap)
	}
	if v.Counting {
		status = "Count-in"
	}
	if v.Paused {
		status = "Paused"
	}
	if clip := p.clipHint(); clip != "" {
		status = "CLIP " + clip
	} else if v.Limited {
		status = "LIMIT"
	}
	lines = append(lines, cleanLabel(m.track.Name), fmt.Sprintf("%s / %s  %s", frameTime(pos), frameTime(m.track.Len()), status),
		fmt.Sprintf("A %s  B %s  %s", frameTime(s.A), frameTime(s.B), on(s.Loop)),
		fmt.Sprintf("%d%%  +%d%%/lap  %d BPM  Count %s", speed, s.Step, s.BPM, on(s.CountIn)),
		fmt.Sprintf("Guitar %+d dB  Track %+d dB", p.output, s.Volume))
	if m.options {
		lines = append(lines, "↑↓ Guitar  , . Track  [ ] BPM", "c Count-in  g Speed step  s Save", "Shift+←→ 0.1s  PgUp/Dn 10s  r Reset")
	} else {
		lines = append(lines, "Space Play/Pause  u Live  m Mute", "←→ Seek  a b Mark  l Loop  Home A", "- + Speed   o Open   Esc Back")
	}
	if hint == "" {
		hint = "Tab Controls · Esc Back"
	}
	return append(lines, hint)
}
