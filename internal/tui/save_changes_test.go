package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestSaveChangesPairs(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	for _, k := range []rune{tea.KeyLeft, 'a', tea.KeyDown, tea.KeyRight, '3', tea.KeyRight, 's'} {
		sendLibrary(&p, k)
	}
	view := panelView(t, p, "CHANGES · 4", "A → B", "Input A", "+0 → -1 dB", "Output B", "+0 → +1 dB", "Bass", "+2 → +3 dB", "DESTINATION", "y Overwrite")
	if strings.Contains(view, "Input B") || strings.Contains(view, "Output A") {
		t.Fatal("switching misattributed the gain edits")
	}
	sendLibrary(&p, 'y')
	sendLibrary(&p, 's')
	if strings.Contains(panelView(t, p, "Overwrite Rig?"), "CHANGES") {
		t.Fatal("save did not reset the comparison")
	}
	sendLibrary(&p, tea.KeyEsc)
	sendHistoryKey(&p, 'z')
	sendLibrary(&p, 's')
	panelView(t, p, "CHANGES · 1", "Bass", "+3 → +2 dB")
}

func TestSaveChangesScroll(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	for _, k := range []rune{'1', tea.KeyEnter, tea.KeyRight, '3', tea.KeyRight, '4', tea.KeyLeft, '5', tea.KeyLeft, '7', 's'} {
		sendLibrary(&p, k)
	}
	panelView(t, p, "CHANGES · 6", "Gate", "ON → OFF", "Threshold", "-52 → -51 dB", "PgUp/PgDn", "Sunset Crunch", "y Overwrite")
	sendLibrary(&p, 'a')
	applyPackMessage(&p, tea.PasteMsg{Content: "比較"})
	sendLibrary(&p, tea.KeyPgDown)
	sendLibrary(&p, tea.KeyPgDown)
	panelView(t, p, "S2 Bypass", "OFF → ON", "比較", "Demo session only", "Enter Save", "Esc Cancel")
	sendLibrary(&p, tea.KeyPgUp)
	sendLibrary(&p, tea.KeyUp)
	sendLibrary(&p, tea.KeyUp)
	panelView(t, p, "Gate", "比較")
	sendLibrary(&p, tea.KeyDown)
	panelView(t, p, "Threshold", "Bass")
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 80, Height: 24})
	panelView(t, p, "Gate", "S2 Bypass", "比較", "Enter Save")
	sendLibrary(&p, tea.KeyEsc)
	checkUnsaved(t, p, true)
}

func TestSaveChangesBeforeQuit(t *testing.T) {
	p := dirtyAmp(t)
	sendLibrary(&p, 'q')
	sendLibrary(&p, 's')
	panelView(t, p, "Save Rig → Quit", "Muted", "CHANGES · 1", "Input A", "+0 → +1 dB", "DESTINATION", "Enter Save")
	applyPackMessage(&p, tea.PasteMsg{Content: "../invalid"})
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "without a path", "CHANGES · 1", "Enter Save")
	sendLibrary(&p, tea.KeyEsc)
	checkUnsaved(t, p, true)
}

func TestSaveChangesStages(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	p.demoStages[0].Mix = .75
	p.demoStages[0].OutDB = -2
	band := &p.demoStages[0].EQ.Bands[2]
	band.Enabled, band.Hz, band.DB, band.Q = true, 650, -3, .7
	sendLibrary(&p, 's')
	panelView(t, p, "CHANGES · 6", "S1 Out", "+0 → -2 dB", "S1 Mix", "100.00% → 75.00%", "S1 EQ3", "OFF → ON", "0 → 650", "+0 → -3", "0.00 → 0.70")
	sendLibrary(&p, tea.KeyEsc)
	p.width, p.height = 38, 10
	p.demoCab = "東京の長いキャビネット名" + strings.Repeat("音", 24) + "末尾.wav"
	sendLibrary(&p, 's')
	for range 8 {
		sendLibrary(&p, tea.KeyPgDown)
	}
	panelView(t, p, "末尾.wav", "y Overwrite")
	sendLibrary(&p, tea.KeyEsc)
	p.width, p.height = 80, 24
	p.removeDemoBlock(2)
	sendLibrary(&p, 's')
	panelView(t, p, "Stage 3", "Cab 2×12 Open.wav → Removed")
}

func TestRegressionSaveShowsPitch(t *testing.T) {
	p, s := testLibrary(t)
	p.attachAmp(&AmpPort{RigDir: s.Dir})
	p.width, p.height = 80, 24
	sendLibrary(&p, 'j')
	sendLibrary(&p, 's')
	if got := strings.Join(p.saveChanges(), "\n"); !strings.Contains(got, "Pitch") || !strings.Contains(got, "+0 → -1 st") {
		t.Fatalf("pitch missing: %s", got)
	}
}
