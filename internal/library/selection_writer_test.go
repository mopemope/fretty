package library

import (
	"errors"
	"testing"
	"time"
)

func TestAsyncSelectionCoalescesAndFlushes(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	fresh := func() *Session {
		return &Session{Catalog: &Catalog{roots: []string{root}, Entries: []Entry{{Path: "a"}, {Path: "b"}}}}
	}
	s := fresh()
	s.EnableAsyncSelection()
	started, release := make(chan struct{}), make(chan struct{})
	writes := 0
	s.writer.save = func(snapshot *Session) error {
		writes++
		if writes == 1 {
			close(started)
			<-release
			if snapshot.View("nam").QueryHistory[0] != "amp" || len(snapshot.queries.undo[0][0].Queries) != 1 || !snapshot.CanUndoRecentDeletion() {
				t.Error("aliased snapshot")
			}
		}
		return snapshot.SaveSelection()
	}
	ids := []int{0, 1}
	s.MarkRecent(0)
	s.RemoveRecent(0)
	s.SetView("nam", TabView{QueryHistory: []string{"amp", "cab"}})
	s.DeleteQueries([]string{"nam"}, "cab")
	s.Remember("nam", ids, 0)
	if err := s.QueueSelection(); err != nil {
		t.Fatal(err)
	}
	<-started
	s.UndoQueryDeletion()
	s.UndoRecentDeletion()
	s.ToggleFavorite(1)
	for i := range 100 {
		s.Remember("nam", ids, i%2)
		if err := s.QueueSelection(); err != nil {
			t.Fatal(err)
		}
	}
	s.RemoveRecent(0)
	s.DeleteQueries([]string{"nam"}, "cab")
	s.QueueSelection()
	close(release)
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	if writes != 2 {
		t.Fatal(writes)
	}
	next := fresh()
	next.RestoreSelection()
	if next.Cursor("nam", ids) != 1 || !next.Entries[1].Favorite || !next.UndoRecentDeletion() || !next.UndoQueryDeletion() || len(next.View("nam").QueryHistory) != 2 {
		t.Fatal(next.selection)
	}
}

func TestAsyncSelectionRetryAndSwitch(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	old := &Catalog{roots: []string{t.TempDir()}}
	s := &Session{Catalog: old}
	s.EnableAsyncSelection()
	failure := errors.New("save failed")
	s.writer.save = func(*Session) error { return failure }
	s.RememberHelpPage(2)
	s.QueueSelection()
	deadline := time.Now().Add(3 * time.Second)
	for s.SelectionError() == nil {
		if time.Now().After(deadline) {
			t.Fatal("missing failure")
		}
		time.Sleep(time.Millisecond)
	}
	if !s.selection.dirty || s.SelectionError() != nil {
		t.Fatal("failure not acknowledged")
	}
	s.QueueSelection()
	next := &Session{Catalog: &Catalog{roots: []string{t.TempDir()}}}
	if err := s.SwitchLibrary(next); err != nil {
		t.Fatal(err)
	}
	persisted := &Session{Catalog: old}
	persisted.RestoreSelection()
	if persisted.HelpPage() != 2 || s.HelpPage() == 2 {
		t.Fatal("state crossed folder boundary")
	}
}

func TestAsyncPurgeIsFinal(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	fresh := func() *Session {
		return &Session{Catalog: &Catalog{roots: []string{root}, Entries: []Entry{{Path: "a"}}}}
	}
	s := fresh()
	s.EnableAsyncSelection()
	for range 32 {
		s.MarkRecent(0)
		s.SetView("nam", TabView{QueryHistory: []string{"clean", "drive"}})
		s.QueueSelection()
		s.DeleteQueries([]string{"nam"}, "drive")
		s.RemoveRecent(0)
		s.QueueSelection()
		s.PurgeQueryHistory()
		s.PurgeRecentHistory()
		s.QueueSelection()
	}
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	next := fresh()
	if err := next.readSelection(); err != nil {
		t.Fatal(err)
	}
	if next.HasQueryData() || next.Entries[0].Recent != 0 || next.CanUndoRecentDeletion() || next.CanRedoRecentDeletion() {
		t.Fatal("stale history after purge")
	}
}
