package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

const (
	scenesTab = iota
	songsTab
	learnTab
)

type showCheck struct {
	cancel  context.CancelFunc
	results []library.SongCheck
}
type showChecked struct {
	check   *showCheck
	results []library.SongCheck
}

type showMenu struct {
	check                       *showCheck
	newSong                     library.Song // keep the selected scene if a pedal is released while typing
	tab, row                    int
	hint, confirm, naming, text string
	input                       fieldInput
	learning                    bool
	learned                     *midiEvent
}

func (p *panel) closeShow() {
	if p.show != nil && p.show.check != nil {
		p.show.check.cancel()
	}
	p.show = nil
}

func (p *panel) saveShow(next library.Show) bool {
	if !p.muted {
		p.show.hint = "m Mute before editing"
		return false
	}
	if err := p.browser.session.SaveShow(next); err != nil {
		p.show.hint = "Save failed: " + err.Error()
		return false
	}
	if p.show.tab == learnTab {
		p.outputPedal = outputPedal{}
	}
	p.cacheNextRig()
	p.show.hint = "Saved locally"
	return true
}

func (p panel) showKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m, s := p.show, p.browser.session
	k := msg.Keystroke()
	if m.check != nil {
		switch k {
		case "esc", "f6", "ctrl+c":
			m.check.cancel()
			m.check = nil
			if k == "ctrl+c" {
				return p.quitAmp()
			}
			return p, nil
		case "up", "down", "home", "end":
			// Use the normal setlist navigation below.
		default:
			return p, nil
		}
	}
	if k == "ctrl+c" {
		return p.quitAmp()
	}
	if m.naming != "" {
		switch k {
		case "esc":
			m.naming, m.hint = "", ""
		case "enter":
			name := strings.TrimSpace(m.text)
			if name == "" {
				m.hint = "Enter a name"
				return p, nil
			}
			if m.tab == scenesTab {
				p.captureScene(m.row, name)
			} else {
				p.nameSong(name)
			}
			m.naming = ""
		default:
			m.text, m.hint = m.input.editName(m.text, msg)
		}
		return p, nil
	}
	if k == "m" {
		p.mute(true)
		return p, nil
	}
	if msg.IsRepeat && k != "down" && k != "up" && k != "left" && k != "right" {
		return p, nil
	}
	m.hint = ""
	if m.confirm != "" || m.learning {
		if k == "y" && m.confirm != "" {
			switch m.confirm {
			case "Replace scene":
				m.naming, m.text, m.input = "Scene", "", fieldInput{}
			case "Delete":
				p.deleteShowItem()
			default:
				if m.learned != nil {
					p.bindMIDI(*m.learned)
				}
			}
		} else if k != "esc" && k != "n" {
			return p, nil
		}
		m.confirm, m.learning, m.learned = "", false, nil
		return p, nil
	}
	count := []int{3, len(s.Show.Songs), len(learnActions) + len(s.Show.Programs)}[m.tab]
	switch k {
	case "esc", "f6":
		p.closeShow()
	case "q":
		p.closeShow()
		return p.requestQuit(false)
	case "tab", "shift+tab":
		step := 1
		if k == "shift+tab" {
			step = 2
		}
		m.tab, m.row = (m.tab+step)%3, 0
		if m.tab == songsTab {
			m.row = max(0, s.SongIndex-1)
		}
	case "down", "up":
		if count > 0 {
			step := 1
			if k == "up" {
				step = -1
			}
			m.row = (m.row + step + count) % count
		}
	case "home":
		m.row = 0
	case "end":
		m.row = max(0, count-1)
	default:
		if k == "enter" && m.tab != learnTab && count > 0 {
			p.closeShow()
			if m.tab == songsTab {
				return p.recallSong(m.row)
			}
			return p.recallScene(m.row), nil
		}
		if !p.muted {
			m.hint = "m Mute before editing"
			return p, nil
		}
		if s.ShowError != nil {
			m.hint = "Cannot edit unreadable show"
			return p, nil
		}
		if m.tab == learnTab && p.holdsSwitch() {
			m.hint = "Release pedals first"
			return p, nil
		}
		editingPracticeSong := m.tab == songsTab && m.row+1 == s.SongIndex && p.practiceUnsaved() && p.practice.song != nil
		if k == "delete" && count > 0 {
			if editingPracticeSong {
				return p.guardPractice("Continue to song deletion", func(p panel) (tea.Model, tea.Cmd) {
					p.show.confirm = "Delete"
					return p, nil
				})
			}
			m.confirm = "Delete"
			return p, nil
		}
		switch m.tab {
		case scenesTab:
			if k == "s" {
				b, _ := s.Show.Bank(p.rigRef())
				if b.Slots[m.row] != nil {
					m.confirm = "Replace scene"
				} else {
					m.naming, m.text, m.input = "Scene", "", fieldInput{}
				}
			}
		case songsTab:
			if k == "c" && count > 0 {
				parent := p.scanCtx
				if parent == nil {
					parent = context.Background()
				}
				ctx, cancel := context.WithCancel(parent)
				check := &showCheck{cancel: cancel}
				m.check = check
				run := s.SetlistCheck()
				return p, func() tea.Msg {
					defer cancel()
					return showChecked{check, run(ctx)}
				}
			}
			if (k == "left" || k == "right") && editingPracticeSong {
				return p.guardPractice("Change song BPM", func(p panel) (tea.Model, tea.Cmd) {
					p.editSong(k)
					return p, nil
				})
			}
			p.editSong(k)
		case learnTab:
			p.learnKey(shortcut(msg))
		}
	}
	return p, nil
}

