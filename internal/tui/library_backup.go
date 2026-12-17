package tui

import "github.com/mopemope/fretty.go/internal/config"

func (b *browser) offerRecovery() {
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
		if err := b.session.ClearBackup(); err != nil {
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
	if b.unsaved() {
		err = b.session.BackupDraft(&b.draft)
	} else {
		err = b.session.ClearBackup()
	}
	if err != nil {
		b.status = "Draft update failed " + err.Error()
	}
}
