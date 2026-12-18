//go:build cgo

package main

import (
	"context"
	"io"
	"os"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/recording"
)

func TestTakeControlsStop(t *testing.T) {
	for _, key := range []string{"m", "q", "\x1b[O", "\x03", "", "cancel"} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		if key == "cancel" {
			cancel()
		} else if key == "" {
			w.Close()
		} else if _, err := io.WriteString(w, key); err != nil {
			t.Fatal(err)
		}
		p := new(recording.Player)
		if !p.Start() {
			t.Fatal("start")
		}
		if err := takeControls(ctx, int(r.Fd()), io.Discard, "test", p); err != nil || !p.Done() || p.Start() || ctx.Err() == context.DeadlineExceeded {
			t.Fatal(key, err)
		}
		cancel()
		r.Close()
		w.Close()
	}
}
