package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLiveTypingCannotTriggerSwitch(t *testing.T) {
	for _, mode := range []string{"Library", "Pack", "Tones"} {
		t.Run(mode, func(t *testing.T) {
			p, s := livePanel(t, true)
			switch mode {
			case "Pack":
				sendLibrary(&p, tea.KeyF6)
			case "Tones":
				sendLibrary(&p, tea.KeyEsc)
				deliverAmp(t, &p, sendLibrary(&p, 'o'))
			}
			before := p.controls
			for _, k := range []rune{'/', 'p', 'v', 'x', '+', 'q', 'd', tea.KeyEnter} {
				if sendLibrary(&p, k) != nil || p.muted || p.controls != before || s.Next != nil || p.browser.busy || p.browser.unsaved() || p.browser.pack != nil && mode != "Pack" {
					t.Fatalf("live search leaked %q into commands\n%s", k, p.View().Content)
				}
			}
		})
	}
}

func TestTonesScanRequestLifetime(t *testing.T) {
	p := ampPanel(t.TempDir())
	first := sendLibrary(&p, 'o')()
	sendLibrary(&p, 'm')
	applyPackMessage(&p, first)
	if p.chooser.scanned || p.chooser.scanning {
		t.Fatal("muted scan published")
	}
	next := sendLibrary(&p, tea.KeyF5)
	applyPackMessage(&p, first)
	if !p.chooser.scanning || p.chooser.scanned {
		t.Fatal("late result displaced retry")
	}
	deliverAmp(t, &p, next)
	if !p.chooser.scanned || p.chooser.scanning {
		t.Fatal("retry lost")
	}
}

func TestLibraryScanRequestLifetime(t *testing.T) {
	for _, event := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}, tea.KeyPressMsg{Code: tea.KeyEsc}, tea.KeyPressMsg{Code: 'm'}} {
		p, s := testLibrary(t)
		sendLibrary(&p, 'i')
		before := s.Catalog
		late := sendLibrary(&p, tea.KeyF5)()
		applyPackMessage(&p, event)
		applyPackMessage(&p, tea.FocusMsg{})
		applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
		applyPackMessage(&p, late)
		if p.browser.busy || s.Catalog != before {
			t.Fatalf("rescan survived %v", event)
		}
		retry := sendLibrary(&p, tea.KeyF5)
		applyPackMessage(&p, late)
		if !p.browser.busy || s.Catalog != before {
			t.Fatal("old result cleared pending scan")
		}
		deliverAmp(t, &p, retry)
		if p.browser.busy || s.Catalog == before {
			t.Fatal("lost retry")
		}
	}
}

func TestBubblesPageEdgesAndExtendedText(t *testing.T) {
	p := pagedLibrary(t)
	p.width, p.height = 80, 24
	for _, key := range []rune{tea.KeyDown, tea.KeyPgUp} {
		sendLibrary(&p, key)
	}
	if p.browser.cursor != 0 {
		t.Errorf("PgUp on first page left row %d", p.browser.cursor)
	}
	for _, key := range []rune{tea.KeyEnd, tea.KeyUp, tea.KeyPgDown} {
		sendLibrary(&p, key)
	}
	if p.browser.cursor != 36 {
		t.Errorf("PgDown on last page left row %d", p.browser.cursor)
	}
	sendLibrary(&p, '/')
	const accent = "e\u0301"
	applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyExtended, Text: accent})
	if p.browser.text != accent {
		t.Errorf("lost extended input: %q", p.browser.text)
	}
}

func TestTonesCanceledCaptureDuringRetry(t *testing.T) {
	p := ampPanel("")
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyDown)
	late := sendLibrary(&p, tea.KeyEnter)()
	sendLibrary(&p, 'm')
	retry := sendLibrary(&p, tea.KeyEnter)
	if applyPackMessage(&p, late) != nil || p.amp.Next != nil || !p.chooser.loading || !p.controls.Muted() {
		t.Fatal("canceled capture displaced retry")
	}
	deliverAmp(t, &p, retry)
	if p.amp.Next == nil || !p.quitting {
		t.Fatal("retry lost")
	}
}

