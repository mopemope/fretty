package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestShowCheck(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyTab, 'a', '1', tea.KeyEnter)
	if len(s.Show.Songs) != 1 || s.Show.Songs[0].Scene != 1 {
		t.Fatal(s.Show)
	}
	check := func() tea.Cmd {
		t.Helper()
		cmd := sendLibrary(&p, 'c')
		if cmd == nil {
			t.Fatal("no setlist check")
		}
		return cmd
	}
	applyPackMessage(&p, check()())
	panelView(t, p, "1/1 OK")
	sendLibrary(&p, tea.KeyEsc)
	s.Show.Banks[0].Chain = strings.Repeat("0", 64)
	applyPackMessage(&p, check()())
	panelView(t, p, "Scene A chain changed")
	if !p.muted || s.SongIndex != 0 {
		t.Fatal("check started playback")
	}
	sendLibrary(&p, tea.KeyEsc)
	if err := os.WriteFile(p.rig.Blocks[0].File, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	applyPackMessage(&p, check()())
	panelView(t, p, "Stage 1 NAM Changed")
	sendLibrary(&p, tea.KeyEsc)
	late := check()
	showKeys(&p, tea.KeyEsc, tea.KeyEsc, tea.KeyF6)
	applyPackMessage(&p, late())
	panelView(t, p, "Scenes")
}

func TestShowCheckInterrupted(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  tea.Msg
	}{
		{"focus loss", tea.BlurMsg{}},
		{"small window", tea.WindowSizeMsg{Width: 10, Height: 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := showPanel(t)
			showKeys(&p, tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyTab, 'a', '1', tea.KeyEnter)
			run := sendLibrary(&p, 'c')
			if run == nil {
				t.Fatal("check did not start")
			}
			applyPackMessage(&p, tc.msg)
			if p.show != nil || !p.muted {
				t.Fatal("expected a muted exit from Show")
			}
			// Delay the worker until the menu closes so cancellation is deterministic.
			if result := run().(showChecked); result.results != nil {
				t.Fatal("check still ran after Show closed")
			}
		})
	}
}
