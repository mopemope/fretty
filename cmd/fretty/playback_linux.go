//go:build cgo

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"

	"github.com/mopemope/fretty/internal/audio"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/toneplan"
	"github.com/mopemope/fretty/internal/tui"
)

const setupCGO = true

func waitSetupByte(in *os.File) error {
	fds := []unix.PollFd{{Fd: int32(in.Fd()), Events: unix.POLLIN}}
	for {
		n, err := unix.Poll(fds, 150)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err == nil && n == 0 {
			return errSetupCanceled
		}
		return err
	}
}

// A terminal hangup must run the same shutdown as Ctrl+C so that a take is
// published and diagnostics and settings are written before exit. Notify
// would undo an inherited ignore, so leave SIGHUP alone under nohup.
func stopSignals() []os.Signal {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	return signals
}

func playback(cfg config.Config, w io.Writer, interactive bool, diagnostics string, prepared *dsp.Mono) error {
	if interactive {
		out, ok := w.(*os.File)
		if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
			return errors.New("tui requires a terminal on stdin and stdout")
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), stopSignals()...)
	defer cancel()
	return audio.Run(ctx, cfg, os.Stdin, w, interactive, diagnostics, prepared)
}

func playRecording(file, path string, w io.Writer) (err error) {
	out, ok := w.(*os.File)
	fd := os.Stdin.Fd()
	if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(fd) {
		return errors.New("recording play requires a terminal on stdin and stdout")
	}
	cfg, err := config.LoadResolved(path)
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), stopSignals()...)
	defer cancel()
	p, err := recording.OpenPlayer(file)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer term.Restore(fd, state)
	if _, err = fmt.Fprint(w, "\x1b[?1004h"); err != nil {
		return err
	}
	defer fmt.Fprint(w, "\x1b[?1004l")
	return audio.PlayTake(cfg.Audio, p, func() error {
		return takeControls(ctx, int(fd), w, cfg.Audio.OutputDevice, p)
	})
}

func takeControls(ctx context.Context, fd int, w io.Writer, sink string, p *recording.Player) error {
	defer p.Stop()
	prompted := false
	polls := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	var buf [64]byte
	for !p.Done() && ctx.Err() == nil {
		n, err := unix.Poll(polls, 10)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 {
			if !prompted && p.Ready() {
				if _, err := fmt.Fprintf(w, "Muted | Output %q | -18 dB | u play once, m stop, q quit\r\n", sink); err != nil {
					return err
				}
				prompted = true
			}
			continue
		}
		if polls[0].Revents != unix.POLLIN {
			break
		}
		n, err = unix.Read(fd, buf[:])
		if err != nil {
			return err
		}
		if n == 0 || ctx.Err() != nil {
			break
		}
		// Fail closed on focus loss (ESC [ O) and unknown escape sequences.
		if string(buf[:n]) == "\x1b[I" {
			continue
		}
		if n != 1 || buf[0] != 'u' {
			break
		}
		if prompted {
			p.Start()
		}
	}
	return nil
}

func compareTakes(cfg config.Config, out io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), stopSignals()...)
	defer cancel()
	return tui.RunTakes(ctx, os.Stdin, out, cfg, func(s toneplan.Reamp, opts tui.TakeOptions) error {
		if cfg.SourcePath == "" {
			return errors.New("Configure audio before playback")
		}
		if cfg.ModelFile != "" {
			return errors.New("Clear model_file before playback")
		}
		if opts.Edit {
			return audio.RunDIEditor(ctx, cfg, os.Stdin, out, s)
		}
		return audio.RunReamp(ctx, cfg.Audio, os.Stdin, out, s, opts.Blind, opts.Match)
	})
}
