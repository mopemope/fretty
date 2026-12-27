package tui

import (
	"errors"
	"fmt"
	"os"
)

var errTerminalDisconnected = errors.New("Terminal input disconnected")

// Bubble Tea treats EOF as the end of its reader, leaving its event loop
// running. Notify the owner too. Embed File to preserve raw
// terminal setup and interruptible reads during shutdown.
type TerminalInput struct {
	*os.File
	OnDisconnect func(error)
}

// Bubble Tea bounds its shutdown wait. A late cancelreader wakeup can
// still look up the descriptor while the owner closes the input pipe.
// Pin the file during lookup and report an invalid descriptor after close.
func (in TerminalInput) Fd() uintptr {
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

func (in TerminalInput) Read(buf []byte) (int, error) {
	n, err := in.File.Read(buf)
	if err != nil && in.OnDisconnect != nil {
		in.OnDisconnect(fmt.Errorf("%w: %w", errTerminalDisconnected, err))
	}
	return n, err
}
