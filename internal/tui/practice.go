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
	help                                     bool
	latencyMS, divisions                     int
	takes                                    *practiceTakes
	baseline                                 library.Practice
	name                                     string
	sections                                 library.Sections
	naming                                   int
	deleting                                 bool
	song                                     *library.Song
	player                                   *practice.Player
	track                                    *practice.Track
	settings                                 practice.Settings
	undo, redo                               []practiceEdit
	heldEdit                                 string
	frame                                    int
	open, typing, options, replace, readOnly bool
	path, hint                               string
	input                                    fieldInput
	job                                      *practiceJob
}

type practiceJob struct{ cancel context.CancelFunc }
type practiceResult struct {
	takes *practice.Takes
	job   *practiceJob
	track *practice.Track
	saved *library.Practice
	plan  *practice.Plan
	err   error
}

func (p panel) practicing() bool { return p.practice != nil && p.practice.open }

func (p panel) practiceUnsaved() bool {
	m := p.practice
	if m == nil || m.baseline.Hash == "" {
		return false
	}
	// A deleted and recreated section can have a new address but the same values.
	for i, slot := range m.sections {
		old := m.baseline.Sections[i]
		if slot != old && (slot == nil || old == nil || *slot != *old) {
			return true
		}
	}
	return m.settings != m.baseline.Settings
}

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
		if m.takes == nil {
			m.frame = status.Frame
		}
	}
	if v := m.takes; v != nil {
		v.plan = nil
		v.playing = false
		v.discard = false
		if v.timing != nil {
			v.timing.retry = false
		}
		if v.audio.Count() == 0 {
			m.takes = nil
		}
	}
}

func (p *panel) closePractice() {
	if !p.practicing() {
		return
	}
	m := p.practice
	m.stop()
	m.naming, m.deleting, m.help = 0, false, false
	m.open, m.typing, m.replace, m.options = false, false, false, false
	m.path, m.hint = "", ""
}

func (p panel) practiceSong() *library.Song {
	return p.songForRig(p.rigRef())
}

// Saving the Amp under a new name changes the current Rig. Existing
// Practice edits still belong to the song that owned the loaded WAV.
func (p panel) draftSong() *library.Song {
	if song := p.practice.song; song != nil {
		return p.songForRig(song.Rig)
	}
	return p.practiceSong()
}

func (p panel) songForRig(rig library.RigRef) *library.Song {
	if p.browser != nil {
		s := p.browser.session
		if i := s.SongIndex; i > 0 && i <= len(s.Show.Songs) && s.Show.Songs[i-1].Rig == rig {
			return &s.Show.Songs[i-1]
		}
	}
	return nil
}

// Setlist edits clone the song slice and move SongIndex with the song.
// Keep a draft attached across renames and moves. Editing its BPM or
// deleting the active song has already passed the discard prompt.
func (p *panel) syncPracticeSong() {
	m := p.practice
	if m == nil || m.song == nil {
		return
	}
	song := p.draftSong()
	if song == nil || song.BPM != m.song.BPM {
		p.practice = &practicePanel{player: m.player}
	} else {
		m.song = song
	}
}

func (p panel) beginPractice(load bool) tea.Cmd {
	return p.preparePractice(load, false)
}

