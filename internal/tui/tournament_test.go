package tui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestTournament(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for n := 3; n <= config.MaxTournamentRigs; n++ {
		var mono dsp.Mono
		p := newPanel(&mono.Controls, "", config.Preset{OutputDB: -18})
		p.width, p.height = 38, 10
		c := &Comparison{LoopFrames: ProfileFrames, Blind: true, Loudness: true, BPM: 120}
		p.comparison = c
		var names []string
		var tracks [][2][]float32
		for i := range n {
			names = append(names, fmt.Sprintf("secret-%d\x1b[2J", i))
			x := []float32{float32(i)}
			tracks = append(tracks, [2][]float32{x, x})
		}
		c.StartTournament(names, tracks)
		lost := map[int]bool{}
		for j := range n - 1 {
			match := c.Match.Load()
			showKeys(&p, tea.KeyEnter, 'f')
			if match == nil || c.Revealed || c.confirmVote || !p.muted || strings.Contains(panelView(t, p, "Play A and B first"), "secret") {
				t.Fatal("early reveal, unmute or stale vote", n, j)
			}
			a, b := int(match.Tracks[0][0][0]), int(match.Tracks[1][0][0])
			if a == b || lost[a] || lost[b] || c.Names != [2]string{names[a], names[b]} {
				t.Fatal(n, j, a, b)
			}
			match.Heard[0].Store(ProfileFrames)
			match.Heard[1].Store(ProfileFrames)
			showKeys(&p, 'u', 'c', 'f')
			panelView(t, p, "B wins?")
			if !mono.Muted() {
				t.Fatal("confirmation not muted")
			}
			if j == 0 {
				applyPackMessage(&p, tea.BlurMsg{})
				applyPackMessage(&p, tea.FocusMsg{})
				sendLibrary(&p, ' ')
				if c.Match.Load() != match || c.confirmVote {
					t.Fatal("focus confirmed choice")
				}
				sendLibrary(&p, 'f')
			}
			sendLibrary(&p, ' ')
			lost[a] = true
			if c.Match.Load() == match || c.Second.Load() && !c.Revealed {
				t.Fatal("match did not change")
			}
		}
		sendLibrary(&p, 'u')
		view := panelView(t, p, "Ranking", "q Quit")
		if !mono.Muted() || c.Match.Load() != nil || strings.Contains(view, "\x1b[2J") || strings.Count(view, "secret") != n {
			t.Fatal(view)
		}
		for i, rank := range c.bracket.place {
			if rank < 1 || rank > n || (rank == 1) == lost[i] {
				t.Fatal(c.bracket.place, lost)
			}
		}
	}
	if profile, err := library.ReadToneProfile(); err != nil || profile.Count != 0 {
		t.Fatal(profile, err)
	}
}

func TestTournamentProfile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "", config.Preset{})
	p.width, p.height = 38, 10
	c := &Comparison{LoopFrames: 48000, Blind: true, Loudness: true}
	p.comparison = c
	var tracks [][2][]float32
	for _, freq := range []float64{100, 1000, 5000} {
		x := make([]float32, c.LoopFrames)
		for i := range x {
			x[i] = float32(.1 * math.Sin(2*math.Pi*freq*float64(i)/48000))
		}
		tracks = append(tracks, [2][]float32{x, x})
	}
	c.StartTournament([]string{"a", "b", "c"}, tracks)
	match := c.Match.Load()
	match.Heard[0].Store(ProfileFrames)
	match.Heard[1].Store(ProfileFrames)
	// Selecting the lower-frequency side must record that preference
	// regardless of the randomized A/B order.
	if c.Names[1] < c.Names[0] {
		sendLibrary(&p, 'c')
	}
	if err := os.WriteFile(filepath.Join(dir, "fretty"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	showKeys(&p, 'f', 'y')
	if c.Match.Load() != match || c.Revealed {
		t.Fatal("advanced on failure")
	}
	panelView(t, p, "Not saved")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	showKeys(&p, 'f', 'y')
	profile, err := library.ReadToneProfile()
	if err != nil || profile.Count != 1 || profile.Low.Higher != 1 || c.Revealed || c.Match.Load() == match {
		t.Fatal(profile, err, p.View().Content)
	}
}
