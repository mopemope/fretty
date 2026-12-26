package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestFirstNAMHelpAndLibrary(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.toml")
	const settings = "schema_version = 1\n[audio]\ninput_device = 'in'\noutput_device = 'out'\n"
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	makePanel := func() panel {
		t.Helper()
		cfg, err := config.LoadResolved(path)
		if err != nil {
			t.Fatal(err)
		}
		c, err := library.ScanEditor(cfg)
		if err != nil {
			t.Fatal(err)
		}
		p := newPanel(&dsp.Controls{}, "BYPASS", config.Preset{})
		p.browser = newBrowser(&library.Session{Catalog: c, Offline: true}, config.Preset{Rig: &dsp.Rig{}})
		return p
	}
	for _, size := range [][2]int{{38, 10}, {80, 24}} {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		amp := newPanel(&dsp.Controls{}, "BYPASS", config.Preset{})
		amp.width, amp.height = size[0], size[1]
		if err := os.RemoveAll(filepath.Join(root, "models")); err != nil {
			t.Fatal(err)
		}
		sendLibrary(&amp, '?')
		checkLibraryView(t, amp, "Muted", "m Mute", "No NAM needed for dry play", "Add your first NAM")
		write(settings)
		p := makePanel()
		p.width, p.height = size[0], size[1]
		checkLibraryView(t, p, "model_dir unset", "F2 Paths", "F5 Refresh")
		sendLibrary(&p, '?')
		sendLibrary(&p, '6')
		checkLibraryView(t, p, "No NAM needed for dry play", "Add your first NAM", "model_dir", "[audio]", "F5 Rescan")
		sendLibrary(&p, tea.KeyEsc)

		write("model_dir = 'models'\n" + settings)
		missing := makePanel()
		missing.width, missing.height = size[0], size[1]
		checkLibraryView(t, missing, "NAM folder unavailable", "F2 Paths")
		modelDir := filepath.Join(root, "models")
		if err := os.Mkdir(modelDir, 0700); err != nil {
			t.Fatal(err)
		}
		rescanLibrary(t, &p)
		checkLibraryView(t, p, "No usable NAM files", "F5 Refresh")

		model, err := os.ReadFile("../nam/testdata/synthetic.nam")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(modelDir, "sample.nam"), model, 0600); err != nil {
			t.Fatal(err)
		}
		rescanLibrary(t, &p)
		checkLibraryView(t, p, "sample.nam", "Add to draft")
		for _, key := range []rune{'/', 'x', tea.KeyEnter} {
			sendLibrary(&p, key)
		}
		checkLibraryView(t, p, "clears search")
	}
}

func TestUnsupportedFirstNAMStaysSelected(t *testing.T) {
	for _, size := range [][2]int{{38, 10}, {80, 24}} {
		p, session := testLibrary(t)
		path := filepath.Join(session.Dir, "a-unsupported.nam")
		bad := []byte(`{"sample_rate":44100,"version":"0.5.4","architecture":"Linear","config":{"receptive_field":1,"bias":false},"weights":[1]}`)
		if err := os.WriteFile(path, bad, 0600); err != nil {
			t.Fatal(err)
		}
		p.width, p.height = size[0], size[1]
		sendLibrary(&p, 'i')
		rescanLibrary(t, &p)
		sendLibrary(&p, tea.KeyHome)
		if chosen := p.browser.entry().Path; chosen != path {
			t.Fatal("wrong starting candidate", chosen)
		}
		checkLibraryView(t, p, "44.1k≠48k")
		sendLibrary(&p, '+')
		original := p.controls
		cmd := sendLibrary(&p, 'v')
		if cmd == nil {
			t.Fatal("preview did not prepare the selected Rig")
		}
		m, quit := p.Update(cmd())
		p = m.(panel)
		if quit != nil || p.controls != original || p.browser.entry().Path != path ||
			len(p.browser.draft.Preset.Rig.Blocks) != 2 || session.Next != nil || !p.muted {
			t.Fatal("candidate failure changed the active sound, draft or selection")
		}
		if !strings.Contains(p.browser.status, "48000 Hz") {
			t.Fatal(p.browser.status)
		}
		checkLibraryView(t, p, "Switch failed", "Muted", "v Preview")
	}
}
