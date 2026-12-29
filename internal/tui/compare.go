package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/riff"
)

const ProfileFrames = riff.Rate * 4 / 10

// The callback observes atomic playback commands, progress and immutable
// match audio. The UI owns the bracket, names, trims and voting state.
type Comparison struct {
	Match                     atomic.Pointer[Match]
	bracket                   *tournament
	BPM                       int
	Names                     [2]string
	LoopFrames                int
	Loudness, Blind, Revealed bool
	Factors                   [2]int
	TrimDB                    float64
	Extended, Matched         bool
	MatchDB                   [2]float64
	Second                    atomic.Bool
	Generation                atomic.Uint64 // increment before each unmute
	Frame                     atomic.Uint32
	Heard                     [2]atomic.Uint32
	VoteA                     library.ToneVote
	confirmVote, waitingVote  bool
	voteNotice                string
}

func (c *Comparison) heardBoth() bool {
	heard := &c.Heard
	if match := c.Match.Load(); match != nil {
		heard = &match.Heard
	}
	return heard[0].Load() >= ProfileFrames && heard[1].Load() >= ProfileFrames
}

func (c *Comparison) side() string {
	if c.Second.Load() {
		return "B"
	}
	return "A"
}

func (c *Comparison) singleRig() bool {
	return c.LoopFrames > 0 && c.Names[1] == ""
}

func (p panel) comparisonLines(w int, state string) []string {
	c := p.comparison
	if c.bracket != nil && c.Revealed {
		return c.bracket.ranking(w, c.voteNotice)
	}
	title := "FRETTY  RIFF COMPARE"
	frame := int(c.Frame.Load())
	transport := p.muteKey()
	if p.muted {
		frame = 0
		transport = "m Mute  u From start"
	}
	position := fmt.Sprintf("%4.2f / 4.00 s", float64(frame)/riff.Rate)
	if c.LoopFrames > 0 {
		title = "FRETTY  REAMP LOOP"
		position = fmt.Sprintf("%.2f / %.2f s", float64(frame)/riff.Rate, float64(c.LoopFrames)/riff.Rate)
	}
	if c.Extended {
		for _, s := range riff.Sections() {
			if frame >= s.Start && frame < s.End {
				position = fmt.Sprintf("%4.2f %-7s", float64(frame)/riff.Rate, s.Name)
			}
		}
	}
	second := c.Second.Load()
	trim := fmt.Sprintf("TRIM %.1f dB", c.TrimDB)
	if c.Matched || c.Loudness {
		i := 0
		if second {
			i = 1
		}
		trim = fmt.Sprintf("RMS trim %.1f dB", c.MatchDB[i])
		if c.Loudness {
			trim = fmt.Sprintf("LUFS %+.1f dB", c.MatchDB[i])
		}
	}
	hidden := c.Blind && !c.Revealed
	if hidden {
		title = "REAMP  BLIND A/B"
		trim = "Blind"
		if c.Loudness {
			trim = "LUFS match"
		}
	}
	if b := c.bracket; b != nil {
		title = fmt.Sprintf("BLIND %d/%d · saved %d", b.played+1, len(b.names)-1, b.saved)
	}
	if c.BPM > 0 {
		title += fmt.Sprintf(" %d BPM", c.BPM)
	}
	lines := []string{
		title + strings.Repeat(" ", max(0, w-ansi.StringWidth(title)-ansi.StringWidth(state))) + state,
		"", "",
		"  " + position + "  " + trim,
		gainRow("OUTPUT", p.output, true, w),
		p.meterRow("MIX", p.current.Input, p.held.Input, w),
		p.meterRow("POST", p.current.Output, p.held.Output, w),
		"c Switch A/B   ←→ Output",
		transport,
		"r Reset peaks   ? Help   q Quit",
	}
	if c.singleRig() {
		lines[7] = "←→ Output"
	}
	if hint := p.warningLine(); hint != "" {
		if ansi.StringWidth(lines[8]+" "+hint) <= w {
			lines[8] += " " + hint
		} else {
			lines[7] = hint
		}
	}

	var names [2]string
	if hidden {
		names = [2]string{"Hidden", "Hidden"}
		lines[9] = "Enter Reveal  ? Help  q Quit"
		if c.Loudness {
			lines[9] = "f Prefer  Enter Reveal  ? Help  q"
			if c.bracket != nil {
				lines[9] = "f Pick winner   ? Help   q Quit"
			}
			if c.waitingVote && !c.heardBoth() {
				lines[9] = "Play A and B first  c Switch  u Play"
			}
			if c.confirmVote {
				lines[9] = fmt.Sprintf("Save %s to profile? y Yes  n Back", c.side())
				if c.bracket != nil {
					lines[9] = fmt.Sprintf("%s wins? y +Profile  Space Win  n Back", c.side())
				}
			}
		}
	} else {
		names = comparisonNames(c.Names, w-5)
	}

	if c.voteNotice != "" {
		lines[9] = c.voteNotice
	}
	if time.Now().Before(p.resetUntil) {
		lines[9] = "Press 0 again: OUTPUT → 0 dB  q Quit"
	}
	for i, name := range names {
		if i == 1 && c.singleRig() {
			break
		}
		mark := " "
		if second == (i == 1) {
			mark = "›"
		}
		label := string("AB"[i])
		if factor := c.Factors[i]; factor != 0 {
			label += fmt.Sprintf(" %dx", factor)
			name = ansi.Truncate(name, w-4-len(label), "…")
		}
		lines[i+1] = fmt.Sprintf("%s %s  %s", mark, label, name)
	}
	return lines
}

// If truncation hides the only difference, elide the common prefix first.
// Quote before truncating so a filename cannot inject terminal commands.
func comparisonNames(paths [2]string, width int) [2]string {
	if filepath.Base(paths[0]) != filepath.Base(paths[1]) {
		for i, path := range paths {
			paths[i] = filepath.Base(path)
		}
	}
	var names [2]string
	for i, path := range paths {
		paths[i] = fmt.Sprintf("%q", path)
		names[i] = ansi.Truncate(paths[i], width, "…")
	}
	if names[0] == names[1] && paths[0] != paths[1] {
		a, b := []rune(paths[0]), []rune(paths[1])
		n := 0
		for n < len(a) && n < len(b) && a[n] == b[n] {
			n++
		}
		for i, path := range [][]rune{a, b} {
			names[i] = ansi.Truncate("…"+string(path[n:]), width, "…")
		}
	}
	return names
}

// The decision is made while blind and muted. The UI owns the write.
// A failed write keeps identities hidden and allows a retry.
func (c *Comparison) saveVote() {
	c.confirmVote = false
	v := c.VoteA
	pick := c.side()
	if pick == "B" {
		v = v.Reverse()
	}
	if v == (library.ToneVote{}) {
		c.voteNotice = "No clear difference · not saved"
	} else if profile, err := library.SaveToneVote(v); err != nil {
		c.voteNotice = "Not saved  f Retry  Enter Reveal"
		return
	} else {
		c.voteNotice = fmt.Sprintf("Saved %s · Profile %d  ? Help  q Quit", pick, profile.Count)
	}
	c.Revealed = true
}
