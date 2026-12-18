package config

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ValidatePulseName checks the name before it is copied into miniaudio's
// NUL-terminated char[256] PulseAudio ID. It does not query the server.
func ValidatePulseName(name string) error {
	switch name {
	case "YOUR_INPUT", "YOUR_OUTPUT":
		return errors.New("replace the template placeholder with the exact pactl Name")
	case "", "default":
		return errors.New("specify an explicit pactl Name")
	}
	if strings.ContainsRune(name, '@') {
		return errors.New("replace the PulseAudio alias with the exact pactl Name")
	}
	if name == "monitor" || strings.HasSuffix(name, ".monitor") {
		return errors.New("choose a device name other than a monitor source")
	}
	if len(name) >= 256 || strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}) {
		return errors.New("use the exact pactl Name without whitespace or control characters")
	}
	return nil
}

// ValidatePlayback checks fields that need explicit names for real playback.
func (a Audio) ValidatePlayback() error {
	var problems []error
	if err := ValidatePulseName(a.InputDevice); err != nil {
		problems = append(problems, fmt.Errorf("audio.input_device: %w (pactl list sources)", err))
	}
	if err := ValidatePulseName(a.OutputDevice); err != nil {
		problems = append(problems, fmt.Errorf("audio.output_device: %w (pactl list sinks)", err))
	}
	return errors.Join(problems...)
}
