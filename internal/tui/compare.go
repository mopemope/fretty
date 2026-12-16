package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/charmbracelet/x/ansi"
)

// Comparison shares only playback commands and progress with the callback.
// Names and the common peak trim are immutable after preparation.
type Comparison struct {
	Names           [2]string
	TrimDB          float64
	Second, Restart atomic.Bool
	Frame           atomic.Uint32
}

func (p panel) comparisonLines(w int, state string) []string {
	c := p.comparison
	title := "FRETTY  RIFF COMPARE"
	lines := []string{
		title + strings.Repeat(" ", w-len(title)-ansi.StringWidth(state)) + state,
		"", "",
		fmt.Sprintf("  %4.2f / 4.00 s   TRIM %.1f dB", float64(c.Frame.Load())/48000, c.TrimDB),
		gainRow("OUTPUT", p.output, true, w),
		meterRow("MIX", p.current.Input, p.held.Input, w),
		meterRow("POST", p.current.Output, p.held.Output, w),
		"c モデル切替   ←→ 共通出力",
		"m 消音   u 先頭から再生",
		"r ピーク消去   q 終了",
	}
	second := c.Second.Load()
	sameName := filepath.Base(c.Names[0]) == filepath.Base(c.Names[1])
	for i, name := range c.Names {
		mark := " "
		if second == (i == 1) {
			mark = "›"
		}
		if !sameName {
			name = filepath.Base(name)
		}
		lines[i+1] = ansi.Truncate(fmt.Sprintf("%s %d  %q", mark, i+1, name), w, "…")
	}
	return lines
}