func TestTonesInputGuardLifetime(t *testing.T) {
	for _, event := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}} {
		p := ampPanel("")
		sendLibrary(&p, 'u')
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		sendLibrary(&p, '/')
		panelView(t, p, "Loaded: Dry", "m Mute before typing", "Esc Cancel")
		applyPackMessage(&p, event)
		applyPackMessage(&p, tea.FocusMsg{})
		applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
		sendLibrary(&p, 'm')
		if p.pendingInput != nil || p.chooser != nil || !p.controls.Muted() || p.amp.Next != nil {
			t.Fatal("old input resumed")
		}
	}
}

func TestSearchWhileScanning(t *testing.T) {
	for _, live := range []bool{false, true} {
		for _, finish := range []int{0, 2, 4} {
			p, _ := testLibrary(t)
			sendLibrary(&p, tea.KeyRight)
			if !p.ampUnsaved() {
				t.Fatal("expected unsaved gain")
			}
			if live {
				sendLibrary(&p, 'u')
			}
			scan := sendLibrary(&p, 'o')
			for i, key := range "/eqd" {
				if i == finish {
					deliverAmp(t, &p, scan)
				}
				sendLibrary(&p, key)
				if p.quitting || p.confirm != nil || p.muted == live || !p.ampUnsaved() {
					t.Fatalf("live=%v finish=%d key=%c escaped search", live, finish, key)
				}
			}
			if finish == 4 {
				deliverAmp(t, &p, scan)
			}
			if live {
				sendLibrary(&p, 'm')
			} else if p.chooser.text != "eqd" {
				t.Fatal(p.chooser.text)
			}
			if p.chooser.editing != "Search" || !p.muted {
				t.Fatal("search not active")
			}
			sendLibrary(&p, tea.KeyEsc)
			sendLibrary(&p, 'q')
			if p.confirm == nil {
				t.Fatal("explicit quit lost")
			}
		}
	}
}

func TestInterruptedSearchKeys(t *testing.T) {
	for _, mode := range []string{"Search", "Pending", "Help", "Info", "AI", "Edit Rig", "Get NAM"} {
		t.Run(mode, func(t *testing.T) {
			p := dirtyAmp(t)
			if mode == "Help" {
				sendLibrary(&p, '?')
			} else {
				if mode == "Pending" {
					sendLibrary(&p, 'u')
				}
				deliverAmp(t, &p, sendLibrary(&p, 'o'))
				switch mode {
				case "Info":
					sendLibrary(&p, 'a')
				case "AI":
					sendLibrary(&p, tea.KeyTab)
				case "Get NAM":
					sendLibrary(&p, tea.KeyTab)
					sendLibrary(&p, tea.KeyTab)
				case "Edit Rig":
					sendLibrary(&p, tea.KeyLeft)
				}
			}
			sendLibrary(&p, '/')
			switch mode {
			case "Search", "Help":
				applyPackMessage(&p, tea.BlurMsg{})
				applyPackMessage(&p, tea.FocusMsg{})
			case "Pending":
				applyPackMessage(&p, tea.WindowSizeMsg{Width: 37, Height: 10})
				applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
			default:
				panelView(t, p, "Search unavailable")
			}
			applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyEsc, IsRepeat: true})
			for _, k := range "ueqd" {
				sendLibrary(&p, k)
				if !p.muted || p.quitting || p.confirm != nil || !p.ampUnsaved() {
					t.Fatal(p.View().Content)
				}
			}
			panelView(t, p, "Esc Back")
			sendLibrary(&p, tea.KeyEsc)
			sendLibrary(&p, 'q')
			if p.confirm == nil {
				t.Fatal("quit not restored")
			}
		})
	}
}

func TestInterruptedSearchMIDI(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, '?')
	sendLibrary(&p, '/')
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	panelView(t, p, "Text entry interrupted")
	before := p.output
	gain := midiEvent{number: 7, value: 127}
	applyPackMessage(&p, gain)
	if p.output != before {
		t.Fatal("hidden MIDI gain change", before, p.output)
	}
	sendLibrary(&p, tea.KeyEsc)
	applyPackMessage(&p, gain)
	if p.output == before {
		t.Fatal("MIDI not restored")
	}
}
