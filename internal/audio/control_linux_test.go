//go:build cgo

package audio

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// A pipe consumer may stop reading after the startup prompt. Simulate audio
// callbacks independently of the command loop without opening any device.
func TestControlBlockedOutput(t *testing.T) {
	for _, stop := range []string{"mute", "quit", "EOF", "cancel", "unknown"} {
		t.Run(stop, func(t *testing.T) {
			r, _ := newRoute(1, 0, 64)
			in, commands := io.Pipe()
			defer in.Close()
			defer commands.Close()
			messages, w := io.Pipe()
			defer messages.Close()
			defer w.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- control(ctx, r, in, w, "") }()
			go func() {
				// Consume just the first write, then leave the output pipe blocked.
				messages.Read(make([]byte, 1024))
				io.WriteString(commands, "unmute\n")
			}()
			out := pcm(0, 0)
			input := pcm(.5)
			waitFor := func(want []byte) {
				t.Helper()
				deadline := time.Now().Add(time.Second)
				for {
					r.data(out, input, 1)
					if bytes.Equal(out, want) {
						return
					}
					if time.Now().After(deadline) {
						t.Fatalf("output still %x, want %x", out, want)
					}
					time.Sleep(time.Millisecond)
				}
			}
			waitFor(pcm(.5, .5))
			switch stop {
			case "cancel":
				cancel()
			case "EOF":
				commands.Close()
			default:
				go io.WriteString(commands, stop+"\n")
			}
			waitFor(pcm(0, 0))
			if stop == "mute" || stop == "unknown" {
				cancel()
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("control did not stop")
			}
		})
	}
}

// The downstream process can stop reading before even the first write finishes.
func TestBlockedStartup(t *testing.T) {
	for _, stop := range []string{"cancel", "timeout"} {
		t.Run(stop, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r, _ := newRoute(1, 0, 64)
				messages, w := io.Pipe()
				defer messages.Close()
				defer w.Close()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan error, 1)
				commands := strings.NewReader("unmute\n")
				go func() { done <- control(ctx, r, commands, w, "device report\n") }()
				// Consume one byte, leaving the writer blocked on the rest of the report.
				if _, err := io.ReadFull(messages, make([]byte, 1)); err != nil {
					t.Fatal(err)
				}
				if stop == "cancel" {
					cancel()
				}
				select {
				case err := <-done:
					if (err != nil) != (stop == "timeout") {
						t.Fatalf("unexpected result: %v", err)
					}
				case <-time.After(3 * time.Second):
					t.Fatal("shutdown blocked by startup output")
				}
				if commands.Len() != len("unmute\n") {
					t.Fatal("read command before startup completed")
				}
			})
		})
	}
}
