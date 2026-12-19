package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/recording"
)

func TestTonesTabsAndSearch(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Clean.nam"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{38, 10}, {38, 11}, {80, 24}} {
		p := ampPanel(root)
		p.width, p.height = size[0], size[1]
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		panelView(t, p, "[My Tones]", "Get NAM", "Edit Rig", "Playing: Dry", "Muted", "› Clean.nam", "Enter Load muted", "Esc Back")
		if p.width == 80 {
			panelView(t, p, "Selected", "SHA256", " │ ")
		}
		sendLibrary(&p, tea.KeyTab)
		sendLibrary(&p, tea.KeyTab)
		panelView(t, p, "[Get NAM]", "tone3000.com", "Open local .nam")
		sendLibrary(&p, tea.KeyTab)
		sendLibrary(&p, tea.KeyEnter)
		panelView(t, p, "[Edit Rig]", "No Rig Library", "fretty tui --library")
		if p.browser != nil {
			t.Fatal("attached Library")
		}
		sendLibrary(&p, tea.KeyTab)
		for _, k := range "/none" {
			sendLibrary(&p, k)
		}
		for range 2 {
			if sendLibrary(&p, tea.KeyEnter) != nil {
				t.Fatal("loaded an empty search")
			}
		}
		panelView(t, p, "No matches", "Open local .nam…", "Use dry input")
		sendLibrary(&p, '/')
		for range 4 {
			sendLibrary(&p, tea.KeyBackspace)
		}
		for _, k := range []rune{'c', 'e', tea.KeyLeft, 'l'} {
			sendLibrary(&p, k)
		}
		if sendLibrary(&p, tea.KeyEnter) != nil || p.chooser.query != "cle" || p.chooser.selected.hash == "" {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyEsc)
		if p.chooser != nil || p.quitting || p.amp.Next != nil {
			t.Fatal("leaked child key")
		}
	}
}

func TestTonesPermissionDenied(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(root, 0700)
	if _, err := os.ReadDir(root); !os.IsPermission(err) {
		t.Skip("test process can read mode 000 directories")
	}
	p := ampPanel(root)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	panelView(t, p, "model_dir unavailable", "Open local .nam…", "Use dry input", "Esc Back")
}

func TestTonesSinglePreparationAndLateSave(t *testing.T) {
	p := ampPanel("")
	calls := 0
	p.amp.Prepare = func(config.Preset, string) (*dsp.Mono, error) { calls++; return &dsp.Mono{}, nil }
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyDown)
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil || sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("duplicate preparation")
	}
	p.recorder = &testRecorder{recording.Status{Saving: true}}
	deliverAmp(t, &p, cmd)
	if calls != 1 || p.amp.Next != nil || p.quitting || !p.muted {
		t.Fatal("saved over a pending take")
	}
	panelView(t, p, "Stop recording and wait for save")
}

func TestRigTonesChooseStage(t *testing.T) {
	p, s := testLibrary(t)
	original := p.rig
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyF1)
	sendLibrary(&p, tea.KeyUp)
	panelView(t, p, "› Tones")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	panelView(t, p, "Live", "sample.nam", "Enter Choose stage")
	if sendLibrary(&p, tea.KeyEnter) != nil || p.browser.pack == nil || s.Next != nil || p.rig != original || !p.muted {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Folder Variants", "Target 1 amp", "sample.nam", "/ Search")
	for _, k := range "/missing" {
		sendLibrary(&p, k)
	}
	if sendLibrary(&p, tea.KeyEnter) != nil || sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("search triggered preview")
	}
	panelView(t, p, "No matches")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyEsc)
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, tea.KeyEnter)
	if !p.browser.visible || p.browser.pack != nil || p.chooser != nil || p.rig != original || s.Next != nil {
		t.Fatal(p.View().Content)
	}
}

func TestRigTonesRejectChangedSnapshot(t *testing.T) {
	p, s := testLibrary(t)
	if err := os.WriteFile(s.Entries[0].Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'u')
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	if sendLibrary(&p, tea.KeyEnter) != nil || p.muted || p.browser.visible || s.Next != nil {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Refresh Library first", "Live")
}

func TestTonesDisabled(t *testing.T) {
	p := ampPanel("")
	p.amp.Disabled = "Diagnostics"
	if sendLibrary(&p, 'o') != nil || sendLibrary(&p, tea.KeyF5) != nil || sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("scanned or loaded in fixed session")
	}
	panelView(t, p, "Switching unavailable", "Diagnostics", "Esc Back")
}
