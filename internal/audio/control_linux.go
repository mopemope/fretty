//go:build cgo

package audio

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
)

// Run owns a single duplex stream until cancellation, quit, EOF or device failure.
func Run(ctx context.Context, a config.Audio, in io.Reader, w io.Writer) (err error) {
	if ctx.Err() != nil {
		return nil
	}
	// Collect the device report without blocking device initialization on stdout.
	var report strings.Builder
	s, err := open(a, &report)
	if err != nil {
		return fmt.Errorf("%s%w", report.String(), err)
	}
	defer func() { err = errors.Join(err, s.close()) }()
	return control(ctx, s.route, in, w, report.String())
}

const prompt = "ミュート中。unmute で解除、mute で消音、quit で終了。操作ごとの表示はありません。\n"

// The CLI owns stdout for the lifetime of the process. A blocked Write may
// outlive shutdown, so the writer must hold no stream or callback resources.
func writeStartup(ctx context.Context, w io.Writer, message string) error {
	result := make(chan error, 1)
	go func() {
		n, err := io.WriteString(w, message)
		if err == nil && n != len(message) {
			err = io.ErrShortWrite
		}
		result <- err
	}()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil
	case <-timer.C:
		return errors.New("起動案内の出力がタイムアウトしました")
	case err := <-result:
		return err
	}
}

func control(ctx context.Context, r *route, in io.Reader, w io.Writer, report string) error {
	defer r.mono.SetMuted(true)
	// Accept unmute only after the entire startup message has been written.
	if err := writeStartup(ctx, w, report+prompt); err != nil || ctx.Err() != nil {
		return err
	}
	lines := make(chan string)
	done := make(chan struct{})
	defer close(done)
	scanner := bufio.NewScanner(in)
	go func() {
		defer close(lines)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
				if scanner.Text() == "quit" {
					return
				}
			case <-done:
				return
			}
		}
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		if r.stopped.Load() {
			return errors.New("音声ストリームが停止しました")
		}
		if r.invalid.Load() {
			return errors.New("音声バッファのサイズが不正です")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		case line, ok := <-lines:
			if !ok {
				return scanner.Err()
			}
			switch line {
			case "quit":
				return nil
			case "unmute":
				if ctx.Err() != nil {
					return nil
				}
				r.mono.SetMuted(false)
			default:
				// Both "mute" and unrecognized input fail closed.
				r.mono.SetMuted(true)
			}
		}
	}
}