func (p *panel) deleteShowItem() {
	defer p.syncPracticeSong()
	s, m := p.browser.session, p.show
	v := s.Show
	switch m.tab {
	case scenesTab:
		b, i := v.Bank(p.rigRef())
		if i < 0 || b.Slots[m.row] == nil {
			return
		}
		for _, song := range v.Songs {
			if song.Rig == b.Rig && song.Scene == m.row+1 {
				m.hint = "Scene used by " + song.Name
				return
			}
		}
		b.Slots[m.row] = nil
		v.Banks = slices.Clone(v.Banks)
		v.Banks[i] = b
		if b.Slots == ([3]*library.Scene{}) {
			v.Banks = slices.Delete(v.Banks, i, i+1)
		}
	case songsTab:
		v.Songs = slices.Delete(slices.Clone(v.Songs), m.row, m.row+1)
		if p.saveShow(v) {
			if s.SongIndex == m.row+1 {
				s.SongIndex = 0
			} else if s.SongIndex > m.row+1 {
				s.SongIndex--
			}
			p.cacheNextRig()
			m.row = max(0, min(m.row, len(v.Songs)-1))
		}
		return
	case learnTab:
		if i := m.row - len(learnActions); i >= 0 {
			v.Programs = slices.Delete(slices.Clone(v.Programs), i, i+1)
			if p.saveShow(v) {
				m.row = min(m.row, len(learnActions)+len(v.Programs)-1)
			}
			return
		}
		_, i := v.Binding(learnActions[m.row])
		if i < 0 {
			return
		}
		v.Bindings = slices.Delete(slices.Clone(v.Bindings), i, i+1)
	}
	if p.saveShow(v) && m.tab == learnTab {
		p.ccAccepted = [128]bool{}
	}
}

func (p *panel) nameSong(name string) {
	defer p.syncPracticeSong()
	s, m := p.browser.session, p.show
	v := s.Show
	v.Songs = slices.Clone(v.Songs)
	row := m.row
	if m.naming == "New song" {
		row = len(v.Songs)
		v.Songs = append(v.Songs, m.newSong)
	}
	v.Songs[row].Name = name
	if p.saveShow(v) {
		m.row = row
	}
}

func (p *panel) editSong(k string) {
	defer p.syncPracticeSong()
	s, m := p.browser.session, p.show
	if k == "a" {
		if !p.savedChain() {
			m.hint = "Save and scan this Rig first"
			return
		}
		entry, _ := s.ResolveRig(p.rigRef())
		scene := p.sceneIndex()
		if scene == 0 && !entry.MatchesSound(p.currentPreset().Rig, p.input, p.output) {
			m.hint = "Store a scene first"
			return
		}
		m.newSong = library.Song{Rig: p.rigRef(), BPM: p.click.BPM, Tuning: p.tuningSet(), Scene: scene}
		m.naming, m.text, m.input = "New song", "", fieldInput{}
		return
	}
	v := s.Show
	if len(v.Songs) == 0 {
		return
	}
	v.Songs = slices.Clone(v.Songs)
	x := &v.Songs[m.row]
	switch k {
	case "r":
		m.naming, m.text, m.input = "Rename", x.Name, fieldInput{}
		return
	case "left":
		x.BPM = max(dsp.MinBPM, x.BPM-1)
	case "right":
		x.BPM = min(dsp.MaxBPM, x.BPM+1)
	case "t":
		x.Tuning = (x.Tuning + 1) % len(tunings)
	case "s":
		b, _ := v.Bank(x.Rig)
		for {
			x.Scene = (x.Scene + 1) % 4
			if x.Scene == 0 || b.Slots[x.Scene-1] != nil {
				break
			}
		}
	case "[", "]":
		j := m.row - 1
		if k == "]" {
			j = m.row + 1
		}
		if j < 0 || j >= len(v.Songs) {
			return
		}
		v.Songs[m.row], v.Songs[j] = v.Songs[j], v.Songs[m.row]
		if p.saveShow(v) {
			if s.SongIndex == m.row+1 {
				s.SongIndex = j + 1
			} else if s.SongIndex == j+1 {
				s.SongIndex = m.row + 1
			}
			p.cacheNextRig()
			m.row = j
		}
		return
	default:
		return
	}
	p.saveShow(v)
}

