package tui

import (
	"errors"
	"time"

	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/tuner"
)

func (p panel) tunerSettings() library.TunerPreferences {
	return library.TunerPreferences{A4: p.tunerA4, Set: p.set, Target: p.target, Silent: p.silentTuner, Compact: p.compactTuner}
}

func validTunerSettings(s library.TunerPreferences) bool {
	return s.A4 >= tuner.MinA4 && s.A4 <= tuner.MaxA4 && s.Set >= 0 && s.Set < len(tunings) && s.Target >= guide && s.Target <= dropD
}

func (p *panel) loadTunerSettings() {
	var s library.TunerPreferences
	if library.TunerSettings.Load(&s) == nil {
		p.restoreTunerSettings(s)
	}
}

func (p *panel) restoreTunerSettings(s library.TunerPreferences) {
	if validTunerSettings(s) {
		p.tunerA4, p.set, p.target = s.A4, s.Set, s.Target
		p.silentTuner, p.compactTuner = s.Silent, s.Compact
	}
}

func (p panel) silentLabel() string {
	if p.silentTuner {
		return "ON"
	}
	return "OFF"
}

func (p *panel) tunerSettingKey(key string) {
	switch key {
	case "z":
		p.silentTuner = !p.silentTuner
		if p.silentTuner && !p.muted {
			p.mute(true)
		}
		p.tunerNotice = "Mute on entry " + p.silentLabel()
	case "l":
		p.compactTuner = !p.compactTuner
		p.tunerNotice = "Layout Auto"
		if p.compactTuner {
			p.tunerNotice = "Layout Compact"
		}
	case "s":
		var s *library.TunerPreferences
		err := library.TunerSettings.Update(&s, func() error {
			if s != nil && !validTunerSettings(*s) {
				return errors.New("invalid tuner settings")
			}
			next := p.tunerSettings()
			s = &next
			return nil
		})
		p.tunerNotice = "Tuner settings saved"
		if err != nil {
			p.tunerNotice = "Cannot save tuner settings"
		}
	}
	p.tunerNoticeUntil = p.tunerNow().Add(2 * time.Second)
}
