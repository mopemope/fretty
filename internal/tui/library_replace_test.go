package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestReplaceDirtyRig(t *testing.T) {
	for _, name := range []string{"preset.toml", "saved.toml"} {
		t.Run(name, func(t *testing.T) {
			p, s := testLibrary(t)
			path := filepath.Join(s.Dir, name)
			if name == "preset.toml" {
				if err := os.WriteFile(path, []byte("schema_version=1\nname='tone'\ninput_db=0\noutput_db=-12\nmodel_file='sample.nam'"), 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := library.SaveAs(s.Dir, name, p.browser.draft.Preset); err != nil {
				t.Fatal(err)
			}
			if err := s.IncludeSaved(name); err != nil {
				t.Fatal(err)
			}
			sendLibrary(&p, 'i')
			b := p.browser
			b.filter()
			for i, id := range b.ids {
				if s.Entries[id].Path == path {
					b.cursor = i
				}
			}
			b.draft.Rename("keep")
			for _, key := range []rune{tea.KeyEnter, '+'} {
				if sendLibrary(&p, key) != nil || !strings.Contains(p.View().Content, name) {
					t.Fatal(p.View().Content)
				}
				if _, cmd := p.Update(tea.KeyPressMsg{Code: 'y', IsRepeat: true}); cmd != nil {
					t.Fatal("repeat")
				}
				sendLibrary(&p, tea.KeyEsc)
				if b.draft.Preset.Name != "keep" || b.prompt != "" || b.entry().Recent != 0 {
					t.Fatal("cancel")
				}
			}
			sendLibrary(&p, '+')
			cmd := sendLibrary(&p, 'y')
			if cmd == nil {
				t.Fatal("confirmation")
			}
			p.Update(cmd())
			if b.unsaved() || b.draft.Preset.Name == "keep" || b.entry().Recent == 0 {
				t.Fatal(p.View().Content)
			}
			sendLibrary(&p, 'u')
			if b.draft.Preset.Name != "keep" {
				t.Fatal("undo")
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			sendLibrary(&p, tea.KeyEnter)
			cmd = sendLibrary(&p, 'y')
			if cmd == nil {
				t.Fatal("retry")
			}
			p.Update(cmd())
			if !b.unsaved() || b.draft.Preset.Name != "keep" {
				t.Fatal("lost draft on error")
			}
		})
	}
}
