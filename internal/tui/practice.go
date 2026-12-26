package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/practice"
)

type practicePanel struct {
	standalone                               *library.Practice
	sections                                 library.Sections
	naming                                   int
	deleting                                 bool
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
	m.naming, m.deleting = 0, false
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
		m.standalone = v.saved
		m.sections = library.Sections{}
		m.track, m.frame, m.options = v.track, 0, false
		m.settings = practice.Default(v.track.Len(), p.click.BPM)
		m.settings.Meter = p.click.Meter
		m.readOnly = v.err != nil
		saved := v.saved
		if song := p.practiceSong(); song != nil {
			saved = song.Practice
			m.settings.BPM = song.BPM
		}
		if saved != nil {
			if saved.Hash == v.track.Hash && saved.Frames == v.track.Len() {
				m.sections = saved.Sections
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
	v := library.Practice{Hash: m.track.Hash, Frames: m.track.Len(), Settings: m.settings, Sections: m.sections}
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
		if m.standalone == nil {
			m.standalone = &v
		} else {
			m.standalone.Settings, m.standalone.Sections = m.settings, m.sections
		}
		if err := m.standalone.Save(); errors.Is(err, library.ErrStateChanged) {
			m.hint = "Not saved · settings changed · o Open"
			return
		} else if err != nil {
			m.hint = "Practice save failed"
			return
		}
		m.hint = "Saved for this WAV"
	}
}

func (p panel) practiceKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k, m := shortcut(msg), p.practice
	if k == "ctrl+c" {
		p.closePractice()
		return p.quitAmp()
	}
	if m.typing {
		switch k {
		case "esc":
			m.typing, m.naming = false, 0
		case "enter":
			if msg.IsRepeat || strings.TrimSpace(m.path) == "" {
				return p, nil
			}
			if m.naming > 0 {
				name := strings.TrimSpace(m.path)
				if len(name) > 96 || cleanLabel(name) != name {
					m.hint = "Use a shorter printable name"
					return p, nil
				}
				m.sections[m.naming-1] = &library.Section{Name: name, Settings: m.settings}
				m.typing, m.naming, m.path = false, 0, ""
				m.hint = "Section added · s Save"
				return p, nil
			}
			m.typing = false
			// Release the last decoded track before loading another. An
			// unsuccessful open must not leave the wrong backing armed.
			m.track = nil
			return p, p.beginPractice(true)
		default:
			limit := 4096
			if m.naming != 0 {
				limit = 96
			}
			m.path = m.input.edit(m.path, msg, limit)
		}
		return p, nil
	}
	if msg.IsRepeat && !slices.Contains([]string{"left", "right", "up", "down", ",", ".", "[", "]"}, k) {
		return p, nil
	}
	m.hint = ""
	if k == "m" {
		p.muteFor("Practice")
		m.replace, m.deleting = false, false
		return p, nil
	}
	if m.deleting {
		m.deleting = false
		if k == "1" || k == "2" || k == "3" {
			m.sections[k[0]-'1'] = nil
			m.hint = "Section cleared · s Save"
		}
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
	case "delete":
		if p.muted {
			m.deleting = true
			m.hint = "Clear 1/2/3 · Esc Cancel"
		} else {
			m.hint = "m Mute before clearing"
		}
	case "1", "2", "3":
		i := int(k[0] - '1')
		if !p.muted {
			m.hint = "m Mute before sections"
			break
		}
		if section := m.sections[i]; section != nil {
			m.stop()
			m.settings = section.Settings
			m.frame = m.settings.A
			m.hint = section.Name
		} else if !s.Loop {
			m.hint = "Set an A/B loop first"
		} else {
			m.typing, m.naming, m.path, m.input = true, i+1, "", fieldInput{}
		}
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
	case "z", "x":
		if !m.settings.CanTranspose() {
			m.hint = "Pitch needs A/B loop ≤30s"
			return
		}
		step := 1
		if k == "z" {
			step = -1
		}
		next := m.settings.Transpose + step
		if next < -practice.MaxShift || next > practice.MaxShift {
			m.hint = fmt.Sprintf("Pitch limit ±%d st", practice.MaxShift)
			return
		}
		m.stop()
		m.settings.Transpose = next
		return
	case "left", "right", "shift+left", "shift+right", "pgup", "pgdown", "home", "end", "a", "b", "l", "r", "-", "+", "=", "c", "[", "]", "g", "t", "h", "d":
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
	case "d":
		s.FollowDelay = !s.FollowDelay
	case "c":
		s.CountIn = !s.CountIn
	case "[":
		s.BPM = max(dsp.MinBPM, s.BPM-1)
	case "]":
		s.BPM = min(dsp.MaxBPM, s.BPM+1)
	case "h":
		s.Meter = dsp.NextMeter(s.Meter)
		m.hint = "Count-in " + m.meter()
	case "t":
		if s.Speed >= 100 {
			m.hint = "Set speed below 100%"
			break
		}
		if s.Target == 0 {
			s.Target = s.Speed
		}
		s.Target += 5
		if s.Target >= 100 {
			s.Target = 0
		}
		m.hint = fmt.Sprintf("Target %d%% · g Speed step", s.Goal())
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
	if s.Speed >= s.Goal() {
		s.Target = 0
	}
	if s.Transpose != 0 && !s.CanTranspose() {
		s.Transpose = 0
		m.hint = "Pitch reset · needs A/B loop ≤30s"
	}
	if !s.Loop || s.Speed >= 100 {
		s.Step = 0
	}
}

func (m *practicePanel) meter() string {
	if m.settings.Meter == "" {
		return "4/4"
	}
	return m.settings.Meter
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
		if m.naming > 0 {
			return append(lines, fmt.Sprintf("Section %d name", m.naming), m.input.view(m.path, w), m.hint, "Enter Add   Esc Cancel")
		}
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
		if v.Mix.Frames > 0 {
			status = fmt.Sprintf("LIMIT %.2f%%", 100*float64(v.Mix.LimitedFrames)/float64(v.Mix.Frames))
			if v.Mix.LimitedFrames > 0 && v.Mix.LimitedFrames*10000 < v.Mix.Frames {
				status = "LIMIT <0.01%"
			}
		}
	}
	lines = append(lines, cleanLabel(m.track.Name), fmt.Sprintf("%s / %s  %s", frameTime(pos), frameTime(m.track.Len()), status),
		fmt.Sprintf("A%s B%s %s z/x %+dst", frameTime(s.A), frameTime(s.B), on(s.Loop), s.Transpose),
		fmt.Sprintf("%d%%  +%d%%/lap  %d BPM  Count %s", speed, s.Step, s.BPM, on(s.CountIn)),
		practiceLevels(p.output, s.Volume, v.Mix))
	if m.options {
		var slots []string
		for i, slot := range m.sections {
			name := "+"
			if slot != nil {
				name = ansi.Truncate(slot.Name, max(1, (w-19)/3), "…")
			}
			slots = append(slots, fmt.Sprintf("%d %s", i+1, name))
		}
		lines = append(lines, strings.Join(slots, "  ")+"  Del Clear", fmt.Sprintf("c Count h %s  g Step t %d%%  s Save", m.meter(), s.Goal()), "↑↓ Guitar  , . Track  [ ] BPM")
	} else {
		lines = append(lines, "Space Play/Pause  u Live  m Mute", "←→ Seek  a b Mark  l Loop  Home A", "- + Speed   o Open   Esc Back")
	}
	if hint == "" {
		hint = "Tab Controls · d Delay fixed"
		if s.FollowDelay {
			hint = practiceDelayHint(p.controls.Settings().FX.Delay, s.BPM*speed, p.controls.DelayTempo(), v.Playing && !v.Paused)
		}
	}
	return append(lines, hint)
}

