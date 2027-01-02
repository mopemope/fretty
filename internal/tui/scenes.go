package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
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
	if b.Count == 0 || b.Count != len(p.rig.Blocks) || b.Chain != library.SceneChain(p.rig) {
		return 0
	}
	current := p.controls.Settings()
	for i, v := range b.Slots {
		if v != nil && v.Input == p.input && v.Output == p.output &&
			b.CheckSlot(i, p.rig.Blocks) == nil && current == v.EditFor(current) {
			return i + 1
		}
	}
	return 0
}

func (p panel) recallScene(index int) panel {
	p.applyScene(index)
	return p
}

func (p *panel) applyScene(index int) bool {
	bank, _ := p.browser.session.Show.Bank(p.rigRef())
	v := bank.Slots[index]
	if v == nil {
		p.saveNotice = fmt.Sprintf("Scene %c empty · F6", 'A'+index)
		return false
	}
	if bank.Chain != library.SceneChain(p.rig) {
		p.saveNotice = "Scene chain changed"
		return false
	}
	if err := bank.CheckSlot(index, p.rig.Blocks); err != nil {
		p.saveNotice = err.Error()
		return false
	}
	// Publish the stage snapshot and both gains together. The automatic
	// trim guard can reject a switch while live.
	before := p.ampState()
	if err := p.controls.UpdateEffectsAndGains(v.EditFor(before.edit), v.Input, v.Output); err != nil {
		p.failureNotice(err.Error())
		return false
	}
	p.input, p.output = v.Input, v.Output
	p.edits.interrupt()
	p.remember(before)
	p.edits.held = false
	p.saveNotice = fmt.Sprintf("Scene %c · %s", 'A'+index, v.Name)
	return true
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
	scene := &library.Scene{Name: name, Input: p.input, Output: p.output, Edit: p.controls.Settings()}
	scene.Edit = scene.EditFor(dsp.Edit{})
	bank.Slots[index] = scene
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

func (p panel) leaveSoundWarning() string {
	e, status := p.browser.session.ResolveRig(p.rigRef())
	if status != library.RigSlotReady {
		if p.ampUnsaved() {
			return "Save edits before loading a song"
		}
		return ""
	}
	if !e.MatchesChain(p.rig) {
		return "Chain changed · save a new Rig"
	}
	current := p.currentPreset()
	sameSlot, sameInactive := e.CompareGainMemory(current)
	if !sameInactive {
		return "Gain A/B changed · save Rig first"
	}
	// Without a scene, matching A's sound does not save an edit to B.
	if p.sceneIndex() == 0 && (!sameSlot || !e.MatchesSound(current.Rig, p.input, p.output)) {
		return "Save edits or store a scene first"
	}
	return ""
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
	if song.SceneInPlace(p.rigRef(), p.rig, bank.Chain) {
		return p.guardPractice("Load song", func(p panel) (tea.Model, tea.Cmd) {
			if p.applyScene(song.Scene - 1) {
				p.startSong(index)
			}
			return p, nil
		})
	}
	// Only leave edits behind if the exact sound was captured as a scene.
	if warning := p.leaveSoundWarning(); warning != "" {
		p.saveNotice = warning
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
			if bank.Chain != library.SceneChain(q.Rig) {
				return config.Preset{}, fmt.Errorf("Song scene chain changed")
			}
			// Match the pinned Rig before scene edits, just as in-place recall does.
			result.sceneBase = &d.Preset
			q = library.Clone(q)
			if err := bank.ApplyTo(song.Scene-1, &q); err != nil {
				return config.Preset{}, err
			}
		}
		result.song = index + 1
		result.songBPM = song.BPM
		return q, nil
	}, "")
}
