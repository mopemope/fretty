package tui

import (
	"context"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
)

func startMIDI(ctx context.Context, path string, send func(tea.Msg)) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if !ValidMIDIPath(path) {
			lostMIDI(ctx, send)
			return
		}
		fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
		if err != nil {
			lostMIDI(ctx, send)
			return
		}
		defer syscall.Close(fd)
		readMIDI(ctx, fd, send)
	}()
	return func() { cancel(); <-done }
}

// A missing, inaccessible or unplugged device would otherwise leave the
// foot controller silently dead. Shutdown is not a loss.
func lostMIDI(ctx context.Context, send func(tea.Msg)) {
	if ctx.Err() == nil {
		send(midiLost{})
	}
}

// Bound both the input work per tick and shutdown latency on idle devices.
func readMIDI(ctx context.Context, fd int, send func(tea.Msg)) {
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	var parser midiParser
	var buf [64]byte
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			n, err := syscall.Read(fd, buf[:])
			if err == syscall.EAGAIN || err == syscall.EINTR {
				continue
			}
			if err != nil || n <= 0 {
				lostMIDI(ctx, send)
				return
			}
			for _, v := range buf[:n] {
				if e, ok := parser.feed(v); ok && ctx.Err() == nil {
					send(e)
				}
			}
		}
	}
}