func (p panel) showLines(state string) []string {
	m, s := p.show, p.browser.session
	title := []string{"Scenes", "Setlist", "MIDI Learn"}[m.tab]
	header := title + "   Tab Next   " + state
	w := p.contentWidth()
	if p.levelWarning().short() != "" && w < 48 {
		header = title + "  " + state
	}
	lines := []string{p.warningTitle(header, w)}
	if m.check != nil {
		lines[0] = p.warningTitle("Setlist check  "+state, w)
		if m.check.results == nil {
			return append(lines, "Checking setlist…", "Esc Cancel")
		}
		passed := 0
		for _, song := range m.check.results {
			if song.Err == nil {
				passed++
			}
		}
		total := len(m.check.results)
		lines = append(lines, fmt.Sprintf("References · %d/%d OK", passed, total))
		count := min(total, max(1, p.height-7), 9)
		start := min(max(0, m.row-count/2), total-count)
		for i := start; i < start+count; i++ {
			label := "OK"
			if m.check.results[i].Err != nil {
				label = "!"
			}
			mark := " "
			if i == m.row {
				mark = "›"
			}
			lines = append(lines, fmt.Sprintf("%s %d %s  %s", mark, i+1, label, cleanLabel(m.check.results[i].Name)))
		}
		if err := m.check.results[m.row].Err; err != nil {
			lines = append(lines, cleanLabel(err.Error()))
		}
		return append(lines, "↑↓ Inspect   Esc Back")
	}
	if m.naming != "" {
		return append(lines, m.naming+" name", m.input.view(m.text, w), m.hint, "Enter Save   Esc Cancel")
	}
	switch m.tab {
	case scenesTab:
		bank, _ := s.Show.Bank(p.rigRef())
		active := p.sceneIndex()
		for i, v := range bank.Slots {
			label := "Empty"
			if v != nil {
				label = v.Name
			}
			mark := " "
			if i == m.row {
				mark = "›"
			}
			live := " "
			if active == i+1 {
				live = "*"
			}
			lines = append(lines, fmt.Sprintf("%s F%d  %c %s %s", mark, i+7, 'A'+i, live, label))
		}
		lines = append(lines, "↑↓ Pick   Enter Recall", "s Store current   Del Clear")
	case songsTab:
		if len(s.Show.Songs) == 0 {
			lines = append(lines, "No songs · a Add current Rig")
		} else {
			x := s.Show.Songs[m.row]
			entry, status := s.ResolveRig(x.Rig)
			rig := string(status)
			if status == library.RigSlotReady {
				rig = entry.Name
			}
			count := min(len(s.Show.Songs), max(1, p.height-9), 9)
			start := min(max(0, m.row-count/2), len(s.Show.Songs)-count)
			for i := start; i < start+count; i++ {
				label := fmt.Sprintf("%d/%d  %s", i+1, len(s.Show.Songs), s.Show.Songs[i].Name)
				if i == m.row {
					label = focus.Render("› " + label)
				} else {
					label = "  " + label
				}
				lines = append(lines, label)
			}
			lines = append(lines,
				fmt.Sprintf("%s · %s", []string{"Rig", "Scene A", "Scene B", "Scene C"}[x.Scene], cleanLabel(rig)),
				fmt.Sprintf("%d BPM · %s", x.BPM, tunings[x.Tuning].name))
		}
		lines = append(lines, "↑↓ Pick  Enter Load  [ ] Move", "a Add  r Rename  Del Remove", "←→ BPM  s Scene  t Tuning  c Check")
	case learnTab:
		lines = append(lines, p.learnLines()...)
	}
	switch {
	case m.confirm != "":
		return append(lines, m.confirm+"?", "y Confirm   n / Esc Cancel")
	case m.learning:
		return append(lines, "Waiting for MIDI · Esc Cancel")
	case s.ShowError != nil:
		lines = append(lines, "Show unreadable · read only")
	case m.hint != "":
		lines = append(lines, m.hint)
	}
	return append(lines, "m Mute to edit   Esc Back")
}
