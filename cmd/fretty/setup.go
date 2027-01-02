package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/charmbracelet/x/term"

	"github.com/mopemope/fretty/internal/config"
)

const (
	pactlTimeout  = 3 * time.Second
	pactlMaxSize  = 1 << 20
	setupFallback = "For manual setup, run fretty config init if needed and follow the README. For a silent demo, run fretty tui --demo."
	setupPlayback = "Turn the physical volume down and switch DIRECT MONITOR and LOOPBACK off.\nRun fretty tui. Verify Muted, silence and PRE input. Press u to listen, then m to mute."
)

var (
	errSetupCanceled = errors.New("Setup canceled")
	errPactlSize     = errors.New("pactl response exceeds the size limit")
)

type setupDevice struct {
	Name, Label string
	Channels    int
}

func terminalLabel(value string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return -1
		}
		return r
	}, value))
}

type pactlBuffer struct {
	data     bytes.Buffer
	limit    int
	exceeded bool
}

func (b *pactlBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.data.Len() {
		b.exceeded = true
		return 0, errPactlSize
	}
	return b.data.Write(p)
}

func listPactl(kind string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pactlTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pactl", "--format=json", "list", kind)
	// pactl can ask libpulse to autospawn a daemon if the existing server
	// is unavailable. Keep its normal server lookup and disable that launch.
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "PULSE_BINARY=/dev/null")
	cmd.WaitDelay = 250 * time.Millisecond
	out := &pactlBuffer{limit: pactlMaxSize}
	stderr := &pactlBuffer{limit: 1024}
	cmd.Stdout, cmd.Stderr = out, stderr
	err := cmd.Run()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil, errors.New("pactl was not found. Use PulseAudio 16 or newer for JSON output")
	case out.exceeded || stderr.exceeded:
		return nil, errPactlSize
	case ctx.Err() != nil:
		return nil, fmt.Errorf("Timed out listing %s with pactl", kind)
	case err != nil:
		reason := terminalLabel(stderr.data.String())
		if reason == "" {
			reason = terminalLabel(err.Error())
		}
		return nil, fmt.Errorf("pactl could not list %s as JSON: %s", kind, reason)
	}
	return out.data.Bytes(), nil
}

func setupDevices(kind string) ([]setupDevice, error) {
	data, err := listPactl(kind)
	if err != nil {
		return nil, err
	}
	return parseSetupDevices(data, kind)
}

func parseSetupDevices(data []byte, kind string) ([]setupDevice, error) {
	var entries []struct {
		Name        string  `json:"name"`
		Description string  `json:"description"`
		SampleSpec  string  `json:"sample_specification"`
		ChannelMap  string  `json:"channel_map"`
		Monitor     *string `json:"monitor_source"`
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '[' || json.Unmarshal(data, &entries) != nil {
		return nil, fmt.Errorf("pactl returned an invalid JSON %s list", kind)
	}
	var devices []setupDevice
	for _, entry := range entries {
		if config.ValidatePulseName(entry.Name) != nil {
			continue
		}
		// Sources name the sink they monitor, or have an empty string.
		// Sinks name their own monitor source even for physical outputs.
		if entry.Monitor == nil || kind == "sources" && *entry.Monitor != "" {
			continue
		}
		if kind == "sinks" && strings.TrimSpace(*entry.Monitor) == "" {
			continue
		}
		fields := strings.Fields(entry.SampleSpec)
		if len(fields) != 3 || !strings.HasSuffix(fields[1], "ch") || !strings.HasSuffix(fields[2], "Hz") {
			continue
		}
		if rate, err := strconv.ParseUint(strings.TrimSuffix(fields[2], "Hz"), 10, 32); err != nil || rate == 0 {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSuffix(fields[1], "ch"))
		channels := strings.Split(entry.ChannelMap, ",")
		if err != nil || n < 1 || n > config.MaxInputChannels || n != len(channels) {
			continue
		}
		if slices.ContainsFunc(channels, func(channel string) bool {
			return channel == "" || channel == "n/a" || channel != terminalLabel(channel)
		}) {
			continue
		}
		if kind == "sinks" && entry.ChannelMap != "front-left,front-right" {
			continue
		}
		devices = append(devices, setupDevice{entry.Name, terminalLabel(entry.Description), n})
	}
	if len(devices) == 0 {
		if kind == "sources" {
			return nil, errors.New("No eligible audio inputs. Connect an input with a known channel map and exclude monitor sources")
		}
		return nil, errors.New("No eligible stereo outputs. Connect a stereo output or check its profile manually")
	}
	return devices, nil
}

func runSetup(in *os.File, stdout, stderr io.Writer) int {
	err := setupTerminal(in, stdout)
	if errors.Is(err, errSetupCanceled) {
		fmt.Fprintln(stdout, "Setup canceled.")
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalLabel(err.Error()))
		fmt.Fprintln(stderr, setupFallback)
		return 1
	}
	return 0
}

