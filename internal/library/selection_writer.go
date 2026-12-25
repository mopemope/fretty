package library

import (
	"maps"
	"slices"
	"sync"
)

// UI owns Session. The writer sees only detached snapshots, with one in
// flight and at most one waiting. Never hold the lock across a disk write.
type selectionWriter struct {
	mu      sync.Mutex
	pending *Session
	done    chan struct{}
	err     error
	save    func(*Session) error
}

func (s *Session) EnableAsyncSelection() {
	if s.writer == nil {
		s.writer = &selectionWriter{save: (*Session).SaveSelection}
	}
}

func cloneSteps[T any](steps [][]T) [][]T {
	out := slices.Clone(steps)
	for i, step := range steps {
		out[i] = slices.Clone(step)
	}
	return out
}

func (s *Session) detachedSelection() *Session {
	// Roots and folder names are immutable. Only entries carrying persistent
	// state are needed for the worker's sort and path hashing.
	count := 0
	for i := range s.Entries {
		if s.Entries[i].Favorite || s.Entries[i].Recent > 0 {
			count++
		}
	}
	c := &Catalog{roots: s.roots, folders: s.folders, Dir: s.Dir, Entries: make([]Entry, 0, count)}
	for i := range s.Entries {
		e := &s.Entries[i]
		if e.Favorite || e.Recent > 0 {
			c.Entries = append(c.Entries, Entry{Path: e.Path, Favorite: e.Favorite, Recent: e.Recent})
		}
	}
	out := &Session{Catalog: c, selection: s.selection, selectionBase: s.selectionRevision()}
	out.offline = offlineSelection{favorites: slices.Clone(s.offline.favorites), recent: slices.Clone(s.offline.recent)}
	out.selection.Positions = maps.Clone(s.selection.Positions)
	out.selection.Views = maps.Clone(s.selection.Views)
	for tab, v := range out.selection.Views {
		v.QueryHistory = slices.Clone(v.QueryHistory)
		out.selection.Views[tab] = v
	}
	out.files.undo, out.files.redo = cloneSteps(s.files.undo), cloneSteps(s.files.redo)
	out.queries.undo, out.queries.redo = cloneSteps(s.queries.undo), cloneSteps(s.queries.redo)
	for _, stack := range [][][]queryDeletion{out.queries.undo, out.queries.redo} {
		for _, step := range stack {
			for i := range step {
				step[i].Queries = slices.Clone(step[i].Queries)
			}
		}
	}
	return out
}

func (s *Session) QueueSelection() error {
	w := s.writer
	if w == nil {
		return s.SaveSelection()
	}
	if !s.selection.dirty {
		return nil
	}
	next := s.detachedSelection()
	s.selection.dirty = false
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = next
	w.err = nil
	if w.done == nil {
		w.done = make(chan struct{})
		go w.run()
	}
	return nil
}

func (w *selectionWriter) run() {
	w.mu.Lock()
	for w.pending != nil {
		next := w.pending
		w.pending = nil
		w.mu.Unlock()
		err := w.save(next)
		w.mu.Lock()
		w.err = err
	}
	close(w.done)
	w.done = nil
	w.mu.Unlock()
}

// Poll only from the UI. An older failure is superseded by a newer save.
func (s *Session) SelectionError() error {
	w := s.writer
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.done != nil || w.err == nil {
		return nil
	}
	err := w.err
	w.err = nil
	s.selection.dirty = true
	return err
}

func (s *Session) drainSelection() {
	if w := s.writer; w != nil {
		w.mu.Lock()
		done := w.done
		w.mu.Unlock()
		if done != nil {
			<-done
		}
		// Mark failed snapshots dirty for the synchronous retry.
		s.SelectionError()
	}
}
