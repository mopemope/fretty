package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

func (p panel) canPerform() bool {
	b := p.browser
	return b != nil && !b.session.Offline && p.rig != nil && p.page == 0 && p.canNavigate() &&
		!p.menuOpen && p.rigSlots == nil && p.rhythm == nil && p.pendingInput == nil &&
		p.chooser == nil && p.confirm == nil && p.tone == nil && !p.stageMix.active
}

func (p panel) rigRef() library.RigRef {
	return library.Reference(p.rigSource.RigPath, p.rigSource.RigHash)
}

func (p panel) savedChain() bool {
	e, status := p.browser.session.ResolveRig(p.rigRef())
	return status == library.RigSlotReady && e.MatchesChain(p.rig)
}

func (p panel) currentScene(name string) library.Scene {
	return library.Scene{Name: name, Input: p.input, Output: p.output, Edit: p.controls.Settings()}
}

func (p panel) playShow(w int) []string {
	s := p.browser.session
	bank, _ := s.Show.Bank(p.rigRef())
	var lines, slots []string
	if bank.Count == len(p.rig.Blocks) && bank.Chain == library.SceneChain(p.rig) {
		for i, v := range bank.Slots {
			if v != nil {
				slots = append(slots, fmt.Sprintf("F%d %s", i+7, ansi.Truncate(cleanLabel(v.Name), (w-4)/3-3, "…")))
			}
		}
	}
	if len(slots) > 0 {
		lines = append(lines, strings.Join(slots, "  "))
	}
	if n := len(s.Show.Songs); n > 1 && !p.take.Busy() {
		lines = append(lines, "Ctrl+→ Next  "+cleanLabel(s.Show.Songs[s.SongIndex%n].Name))
	}
	return lines
}

func (p panel) songStatus() string {
	s := p.browser.session
	if len(s.Show.Banks) == 0 && s.SongIndex == 0 {
		return ""
	}
	status := ""
	if i := s.SongIndex; i > 0 && i <= len(s.Show.Songs) && s.Show.Songs[i-1].Rig == p.rigRef() {
		status = fmt.Sprintf("%d/%d %s", i, len(s.Show.Songs), s.Show.Songs[i-1].Name)
	}
	if i := p.sceneIndex(); i > 0 {
		b, _ := s.Show.Bank(p.rigRef())
		if status != "" {
			status += " · "
		}
		status += fmt.Sprintf("%c %s", 'A'+i-1, b.Slots[i-1].Name)
	}
	return status
}

func (p panel) sceneIndex() int {
	b, _ := p.browser.session.Show.Bank(p.rigRef())
	if b.Count == 0 || b.Chain != library.SceneChain(p.rig) {
		return 0
	}
	for i, v := range b.Slots {
		if v != nil && *v == p.currentScene(v.Name) {
			return i + 1
		}
	}
	return 0
}

func (p panel) recallScene(index int) panel {
	bank, _ := p.browser.session.Show.Bank(p.rigRef())
	v := bank.Slots[index]
	if v == nil {
		p.saveNotice = fmt.Sprintf("Scene %c empty · F6", 'A'+index)
		return p
	}
	if bank.Chain != library.SceneChain(p.rig) || bank.Count != len(p.rig.Blocks) {
		p.saveNotice = "Scene chain changed"
		return p
	}
	// Publish the stage snapshot and both gains together. The automatic
	// trim guard can reject a switch while live.
	before := p.ampState()
	if err := p.controls.UpdateEffectsAndGains(v.Edit, v.Input, v.Output); err != nil {
		p.failureNotice(err.Error())
		return p
	}
	p.input, p.output = v.Input, v.Output
	p.edits.interrupt()
	p.remember(before)
	p.edits.held = false
	p.saveNotice = fmt.Sprintf("Scene %c · %s", 'A'+index, v.Name)
	return p
}

