package tui

import (
	"context"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sys/unix"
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

// Wake on input. Bound bursts without dropping switch edges, pedal
// crossings or program changes. Keep the idle cancellation check at 5 ms.
func readMIDI(ctx context.Context, fd int, send func(tea.Msg)) {
	const window = 5 * time.Millisecond
	const burst = 256
	var parser midiParser
	var buf [64]byte
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	var deadline time.Time
	var used int
	for ctx.Err() == nil {
		if used == burst {
			if wait := time.Until(deadline); wait > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
			}
		}
		ready, err := unix.Poll(fds, 5)
		if err == syscall.EINTR {
			continue
		}
		if err != nil || fds[0].Revents&unix.POLLNVAL != 0 {
			lostMIDI(ctx, send)
			return
		}
		if ready == 0 {
			continue
		}
		now := time.Now()
		if !now.Before(deadline) {
			used, deadline = 0, now.Add(window)
		}
		// Drain buffered input before reporting a simultaneous hangup.
		n, err := syscall.Read(fd, buf[:min(len(buf), burst-used)])
		if err == syscall.EINTR || err == syscall.EAGAIN && fds[0].Revents&(unix.POLLERR|unix.POLLHUP) == 0 {
			continue
		}
		if err != nil || n <= 0 {
			lostMIDI(ctx, send)
			return
		}
		used += n
		for _, v := range buf[:n] {
			if ctx.Err() != nil {
				return
			}
			if e, ok := parser.feed(v); ok {
				send(e)
			}
		}
	}
}