func (p panel) preparePractice(load, takes bool) tea.Cmd {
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
		if takes {
			v.plan, v.takes, v.err = track.PrepareTakes(ctx, settings)
		} else if load {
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

func (p panel) openPracticeWAV() (tea.Model, tea.Cmd) {
	// Release decoded audio before opening another WAV. Keep the small
	// draft and its original identity until the replacement succeeds.
	p.practice.track, p.practice.hint = nil, ""
	return p, p.beginPractice(true)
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
	if v.track != nil && (v.err == nil || !p.practiceUnsaved()) {
		m.song = p.practiceSong()
		m.name = cleanLabel(v.track.Name)
		m.sections = library.Sections{}
		m.track, m.frame, m.options = v.track, 0, false
		m.undo, m.redo, m.heldEdit = nil, nil, ""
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
		// Preserve the standalone revision for conflict-checked saves.
		m.baseline = library.Practice{Hash: v.track.Hash, Frames: v.track.Len()}
		if v.saved != nil {
			m.baseline = *v.saved
		}
		m.baseline.Settings, m.baseline.Sections = m.settings, m.sections
	}
	if v.err != nil {
		m.hint = v.err.Error()
		return
	}
	if v.takes != nil {
		if p.muted && p.controls.Muted() {
			m.takes = &practiceTakes{audio: v.takes, plan: v.plan}
		}
		return
	}
	if v.plan != nil && !p.muted && !p.controls.Muted() {
		m.player.Start(v.plan)
	}
}

func (m *practicePanel) needsRelink() bool {
	return m.song != nil && m.song.Practice != nil && m.song.Practice.Hash != m.baseline.Hash
}

func (p *panel) savePractice() bool {
	m := p.practice
	if !p.muted {
		m.hint = "m Mute before saving"
		return false
	}
	if m.readOnly {
		m.hint = "Saved settings unreadable"
		return false
	}
	v := m.baseline
	v.Settings, v.Sections = m.settings, m.sections
	if song := p.draftSong(); song != m.song {
		m.hint = "Not saved · song changed"
		return false
	} else if song != nil {
		s := p.browser.session
		show := s.Show
		show.Songs = slices.Clone(show.Songs)
		show.Songs[s.SongIndex-1].Practice = &v
		show.Songs[s.SongIndex-1].BPM = m.settings.BPM
		if err := s.SaveShow(show); err != nil {
			m.hint = "Song save failed"
			return false
		}
		m.song = p.draftSong()
		m.hint = "Saved to " + song.Name
	} else {
		if err := v.Save(); errors.Is(err, library.ErrStateChanged) {
			m.hint = "Not saved · settings changed"
			return false
		} else if err != nil {
			m.hint = "Practice save failed"
			return false
		}
		m.hint = "Saved for this WAV"
	}
	m.baseline = v
	return true
}

func (m *practicePanel) editText(msg tea.Msg) {
	if m.naming != 0 {
		m.path, m.hint = m.input.editName(m.path, msg)
	} else {
		m.path = m.input.edit(m.path, msg, 4096)
	}
}

func (p panel) practiceKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k, m := shortcut(msg), p.practice
	if !msg.IsRepeat || k != m.heldEdit {
		m.heldEdit = ""
	}
	if k == "ctrl+c" {
		p.mute(true)
		p.closePractice()
		return p.quitAmp()
	}
	if m.takes != nil {
		return p.practiceTakeKey(k, msg.IsRepeat)
	}
	if m.typing {
		switch k {
		case "esc":
			m.typing, m.naming, m.hint = false, 0, ""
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
				m.rememberEdit(k)
				m.sections[m.naming-1] = &library.Section{Name: name, Settings: m.settings}
				m.typing, m.naming, m.path = false, 0, ""
				m.hint = "Section added · Ctrl+Z Undo · s Save"
				return p, nil
			}
			m.typing = false
			return p.guardPractice("Open WAV", panel.openPracticeWAV)
		default:
			m.editText(msg)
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
		if (k == "1" || k == "2" || k == "3") && m.sections[k[0]-'1'] != nil {
			m.rememberEdit(k)
			m.sections[k[0]-'1'] = nil
			m.hint = "Slot cleared · Ctrl+Z Undo · s Save"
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
	if k == "?" || m.help && k == "esc" {
		m.help = !m.help
		return p, nil
	}
	if m.help && k != "q" && k != "ctrl+p" {
		return p, nil
	}
	if k == "esc" || k == "ctrl+p" || k == "q" {
		if k == "q" {
			return p.requestQuit(false)
		}
		p.closePractice()
		return p, nil
	}
	if k == "X" || k == "shift+x" {
		p.clearPeaks()
		m.hint = "Peaks cleared"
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
	if k == "s" && (m.track != nil || p.practiceUnsaved()) {
		if p.muted && m.needsRelink() {
			m.replace = true
			m.hint = "Replace song WAV link? y / n"
		} else {
			p.savePractice()
		}
		return p, nil
	}
	if m.track == nil {
		return p, nil
	}
	s := &m.settings
	switch k {
	case "v":
		if !p.muted || !p.controls.Muted() {
			m.hint = "m Mute before arming"
			break
		}
		return p, p.preparePractice(false, true)
	case "ctrl+z", "ctrl+y":
		p.restorePractice(k)
	case "tab", "shift+tab":
		m.options = !m.options
	case "u":
		p.mute(false)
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
			if m.settings != section.Settings {
				m.rememberEdit(k)
			}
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
		if volume := max(-60, min(0, s.Volume+delta)); volume != s.Volume {
			m.rememberEdit(k)
			s.Volume = volume
			m.player.SetVolume(s.Volume)
		}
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
		m.rememberEdit(k)
		m.settings.Transpose = next
		return
	case "left", "right", "shift+left", "shift+right", "pgup", "pgdown", "home", "end", "a", "b", "l", "r", "-", "+", "=", "c", "[", "]", "g", "t", "h", "d":
		m.stop()
	default:
		return
	}
	before := m.snapshotEdit()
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
	if before.settings != *s {
		m.pushEdit(k, before)
		if k == "r" {
			m.hint = "Loop reset · Ctrl+Z Undo"
		}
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

// Put the cursor on its own row so it never hides a marker. Even the
// shortest loop on a ten-minute track gets two distinct endpoints.
func practiceTimeline(w, pos, frames int, s practice.Settings) (string, string) {
	column := func(frame int) int {
		return int((int64(frame)*int64(w-1) + int64(frames/2)) / int64(frames))
	}
	a := min(w-2, column(s.A))
	b := max(a+1, column(s.B))
	cursor := column(pos)
	if pos == s.A {
		cursor = a
	} else if pos == s.B {
		cursor = b
	}
	span := "─"
	if s.Loop {
		span = "━"
	}
	return strings.Repeat(" ", cursor) + "▼",
		strings.Repeat("·", a) + "A" + strings.Repeat(span, b-a-1) + "B" + strings.Repeat("·", w-1-b)
}

func (p panel) practiceLines(w int, state string) []string {
	m := p.practice
	if m.help {
		lines := []string{"Practice Help  " + state}
		if warn := p.practiceWarning(m.player.Status()); warn != "" {
			lines = append(lines, warn)
		}
		return append(lines, "o Open WAV   s Save   v Takes",
			"u Live then Space Play/Pause",
			"a b Mark   l Loop   r Reset loop",
			"←→ Seek   Home A   - + Speed",
			"Tab Options   1–3 Sections",
			"↑↓ Guitar   , . Track   z/x Pitch",
			"Shift+X Clear peaks   [] BPM",
			"m Mute   ? / Esc Back")
	}
	title := "Practice"
	if p.practiceUnsaved() {
		title += " *"
	}
	if m.track != nil && !m.typing {
		if m.options {
			title += "  Tab Main"
		} else {
			title += "  Tab More"
		}
	}
	if song := p.draftSong(); song != nil {
		title += " · " + song.Name
	}
	lines := []string{state + "  " + title}
	if m.takes != nil {
		return p.practiceTakeLines(state)
	}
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
		if p.practiceUnsaved() && m.job == nil {
			return append(lines, "Stopped · WAV not loaded", m.name, hint, "s Save edits   o Open WAV   Esc Back")
		}
		return append(lines, "o Open local WAV", "44.1 / 48 kHz · mono or stereo", "PCM16 / PCM24 / float32 · max 10m", hint, "? Help   Esc Back")
	}
	v, s := m.player.Status(), m.settings
	pos, speed, status := m.frame, s.Speed, "Stopped"
	if v.Speed != 0 {
		pos = v.Frame
	}
	if v.Playing {
		speed = v.Speed
		status = "Playing"
	}
	if v.Counting {
		status = "Count-in"
	}
	if v.Paused {
		status = "Paused"
	}
	if m.job != nil {
		status = "Preparing"
	}
	timing := frameTime(pos) + " / " + frameTime(m.track.Len())
	if v.Playing {
		pass := fmt.Sprintf(" Pass %d", v.Lap)
		if len(status+pass+" "+timing) <= w {
			status += pass
		} else if short := fmt.Sprintf(" #%d", v.Lap); len(status+short+" "+timing) <= w {
			status += short
		}
	}
	lines = append(lines, status+" "+timing)
	// At ten rows, warnings take the filename's place, never transport
	// state or controls. Reserve the same rows across play/pause cycles.
	warn := p.practiceWarning(v)
	if p.height > 10 {
		lines = append(lines, m.name)
	} else if warn == "" {
		warn = m.name
	}
	lines = append(lines, warn)
	if p.height >= 14 {
		cursor, bar := practiceTimeline(w, pos, m.track.Len(), s)
		lines = append(lines, cursor, bar)
	}
	lines = append(lines,
		fmt.Sprintf("A %s B %s %s z/x %+dst", frameTime(s.A), frameTime(s.B), on(s.Loop), s.Transpose),
		fmt.Sprintf("%d%% +%d%%/lap  [] %d BPM  Count %s", speed, s.Step, s.BPM, on(s.CountIn)),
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
		lines = append(lines, strings.Join(slots, "  ")+"  Del Clear", fmt.Sprintf("c Count h %s  g Step t %d%%  s Save", m.meter(), s.Goal()))
	} else {
		lines = append(lines, "←→ Seek  a b Mark  l Loop  Home A", "- + Speed  o Open  s Save  v Takes")
	}
	if p.height >= 15 {
		lines = append(lines, "Shift+←→ 0.1s   PgUp/PgDn 10s")
	}
	if p.height >= 12 {
		lines = append(lines, "Ctrl+Z Undo  Ctrl+Y Redo · mutes")
	}
	transport := "Space Play"
	switch {
	case p.muted:
		transport = "u Live → Space"
	case v.Paused:
		transport = "Space Resume"
	case v.Playing:
		transport = "Space Pause"
	case m.job != nil:
		transport = "Preparing"
	}
	lines = append(lines, transport+"  m Mute  Esc Back  ?")
	if hint == "" {
		hint = "d Delay fixed · r Reset loop"
		if s.FollowDelay {
			hint = practiceDelayHint(p.controls.Settings().FX.Delay, s.BPM*speed, p.controls.DelayTempo(), v.Playing && !v.Paused)
		}
	}
	return append(lines, hint)
}

func practiceLevels(guitar, track int, m practice.MixStatus) string {
	switch {
	case m.LowerGuitar:
		return fmt.Sprintf("↑↓G%+d ,.T%+d dB · Lower guitar", guitar, track)
	case m.Frames > 0 && m.TrackDB < track:
		return fmt.Sprintf("↑↓G%+d ,.T%+d %d%% free · Try T%+ddB", guitar, track, m.FreePercent, m.TrackDB)
	case m.Frames > 0:
		return fmt.Sprintf("↑↓G%+d ,.T%+d dB · %d%% free", guitar, track, m.FreePercent)
	default:
		return fmt.Sprintf("↑↓ Guitar %+d dB  , . Track %+d dB", guitar, track)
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
