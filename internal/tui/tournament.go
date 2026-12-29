package tui

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"sync/atomic"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

// Each published match owns its listening counters. A callback finishing
// after a mute can never qualify the next pair for a vote.
type Match struct {
	Tracks [2][2][]float32
	Heard  [2]atomic.Uint32
}

type tournament struct {
	names                    []string
	audio                    [][2][]float32
	current, next            []int
	place                    []int
	remaining, played, saved int
}

// StartTournament takes ownership of equally long, level-matched loops.
// Give random byes only in the first round to reach a power of two.
func (c *Comparison) StartTournament(names []string, audio [][2][]float32) {
	n := len(names)
	order := rand.Perm(n)
	size := 1
	for size*2 < n {
		size *= 2
	}
	cut := 2 * (n - size)
	c.bracket = &tournament{names: names, audio: audio, current: order[:cut:cut], next: order[cut:], place: make([]int, n), remaining: size}
	c.startMatch()
}

func (c *Comparison) startMatch() {
	b := c.bracket
	a, d := b.current[0], b.current[1]
	c.Names = [2]string{b.names[a], b.names[d]}
	c.Second.Store(false)
	c.waitingVote = false
	c.Match.Store(&Match{Tracks: [2][2][]float32{b.audio[a], b.audio[d]}})
}

// Called only after both sides have played and the user has muted and
// confirmed. Saving is optional and never reveals an intermediate winner.
func (c *Comparison) advance(save bool) {
	b := c.bracket
	pick := 0
	if c.Second.Load() {
		pick = 1
	}
	c.confirmVote = false
	c.voteNotice = ""
	if save {
		v := toneplan.BlindVote(c.Match.Load().Tracks)
		if pick == 1 {
			v = v.Reverse()
		}
		if v == (library.ToneVote{}) {
			c.voteNotice = "No clear difference · not saved"
		} else if _, err := library.SaveToneVote(v); err != nil {
			c.voteNotice = "Not saved · f Retry"
			return
		} else {
			b.saved++
		}
	}
	b.played++
	b.place[b.current[1-pick]] = b.remaining + 1
	b.next = append(b.next, b.current[pick])
	b.current = b.current[2:]
	if len(b.current) == 0 {
		if len(b.next) == 1 {
			b.place[b.next[0]] = 1
			c.Revealed = true
			c.Match.Store(nil)
			return
		}
		b.current, b.next = b.next, nil
		b.remaining = len(b.current) / 2
		rand.Shuffle(len(b.current), func(i, j int) { b.current[i], b.current[j] = b.current[j], b.current[i] })
	}
	c.startMatch()
}

func (b *tournament) ranking(w int, notice string) []string {
	lines := []string{fmt.Sprintf("Muted · Ranking · %d profile saves", b.saved)}
	// Include the original argument number even for equal or clipped names.
	for place := 1; place <= len(b.names); place++ {
		for i, rank := range b.place {
			if rank == place {
				line := fmt.Sprintf("%d. [%d] %q", rank, i+1, filepath.Base(b.names[i]))
				lines = append(lines, ansi.Truncate(line, w, "…"))
			}
		}
	}
	if notice == "" {
		notice = "[n] CLI order"
	}
	return append(lines, notice+"  q Quit")
}
