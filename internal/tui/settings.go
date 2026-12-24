package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/library"
)

// Only single-key Amp actions are configurable. Transport, function keys,
// editor navigation and text fields keep their original meanings.
const remappable = "opncbjx"
const spareKeys = "fhly;"

var bindingNames = []string{"Tones", "Pedal", "Amp model", "Cab IR", "Bypass", "Tone Down", "Mix"}

type displayPreferences struct {
	Theme         string
	Density       string
	SimpleMeters  bool
	HideShortcuts bool
	HideChanges   bool
	Keys          string
}

type settingsPanel struct {
	draft   displayOptions
	row     int
	capture bool
	hint    string
}

func (d displayOptions) bindings() string {
	if d.keys == "" {
		return remappable
	}
	return d.keys
}

func (d displayOptions) bound(key string) string {
	i := strings.Index(remappable, key)
	if len(key) != 1 || i < 0 {
		return key
	}
	return d.bindings()[i : i+1]
}

func (d displayOptions) resolve(key string) string {
	if len(key) != 1 {
		return key
	}
	if i := strings.Index(d.bindings(), key); i >= 0 {
		return remappable[i : i+1]
	}
	if strings.Contains(remappable, key) {
		return ""
	}
	return key
}

func (p panel) hints(lines []string) []string {
	if p.page != 0 || p.display.bindings() == remappable {
		return lines
	}
	var pairs []string
	for _, k := range []string{"o Tones", "p Pedal", "n Amp", "n Add amp", "c Cab", "c Choose Cab", "x Mix", "x Done", "x /", "j Tone Down", "j↓"} {
		pairs = append(pairs, k, p.display.bound(k[:1])+k[1:])
	}
	replace := strings.NewReplacer(pairs...)
	for i, s := range lines {
		lines[i] = replace.Replace(s)
	}
	return lines
}

func (p panel) hint(s string) string { return p.hints([]string{s})[0] }

func validKeys(keys string) bool {
	if len(keys) != len(remappable) {
		return false
	}
	for _, key := range keys {
		if !strings.ContainsRune(remappable+spareKeys, key) || strings.Count(keys, string(key)) != 1 {
			return false
		}
	}
	return true
}

func (d displayOptions) save() error {
	if d.readOnly {
		return fmt.Errorf("Invalid display.json · not saved")
	}
	if !d.persist {
		return nil
	}
	return library.DisplaySettings.Save(displayPreferences{d.themeName(), d.densityName(), d.simple, d.hideKeys, d.hideChanges, d.bindings()})
}

func (p *panel) openSettings() {
	p.settings = &settingsPanel{draft: p.display}
}

const firstBinding = 5

func (p panel) settingsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := p.settings
	d := &s.draft
	k := shortcut(msg)
	if k == "ctrl+c" {
		p.settings = nil
		return p.requestQuit(true)
	}
	if k == "m" {
		p.muteFor("Settings")
		return p, nil
	}
	if k == "v" && !msg.IsRepeat && (p.take.Active || p.take.Preparing) {
		p.stopRecording()
		return p, nil
	}
	if msg.IsRepeat && k != "up" && k != "down" {
		return p, nil
	}
	s.hint = ""
	if d.readOnly && k != "esc" && k != "up" && k != "down" {
		return p, nil
	}
	if s.capture {
		if k == "esc" {
			s.capture = false
			return p, nil
		}
		if len(k) != 1 || !strings.Contains(remappable+spareKeys, k) {
			s.hint = "Reserved key · choose another"
			return p, nil
		}
		i := s.row - firstBinding
		keys := []byte(d.bindings())
		if other := strings.Index(string(keys), k); other >= 0 && other != i {
			s.hint = "Used by " + bindingNames[other]
			return p, nil
		}
		keys[i] = k[0]
		d.keys = string(keys)
		s.capture = false
		return p, nil
	}
	n := firstBinding + len(remappable)
	switch k {
	case "esc":
		p.settings = nil
	case "up":
		s.row = (s.row + n - 1) % n
	case "down", "tab":
		s.row = (s.row + 1) % n
	case "home":
		s.row = 0
	case "end":
		s.row = n - 1
	case "0":
		*d = displayOptions{persist: d.persist, readOnly: d.readOnly}
		s.hint = "Defaults · s Save / Esc Cancel"
	case "s":
		if err := d.save(); err != nil {
			s.hint = "Save failed · check display.json"
			return p, nil
		}
		p.display = *d
		p.settings = nil
		p.successNotice("Display and keys saved")
	case "left", "right", "enter":
		step := 1
		if k == "left" {
			step = -1
		}
		switch s.row {
		case 0:
			d.theme = (d.theme + step + len(themes)) % len(themes)
		case 1:
			d.density = (d.density + step + len(densities)) % len(densities)
		case 2:
			d.simple = !d.simple
		case 3:
			d.hideKeys = !d.hideKeys
		case 4:
			d.hideChanges = !d.hideChanges
		default:
			if !p.muted {
				s.hint = p.stopsREC("m Mute before assigning")
			} else if k == "enter" {
				s.capture = true
			}
		}
	}
	return p, nil
}

func (p panel) settingsLines(w int, state string) []string {
	s := p.settings
	d := s.draft
	meter := "Detailed"
	if d.simple {
		meter = "Simple"
	}
	lines := []string{"SETTINGS   " + state + "   Ctrl+G"}
	lines = append(lines, p.recordingLines(w)...)
	if clip := p.clipHint(); clip != "" {
		lines = append(lines, "CLIP "+clip)
	}
	rows := []string{"Theme             " + d.themeName(), "Density           " + d.densityName(), "Meters            " + meter, "Sound shortcuts   " + on(!d.hideKeys), "Changes           " + on(!d.hideChanges)}
	for i, name := range bindingNames {
		rows = append(rows, fmt.Sprintf("%-17s [%c]", name, d.bindings()[i]))
	}
	hint := "↑↓ Select   ←→ Change   Enter Bind"
	if s.capture {
		hint = "Choose " + remappable + spareKeys + "  Esc Back"
	}
	if s.hint != "" {
		hint = s.hint
	}
	if d.readOnly {
		hint = "Invalid display.json · read only"
	}
	n := min(len(rows), p.height-len(lines)-2)
	start := min(max(0, s.row-n/2), len(rows)-n)
	for i := start; i < start+n; i++ {
		if i == s.row {
			lines = append(lines, focus.Render("› "+rows[i]))
		} else {
			lines = append(lines, "  "+rows[i])
		}
	}
	footer := "s Save   0 Defaults   Esc Cancel"
	if s.capture {
		footer = "m Mute   Esc Cancel key"
	}
	if d.readOnly {
		footer = "↑↓ Inspect   Esc Back"
	}
	return append(lines, hint, footer)
}