func setupTerminal(in *os.File, stdout io.Writer) error {
	if runtime.GOOS != "linux" || !setupCGO {
		return errors.New("config setup requires Linux with cgo. On Linux, run make build-audio")
	}
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(in.Fd()) {
		return errors.New("config setup requires an interactive terminal on stdin and stdout")
	}
	setup, err := config.PrepareSetup()
	if err != nil {
		return err
	}
	inputs, err := setupDevices("sources")
	if err != nil {
		return err
	}
	outputs, err := setupDevices("sinks")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	audio, err := setupTerminalChoices(ctx, in, out, setup, inputs, outputs)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return errSetupCanceled
	}
	changed, err := setup.Save(ctx, audio)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return errSetupCanceled
		}
		return fmt.Errorf("Could not save configuration %q: %w", setup.Path, err)
	}
	switch {
	case !changed:
		fmt.Fprintf(out, "No changes to %q.\n", setup.Path)
	case setup.Current != nil:
		fmt.Fprintf(out, "Updated audio devices in %q. Other settings unchanged.\n%s\n", setup.Path, setupPlayback)
	default:
		fmt.Fprintf(out, "Saved BYPASS configuration to %q.\n%s\n", setup.Path, setupPlayback)
	}
	return nil
}

func setupTerminalChoices(ctx context.Context, in, out *os.File, setup config.Setup, inputs, outputs []setupDevice) (audio config.Audio, err error) {
	state, err := term.MakeRaw(in.Fd())
	if err != nil {
		return audio, err
	}
	defer func() { err = errors.Join(err, term.Restore(in.Fd(), state)) }()
	type selection struct {
		audio config.Audio
		err   error
	}
	done := make(chan selection, 1)
	// The CLI exits on cancellation, including when the terminal read is blocked.
	// This reader cannot publish a config, even if input arrives after a signal.
	go func() {
		audio, err := setupWizard(in, setupTerminalOutput{out}, setup, inputs, outputs)
		done <- selection{audio, err}
	}()
	select {
	case result := <-done:
		return result.audio, result.err
	case <-ctx.Done():
		return audio, errSetupCanceled
	}
}

// Raw terminal mode disables the terminal's newline translation.
type setupTerminalOutput struct{ io.Writer }

func (out setupTerminalOutput) Write(p []byte) (int, error) {
	if _, err := io.WriteString(out.Writer, strings.ReplaceAll(string(p), "\n", "\r\n")); err != nil {
		return 0, err
	}
	return len(p), nil
}

