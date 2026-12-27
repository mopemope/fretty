package tui

import (
	"errors"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

func (b *browser) draftState() library.DraftState {
	return library.DraftState{Draft: b.draft, Saved: b.savedPreset, BackupFailed: b.backupFailed}
}

func (b *browser) resumeDraft(state library.DraftState) {
	b.visible = true
	b.draft, b.savedPreset, b.backupFailed = state.Draft, state.Saved, state.BackupFailed
}

// A successful backup can be replaced while the candidate is playing.
func (b *browser) unbackedDraft() bool {
	d := b.session.SwitchDraft
	return d != nil && (d.BackupFailed || b.session.BackupChanged())
}

func (b *browser) resumeUnbackedDraft() {
	s := b.session
	if s.Return == nil {
		if b.unbackedDraft() {
			b.resumeDraft(*s.SwitchDraft)
			b.backupFailed = true
		}
		s.SwitchDraft = nil
	}
}

func (b *browser) offerRecovery() {
	b.backupFailed = false
	q, index, err := b.session.ReadBackup()
	if err != nil {
		b.status = "Draft load failed " + err.Error()
		return
	}
	if q.Rig == nil {
		return
	}
	q.Rig.FullScale = b.draft.Preset.Rig.FullScale
	b.recovery, b.recoveryIndex = q, index
	b.prompt = "Recover"
}

func (b *browser) recoverKey(key string) {
	switch key {
	case "y":
		b.draft.Change(b.recovery)
		b.draft.Index = b.recoveryIndex
	case "d":
	default:
		return
	}
	if key == "d" || !b.unsaved() {
		if err := b.session.ClearBackup(); errors.Is(err, library.ErrStateChanged) {
			b.prompt, b.status = "", "Draft changed on disk"
			b.recovery = config.Preset{}
			b.offerRecovery()
			return
		} else if err != nil {
			b.status = "Cannot delete draft " + err.Error()
			return
		}
	}
	b.prompt, b.status = "", ""
	b.recovery = config.Preset{}
}

// Edits replace immutable snapshots. Ignore navigation and intermediate input.
func (b *browser) trackDraft(before, saved config.Preset) {
	if before == b.draft.Preset && saved == b.savedPreset {
		return
	}
	var err error
	dirty := b.unsaved()
	if dirty {
		err = b.session.BackupDraft(&b.draft)
	} else {
		err = b.session.ClearBackup()
	}
	b.backupFailed = dirty && err != nil
	if errors.Is(err, library.ErrStateChanged) {
		if dirty {
			b.status = "Draft changed · no backup · s Save As"
		} else if b.status == "" {
			b.status = "Draft changed · disk copy untouched"
		}
	} else if err != nil {
		b.status = "Draft update failed " + err.Error()
	}
}
