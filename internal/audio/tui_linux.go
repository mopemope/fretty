//go:build cgo

package audio

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/tui"
)

// Bubble Tea treats EOF as the end of its reader, leaving its event loop
// running. Notify the stream supervisor too. Embed File to preserve raw
// terminal setup and interruptible reads during shutdown.
type terminalInput struct {
	*os.File
	disconnected chan<- error
}

// Bubble Tea bounds its shutdown wait. A late cancelreader wakeup can
// still look up the descriptor while the owner closes the input pipe.
// Pin the file during lookup and report an invalid descriptor after close.
func (in terminalInput) Fd() uintptr {
	conn, err := in.File.SyscallConn()
	if err != nil {
		return ^uintptr(0)
	}
	var fd uintptr
	if err := conn.Control(func(n uintptr) { fd = n }); err != nil {
		return ^uintptr(0)
	}
	return fd
}

func (in terminalInput) Read(buf []byte) (int, error) {
	n, err := in.File.Read(buf)
	if err != nil {
		select {
		case in.disconnected <- fmt.Errorf("Terminal input disconnected: %w", err):
		default:
		}
	}
	return n, err
}

func controlTUI(ctx context.Context, r *route, in *os.File, out io.Writer, report string, preset config.Preset, session *library.Session, comparison *tui.Comparison, amp *tui.AmpPort, click *library.ClickSettings) error {
	defer func() {
		r.recording.shutdown()
		if c := r.pending.Load(); c != nil {
			c.next.SetMuted(true)
		}
		r.active.Load().SetMuted(true)
	}()
	if session != nil {
		session.Evaluate = r.evaluate
		defer func() { session.Evaluate = nil }()
	}
	if err := writeStartup(ctx, out, report+"Muted. Press u to unmute, m to mute or q to quit.\n"); err != nil || ctx.Err() != nil {
		return err
	}
	if err := r.streamError(); err != nil {
		return err
	}

	name := strings.TrimSpace(r.active.Load().ModelName())
	if preset.Rig != nil {
		name = "RIG"
	} else if preset.ModelFile == "" {
		name = "BYPASS"
	} else if name == "" {
		name = filepath.Base(preset.ModelFile)
	}

	// Keep stream supervision independent of keyboard input and rendering.
	ui, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	disconnected := make(chan error, 1)
	var pitch tui.Tuner
	if r.analysis != nil {
		pitch = tui.Tuner{Latest: r.analysis.latest, SetActive: r.analysis.setActive}
	}
	var port tui.Recorder
	if r.recording != nil {
		port = r.recording
	}
	go func() {
		done <- tui.Run(ui, terminalInput{in, disconnected}, out, &r.active.Load().Controls, name, preset, pitch, session, comparison, port, amp, click, &r.backing, r.mark)
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		var err error
		select {
		case err := <-done:
			select {
			case lost := <-disconnected:
				return lost
			default:
			}
			if fault := r.streamError(); fault != nil {
				return fault
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		case <-ctx.Done():
			err = r.streamError()
		case err = <-disconnected:
		case <-tick.C:
			if err = r.streamError(); err == nil {
				continue
			}
		}
		// Ignore late unmute events while Bubble Tea restores the terminal.
		r.recording.shutdown()
		r.stopped.Store(true)
		r.active.Load().SetMuted(true)
		cancel()
		<-done
		return err
	}
}