func (p *panel) captureScene(index int, name string) {
	s := p.browser.session
	ref := p.rigRef()
	if !p.savedChain() {
		p.show.hint = "Save and scan this Rig first"
		return
	}
	show := s.Show
	bank, i := show.Bank(ref)
	chain := library.SceneChain(p.rig)
	if i >= 0 && bank.Chain != chain {
		p.show.hint = "Chain changed · save a new Rig"
		return
	}
	bank.Count, bank.Chain = len(p.rig.Blocks), chain
	bank.Slots[index] = new(p.currentScene(name))
	show.Banks = slices.Clone(show.Banks)
	if i < 0 {
		show.Banks = append(show.Banks, bank)
	} else {
		show.Banks[i] = bank
	}
	p.saveShow(show)
}

func (p *panel) startSong(index int) {
	s := p.browser.session
	song := s.Show.Songs[index]
	if p.practice != nil {
		p.practice = &practicePanel{player: p.practice.player}
	}
	s.SongIndex = index + 1
	p.cacheNextRig()
	p.click.BPM = song.BPM
	p.syncRhythm()
	p.tunerDisplay = tunerDisplay{set: song.Tuning, target: guide}
	p.saveNotice = fmt.Sprintf("%d · %s · %d BPM · %s", index+1, song.Name, song.BPM, tunings[song.Tuning].name)
}

func (p panel) stepSong(delta int) (tea.Model, tea.Cmd) {
	s := p.browser.session
	if len(s.Show.Songs) == 0 {
		p.saveNotice = "Setlist empty · F6"
		return p, nil
	}
	i := s.SongIndex - 1
	if i < 0 && delta < 0 {
		i = 0
	}
	return p.recallSong((i + delta + len(s.Show.Songs)) % len(s.Show.Songs))
}

// A scene captures the active gain pair only.
func (p panel) canLeaveSound() bool {
	if !p.ampUnsaved() {
		return true
	}
	if p.chainChanged || p.sceneIndex() == 0 {
		return false
	}
	b := p.baseline
	_, initial := gainPairs(b.input, b.output, b.memory)
	i := 2
	if p.memoryB {
		i = 0
	}
	return p.otherInput == initial[i] && p.otherOutput == initial[i+1]
}

func (p panel) recallSong(index int) (tea.Model, tea.Cmd) {
	s := p.browser.session
	song := s.Show.Songs[index]
	if p.take.Busy() {
		p.saveNotice = recordingBlocked
		return p, nil
	}
	target, status := s.ResolveRig(song.Rig)
	if status != library.RigSlotReady {
		p.saveNotice = "Song Rig " + string(status)
		return p, nil
	}
	bank, _ := s.Show.Bank(song.Rig)
	if song.Scene > 0 && bank.Slots[song.Scene-1] == nil {
		p.saveNotice = "Song scene missing"
		return p, nil
	}
	if song.Scene > 0 && p.rigRef() == song.Rig && bank.Chain == library.SceneChain(p.rig) {
		return p.guardPractice("Load song", func(p panel) (tea.Model, tea.Cmd) {
			p = p.recallScene(song.Scene - 1)
			if *bank.Slots[song.Scene-1] == p.currentScene(bank.Slots[song.Scene-1].Name) {
				p.startSong(index)
			}
			return p, nil
		})
	}
	// Only leave edits behind if the exact sound was captured as a scene.
	if !p.canLeaveSound() {
		p.saveNotice = "Save edits or store a scene first"
		return p, nil
	}
	if p.clicking && s.Evaluate == nil {
		p.saveNotice = keepRhythmNotice
		return p, nil
	}
	p.openLibrary(true)
	req := p.browser.beginRequest("p", &target)
	original := p.browser.original
	return p.switchWorker("p", nil, req, original, func(result *libraryResult) (config.Preset, error) {
		d := library.Draft{Preset: original}
		if err := d.Apply("enter", target); err != nil {
			return config.Preset{}, err
		}
		q := d.Preset
		if song.Scene > 0 {
			if bank.Count != len(q.Rig.Blocks) || bank.Chain != library.SceneChain(q.Rig) {
				return config.Preset{}, fmt.Errorf("Song scene chain changed")
			}
			scene := bank.Slots[song.Scene-1]
			library.ApplyRigSettings(q.Rig, scene.Edit)
			q.InputDB, q.OutputDB = scene.Input, scene.Output
		}
		result.song = index + 1
		return q, nil
	}, "")
}
