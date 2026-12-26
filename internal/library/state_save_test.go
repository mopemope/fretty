package library

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/mopemope/fretty/internal/config"
)

func saveTestOpen(t *testing.T, cfg config.Config, async bool) *Session {
	t.Helper()
	c, err := ScanEditor(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{Catalog: c}
	s.RestoreSelection()
	if s.ShowError != nil {
		t.Fatal(s.ShowError)
	}
	if async {
		s.EnableAsyncSelection()
	}
	return s
}

func saveTestCatalog(t *testing.T) config.Config {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	base, p := fixture(t)
	cfg := config.Config{RigDir: t.TempDir(), AssetDirs: config.AssetDirs{ModelDir: base}}
	if err := SaveAs(cfg.RigDir, "intro.json", p); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func saveTestIndex(t *testing.T, s *Session, kind string) int {
	t.Helper()
	for i, e := range s.Entries {
		if e.Kind == kind {
			return i
		}
	}
	t.Fatalf("missing %q in test catalog", kind)
	return -1
}

func saveTestFlush(s *Session) error {
	if err := s.QueueSelection(); err != nil {
		return err
	}
	return s.SaveSelection()
}

func TestLibrarySaveOfflineSelection(t *testing.T) {
	for _, async := range []bool{false, true} {
		t.Run(map[bool]string{false: "sync", true: "async"}[async], func(t *testing.T) {
			cfg := saveTestCatalog(t)
			s := saveTestOpen(t, cfg, async)
			i := saveTestIndex(t, s, "rig")
			s.ToggleFavorite(i)
			s.MarkRecent(i)
			if err := saveTestFlush(s); err != nil {
				t.Fatal(err)
			}
			// Simulate temporary loss of the configured Rig directory.
			parked := filepath.Join(t.TempDir(), "parked")
			if err := os.Rename(cfg.RigDir, parked); err != nil {
				t.Fatal(err)
			}
			s = saveTestOpen(t, cfg, async)
			if !s.HasOfflineRecent() || len(s.offline.favorites) != 1 {
				t.Fatal("offline metadata not loaded")
			}
			s.ToggleFavorite(saveTestIndex(t, s, "nam"))
			if err := saveTestFlush(s); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(parked, cfg.RigDir); err != nil {
				t.Fatal(err)
			}
			s = saveTestOpen(t, cfg, async)
			e := s.Entries[saveTestIndex(t, s, "rig")]
			if !e.Favorite || e.Recent == 0 {
				t.Error("lost metadata for missing folder")
			}
		})
	}
}

func TestLibrarySaveShowConflict(t *testing.T) {
	cfg := saveTestCatalog(t)
	a, b := saveTestOpen(t, cfg, true), saveTestOpen(t, cfg, true)
	rig := a.Entries[saveTestIndex(t, a, "rig")]
	first := a.Show
	first.Songs = append(first.Songs, Song{Name: "Intro", BPM: 120, Rig: Reference(rig.Path, rig.Hash)})
	if err := a.SaveShow(first); err != nil {
		t.Fatal(err)
	}
	if len(saveTestOpen(t, cfg, true).Show.Songs) != 1 {
		t.Fatal("initial save failed")
	}
	second := b.Show
	second.Bindings = append(second.Bindings, Binding{Action: "Delay", CC: 23})
	for range 2 {
		if err := b.SaveShow(second); !errors.Is(err, ErrStateChanged) || len(b.Show.Bindings) != 0 {
			t.Fatal("stale save must fail without publishing the binding", err)
		}
	}
	after := saveTestOpen(t, cfg, true).Show

	if len(after.Bindings) != 0 || len(after.Songs) != 1 || after.Songs[0].Name != "Intro" {
		t.Error("stale Show overwrote a song")
	}
}

func TestLibrarySaveSlotConflict(t *testing.T) {
	cfg := saveTestCatalog(t)
	initial := saveTestOpen(t, cfg, false)
	initial.RememberHelpPage(2)
	if err := initial.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	a, b := saveTestOpen(t, cfg, true), saveTestOpen(t, cfg, true)
	rig := a.Entries[saveTestIndex(t, a, "rig")]
	if err := a.AssignRigSlot(0, rig); err != nil {
		t.Fatal(err)
	}
	if err := saveTestFlush(a); err != nil {
		t.Fatal(err)
	}
	if _, status := saveTestOpen(t, cfg, true).ResolveRigSlot(0); status != RigSlotReady {
		t.Fatal(status)
	}
	b.ToggleFavorite(saveTestIndex(t, b, "nam"))
	for range 2 {
		if err := saveTestFlush(b); !errors.Is(err, ErrStateChanged) || !b.selection.dirty {
			t.Fatal("stale selection must remain unsaved", err)
		}
	}
	final := saveTestOpen(t, cfg, true)
	_, status := final.ResolveRigSlot(0)

	if status != RigSlotReady || final.Entries[saveTestIndex(t, final, "nam")].Favorite {
		t.Error("stale selection overwrote a slot assignment")
	}
}

func TestLibrarySaveRevision(t *testing.T) {
	cfg := saveTestCatalog(t)
	s := saveTestOpen(t, cfg, false)
	if err := s.SaveShow(Show{Channel: 1}); err != nil {
		t.Fatal(err)
	}
	path, err := s.showPath()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := openScanDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveShow(Show{Channel: 2}); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatal("directory lock ignored", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveShow(Show{Channel: 2}); err != nil {
		t.Fatal(err)
	}
	stale := saveTestOpen(t, cfg, false)
	if err := s.SaveShow(Show{Channel: 3}); err != nil {
		t.Fatal(err)
	}
	if err := stale.SaveShow(Show{Channel: 4}); !errors.Is(err, ErrStateChanged) {
		t.Fatal("stale update", err)
	}
	if got := saveTestOpen(t, cfg, false).Show.Channel; got != 3 {
		t.Fatal(got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveShow(Show{Channel: 4}); !errors.Is(err, ErrStateChanged) {
		t.Fatal("recreated deleted show", err)
	}
}