func practiceLevels(guitar, track int, m practice.MixStatus) string {
	switch {
	case m.LowerGuitar:
		return fmt.Sprintf("Guitar %+d Track %+d · Lower guitar", guitar, track)
	case m.Frames > 0 && m.TrackDB < track:
		return fmt.Sprintf("G%+d T%+d  %d%% free · Try T%+d dB", guitar, track, m.FreePercent, m.TrackDB)
	case m.Frames > 0:
		return fmt.Sprintf("Guitar %+d Track %+d dB · %d%% free", guitar, track, m.FreePercent)
	default:
		return fmt.Sprintf("Guitar %+d dB  Track %+d dB", guitar, track)
	}
}

func practiceDelayHint(d dsp.Delay, bpm100, session int, playing bool) string {
	switch {
	case !d.Enabled:
		return "d Follow on · delay off"
	case d.Sync == "":
		return "d Follow on · manual ms unchanged"
	}
	n, ok := d.SyncedFrames(bpm100)
	if !ok {
		return fmt.Sprintf("d >1500 ms · session %d BPM", session)
	}
	mode := "Delay"
	if !playing {
		mode = "On play"
	}
	return fmt.Sprintf("d %s %.2f BPM · %.1f ms", mode, float64(bpm100)/100, float64(n)/48)
}
