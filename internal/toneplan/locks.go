package toneplan

import (
	"encoding/json/v2"
	"slices"
	"strings"
)

// Locks belong to one adjustment request. They never alter plan history.
type Locks []string

func LockChoices() []string {
	return append(RefineFields(), "drive", "tremolo", "compressor", "chorus", "delay", "room")
}

func (l *Locks) UnmarshalJSON(data []byte) error {
	return l.decode(data, LockChoices())
}

// Only matching can adjust independent amp controls.
type matchLocks Locks

func MatchLockChoices() []string {
	return append(LockChoices(), "gain_db", "presence_db", "resonance_db")
}

func (l *matchLocks) UnmarshalJSON(data []byte) error {
	return (*Locks)(l).decode(data, MatchLockChoices())
}

func (l *Locks) decode(data []byte, choices []string) error {
	var names []string
	if json.Unmarshal(data, &names) != nil || names == nil || len(names) > len(choices) {
		return Invalid
	}
	for i, name := range names {
		if !slices.Contains(choices, name) || slices.Contains(names[:i], name) {
			return Invalid
		}
	}
	*l = names
	return nil
}

func lockedControl(name string) Result {
	return Result{Version: 1, Code: "locked_control", Hints: []string{"The requested change conflicts with locked " + name + ". Keep it fixed and clarify the request before retrying."}}
}

func (l Locks) conflict(control string) string {
	name, _, _ := strings.Cut(control, ".")
	if slices.Contains(l, name) {
		return name
	}
	if s, ok := shapes[control]; ok {
		for _, axis := range []struct {
			name  string
			delta int
		}{{"amp_gain_db", s.gain}, {"bass_db", s.bass}, {"middle_db", s.middle}, {"treble_db", s.treble}} {
			if axis.delta != 0 && slices.Contains(l, axis.name) {
				return axis.name
			}
		}
	}
	return ""
}

// Restore complete groups for automatic suggestions. Explicit variants
// are complete replacements, so a conflicting request must be rejected.
func (l Locks) preserve(original Effects, next *Effects) string {
	first := ""
	for _, name := range l {
		before := *next
		switch name {
		case "drive":
			next.Drive = original.Drive
		case "tremolo":
			next.Tremolo = original.Tremolo
		case "compressor":
			next.Compressor = original.Compressor
		case "delay":
			next.Delay = original.Delay
		case "chorus":
			next.Chorus = original.Chorus
		case "room":
			next.Room = original.Room
		}
		if first == "" && before != *next {
			first = name
		}
	}
	return first
}
