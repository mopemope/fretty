package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/tuner"
)

const (
	dropD       = 7
	inTuneCents = 3
)

// Index by string number, with 0 reserved for chromatic tuning.
var targets = [...]struct {
	label string
	midi  int
}{
	0:     {"自動  /  半音単位", 0},
	1:     {"1弦  E4", 64},
	2:     {"2弦  B3", 59},
	3:     {"3弦  G3", 55},
	4:     {"4弦  D3", 50},
	5:     {"5弦  A2", 45},
	6:     {"6弦  E2", 40},
	dropD: {"6弦  D2  /  Drop D", 38},
}

func (p *panel) toggleTuner() {
	p.clicking = false
	p.generation = p.controls.ToggleTuner()
	p.reading = tuner.Reading{}
	p.target = 0
}

func (p panel) tunerLines(w int, state string) []string {
	center := func(s string) string {
		return strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s
	}
	const header = "TUNER / DRY"
	target := targets[p.target]
	lines := []string{
		"\x1b[1m" + header + "\x1b[0m" + strings.Repeat(" ", w-len(header)-ansi.StringWidth(state)) + state,
		center("\x1b[36m目標  " + target.label + "\x1b[0m"),
	}
	if p.height >= 14 {
		sixth := "E2"
		if p.target == dropD {
			sixth = "D2"
		}
		lines = append(lines, center("6:"+sixth+"  5:A2  4:D3  3:G3  2:B3  1:E4"), "")
	}

	// A key or resize can redraw an expired reading between ticks.
	var pitch tuner.Pitch
	if p.reading.Generation == p.generation && time.Since(p.reading.At) < tuner.MaxAge {
		pitch = p.reading.Pitch
	}
	value, hint := "音を待っています", "1弦ずつ弾いてください"
	if pitch.Hz > 0 {
		if p.target != 0 {
			pitch.Cents = 1200*math.Log2(pitch.Hz/440) + 100*float64(69-target.midi)
		}
		// Keep the needle and guidance consistent with the displayed precision.
		pitch.Cents = math.Round(pitch.Cents*10) / 10
		value = fmt.Sprintf("\x1b[1m%s\x1b[0m   %.2f Hz   %+.1f cents", pitch.Note, pitch.Hz, pitch.Cents)
		hint = tunerHint(pitch.Cents)
	}
	lines = append(lines, center(value))
	if p.height >= 12 {
		lines = append(lines, center("-50"+strings.Repeat(" ", w/2-5)+"0"+strings.Repeat(" ", w/2-5)+"+50"))
	}
	lines = append(lines, center(tunerGauge(pitch, w)), center(hint))
	if p.height >= 12 {
		lines = append(lines, "")
	}
	return append(lines,
		meterRow("PRE", p.current.Input, p.held.Input, w),
		meterRow("POST", p.current.Output, p.held.Output, w),
		center("1–6 弦を選択   d Drop D   0 自動"),
		center("m 消音   u 解除   r ピーク消去"),
		center("[t] 戻る    q 終了"),
	)
}

func tunerHint(cents float64) string {
	switch {
	case math.Abs(cents) >= 300:
		return "\x1b[1;33m弦番号と目標音を確認してください\x1b[0m"
	case math.Abs(cents) <= inTuneCents:
		return "\x1b[1;32mOK  音程が合っています\x1b[0m"
	case cents < 0:
		return "\x1b[1;33m低い  →  音を上げる\x1b[0m"
	default:
		return "\x1b[1;33m音を下げる  ←  高い\x1b[0m"
	}
}

func tunerGauge(pitch tuner.Pitch, w int) string {
	half := (w - 5) / 2
	bar := []rune(strings.Repeat("─", 2*half+1))
	bar[half] = '│'
	if pitch.Hz > 0 {
		pos := int(math.Round(pitch.Cents * float64(half) / 50))
		color := "\x1b[1;33m"
		if math.Abs(pitch.Cents) <= inTuneCents {
			color = "\x1b[1;32m"
			pos = 0
		}
		i := half + max(-half, min(half, pos))
		return "− " + string(bar[:i]) + color + "●\x1b[0m" + string(bar[i+1:]) + " +"
	}
	return "− " + string(bar) + " +"
}