func setupWizard(in io.Reader, out io.Writer, setup config.Setup, inputs, outputs []setupDevice) (config.Audio, error) {
	terminal, _ := in.(*os.File)
	keys := &setupInput{reader: bufio.NewReader(in), terminal: terminal}
	inputLabels, outputLabels := deviceLabels(inputs), deviceLabels(outputs)
	currentInput, currentChannel, currentOutput := -1, -1, -1
	rate, frames, mode := config.DefaultSampleRateHz, config.DefaultBlockFrames, "BYPASS"
	if cfg := setup.Current; cfg != nil {
		currentInput = slices.IndexFunc(inputs, func(d setupDevice) bool { return d.Name == cfg.Audio.InputDevice })
		currentOutput = slices.IndexFunc(outputs, func(d setupDevice) bool { return d.Name == cfg.Audio.OutputDevice })
		currentChannel = cfg.Audio.InputChannel
		rate, frames = cfg.Audio.SampleRateHz, cfg.Audio.BlockFrames
		if cfg.ModelFile != "" {
			mode = "NAM"
		}
		var intro strings.Builder
		fmt.Fprintf(&intro, "Editing %q. Only audio devices and the input channel can change.\n", setup.Path)
		if currentInput < 0 {
			fmt.Fprintf(&intro, "Saved input %q is unavailable. Choose an input.\n", cfg.Audio.InputDevice)
		}
		if currentOutput < 0 {
			fmt.Fprintf(&intro, "Saved output %q is unavailable. Choose a stereo output.\n", cfg.Audio.OutputDevice)
		}
		if _, err := io.WriteString(out, intro.String()); err != nil {
			return config.Audio{}, err
		}
	}
selectDevices:
	for {
		input, err := setupSelect(keys, out, "Audio input", inputLabels, currentInput)
		if err != nil {
			return config.Audio{}, err
		}
		// PulseAudio can remap source positions for the capture stream, so list
		// the stream channel indices without borrowing names from the source map.
		channels := make([]string, inputs[input].Channels)
		for i := range channels {
			channels[i] = fmt.Sprintf("Channel %d (input_channel = %d)", i+1, i)
		}
		channel, err := setupSelect(keys, out, "Input channel", channels, currentChannel)
		if err != nil {
			return config.Audio{}, err
		}
		output, err := setupSelect(keys, out, "Stereo output", outputLabels, currentOutput)
		if err != nil {
			return config.Audio{}, err
		}
		audio := config.Audio{InputDevice: inputs[input].Name, InputChannel: channel, OutputDevice: outputs[output].Name}
		if err := audio.ValidatePlayback(); err != nil {
			return config.Audio{}, err
		}
		_, err = fmt.Fprintf(out, "\nReview & save\n  File %q\n  Input %s\n  Channel %d (input_channel = %d)\n  Output %s\n  %d Hz / %d frames / %s\n",
			setup.Path, inputLabels[input], channel+1, channel, outputLabels[output],
			rate, frames, mode)
		if err != nil {
			return config.Audio{}, err
		}
		if cfg := setup.Current; cfg != nil && cfg.Audio.AutoNAMDBu != nil && (input != currentInput || channel != currentChannel) {
			if _, err := fmt.Fprintf(out, "  Keeping auto_nam_dbu = %g. Check the calibration for this input and gain before playing.\n", *cfg.Audio.AutoNAMDBu); err != nil {
				return config.Audio{}, err
			}
		}
		for {
			if _, err := fmt.Fprint(out, "Enter to save, b + Enter to reselect devices, Esc to cancel: "); err != nil {
				return config.Audio{}, err
			}
			line, err := keys.line(out, -1, 0)
			if err != nil {
				return config.Audio{}, err
			}
			switch line {
			case "":
				return audio, nil
			case "b":
				continue selectDevices
			}
		}
	}
}

func deviceLabels(devices []setupDevice) []string {
	labels := make([]string, len(devices))
	for i, device := range devices {
		if device.Label == "" {
			labels[i] = device.Name
		} else {
			labels[i] = device.Label + " (" + device.Name + ")"
		}
	}
	return labels
}

func setupSelect(keys *setupInput, out io.Writer, title string, labels []string, current int) (int, error) {
	var menu strings.Builder
	fmt.Fprintf(&menu, "\n%s\n", title)
	for i, label := range labels {
		if i == current {
			label += " [current]"
		}
		fmt.Fprintf(&menu, "  %d. %s\n", i+1, label)
	}
	if _, err := io.WriteString(out, menu.String()); err != nil {
		return 0, err
	}
	keep := current >= 0 && current < len(labels)
	prompt := fmt.Sprintf("↑↓ or number (1–%d), then Enter. Esc cancels: ", len(labels))
	if keep {
		prompt = fmt.Sprintf("Enter to keep %d, or ↑↓ / number (1–%d) then Enter. Esc cancels: ", current+1, len(labels))
	}
	for {
		if _, err := io.WriteString(out, prompt); err != nil {
			return 0, err
		}
		value, err := keys.line(out, current, len(labels))
		if err != nil {
			return 0, err
		}
		if value == "" && keep {
			return current, nil
		}
		if n, err := strconv.Atoi(value); err == nil && n >= 1 && n <= len(labels) {
			return n - 1, nil
		}
		if _, err := fmt.Fprintf(out, "Invalid selection. Choose 1–%d.\n", len(labels)); err != nil {
			return 0, err
		}
	}
}

