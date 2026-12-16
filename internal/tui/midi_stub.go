//go:build !linux

package tui

import (
	tea "charm.land/bubbletea/v2"
	"context"
)

func startMIDI(context.Context, string, func(tea.Msg)) func() { return func() {} }
