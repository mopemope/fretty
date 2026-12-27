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

// MaxInputChannels is the capture channel limit for a live route.
const MaxInputChannels = 32

// ValidateInputChannel checks the index without querying the source.
func (a Audio) ValidateInputChannel() error {
	if a.InputChannel < 0 || a.InputChannel >= MaxInputChannels {
		return fmt.Errorf("audio.input_channel: choose a zero-based index from 0 to %d", MaxInputChannels-1)
	}
	return nil
}

// ValidatePlayback checks the offline requirements for live device selection.
func (a Audio) ValidatePlayback() error {
	return errors.Join(a.ValidateDeviceNames(), a.ValidateInputChannel())
}

// ValidateDeviceNames reports problems with both PulseAudio names together.
func (a Audio) ValidateDeviceNames() error {
	var problems []error
	if err := ValidatePulseName(a.InputDevice); err != nil {
		problems = append(problems, fmt.Errorf("audio.input_device: %w (pactl list sources)", err))
	}
	if err := ValidatePulseName(a.OutputDevice); err != nil {
		problems = append(problems, fmt.Errorf("audio.output_device: %w (pactl list sinks)", err))
	}
	return errors.Join(problems...)
}
