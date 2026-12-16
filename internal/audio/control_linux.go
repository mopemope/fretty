//go:build cgo

package audio

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
)

// Run owns a single duplex stream until cancellation, quit, EOF or device failure.
func Run(ctx context.Context, a config.Audio, in io.Reader, w io.Writer) (err error) {
	if ctx.Err() != nil {
		return nil
	}
	s, err := open(a, w)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	return control(ctx, s.route, in, w)
}

func control(ctx context.Context, r *route, in io.Reader, w io.Writer) error {
	defer r.mono.SetMuted(true)
	fmt.Fprintln(w, "ミュート中。unmute / mute / quit を入力してください")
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
			case "mute":
				r.mono.SetMuted(true)
				fmt.Fprintln(w, "ミュート中")
			case "unmute":
				if ctx.Err() != nil {
					return nil
				}
				r.mono.SetMuted(false)
				fmt.Fprintln(w, "バイパス中")
			default:
				r.mono.SetMuted(true)
				fmt.Fprintln(w, "不明な操作のためミュートしました")
			}
		}
	}
}