type setupInput struct {
	reader     *bufio.Reader
	terminal   *os.File
	previousCR bool
}

// CSI and SS3 cursor keys can span multiple reads. Bound the wait after
// ESC on a raw terminal so a lone ESC still cancels without another key.
func (keys *setupInput) arrow() (byte, error) {
	var seq [2]byte
	for i := range seq {
		if keys.reader.Buffered() == 0 && keys.terminal != nil {
			if err := waitSetupByte(keys.terminal); err != nil {
				return 0, err
			}
		}
		b, err := keys.reader.ReadByte()
		if errors.Is(err, io.EOF) {
			return 0, errSetupCanceled
		}
		if err != nil {
			return 0, err
		}
		if i == 0 && b != '[' && b != 'O' || i == 1 && (b < 'A' || b > 'D') {
			return 0, errSetupCanceled
		}
		seq[i] = b
	}
	return seq[1], nil
}

// The first arrow starts at the saved choice, or at the nearest end of
// the list when there is no current choice. Selection is still one-based.
func setupMove(line []byte, current, count int, down bool) string {
	n, _ := strconv.Atoi(string(line))
	if n < 1 || n > count {
		if current < 0 || current >= count {
			if down {
				return "1"
			}
			return strconv.Itoa(count)
		}
		n = current + 1
	}
	if down {
		return strconv.Itoa(min(count, n+1))
	}
	return strconv.Itoa(max(1, n-1))
}

func (keys *setupInput) line(out io.Writer, current, count int) (string, error) {
	review := count == 0
	var line []byte
	invalid, arrowChoice := false, false
	for {
		key, err := keys.reader.ReadByte()
		if errors.Is(err, io.EOF) || err == nil && (key == 3 || key == 4) {
			return "", errSetupCanceled
		}
		if err != nil {
			return "", err
		}
		// A CRLF from a terminal client confirms a single prompt.
		// After returning for CR, swallow its LF in the next prompt.
		if keys.previousCR && key == '\n' {
			keys.previousCR = false
			continue
		}
		keys.previousCR = key == '\r'
		var echo string
		switch {
		case key == 27:
			arrow, err := keys.arrow()
			if err != nil {
				return "", err
			}
			// An arrow at review must never turn into a blank confirmation.
			if review && !invalid {
				invalid = true
				if _, err := io.WriteString(out, "Press Enter to review again"); err != nil {
					return "", err
				}
				continue
			}
			if invalid || arrow == 'C' || arrow == 'D' {
				continue
			}
			choice := setupMove(line, current, count, arrow == 'B')
			echo = strings.Repeat("\b \b", len(line)) + choice
			line = []byte(choice)
			arrowChoice = true
		case key == '\r' || key == '\n':
			if _, err := io.WriteString(out, "\n"); err != nil {
				return "", err
			}
			if invalid {
				return "invalid", nil
			}
			return string(line), nil
		case key == '\b' || key == 127:
			arrowChoice = false
			if len(line) > 0 && !invalid {
				line = line[:len(line)-1]
				echo = "\b \b"
			}
		case (key >= '0' && key <= '9' || review && key == 'b') && len(line) < 10 && !invalid:
			if arrowChoice {
				echo = strings.Repeat("\b \b", len(line))
				line = nil
				arrowChoice = false
			}
			line = append(line, key)
			echo += string(key)
		default:
			invalid = true
		}
		if echo != "" {
			if _, err := io.WriteString(out, echo); err != nil {
				return "", err
			}
		}
	}
}
