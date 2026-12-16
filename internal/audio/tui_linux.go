//go:build cgo

package audio

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/mopemope/fretty.go/internal/tui"
)

func controlTUI(ctx context.Context, r *route, in io.Reader, out io.Writer, report, path string) error {
	defer r.mono.SetMuted(true)
	if err := writeStartup(ctx, out, report+"ミュート中。u で解除、m で消音、q で終了。\n"); err != nil || ctx.Err() != nil {
		return err
	}
	if err := r.streamError(); err != nil {
		return err
	}

	name := strings.TrimSpace(r.mono.ModelName())
	if path == "" {
		name = "BYPASS"
	} else if name == "" {
		name = filepath.Base(path)
	}

	// Keep stream supervision independent of keyboard input and rendering.
	ui, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- tui.Run(ui, in, out, &r.mono.Controls, name) }()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			if fault := r.streamError(); fault != nil {
				return fault
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		case <-ctx.Done():
		case <-tick.C:
			if r.streamError() == nil {
				continue
			}
		}
		err := r.streamError()
		// Ignore late unmute events while Bubble Tea restores the terminal.
		r.stopped.Store(true)
		r.mono.SetMuted(true)
		cancel()
		<-done
		return err
	}
}
