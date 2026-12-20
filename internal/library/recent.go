package library

import (
	"cmp"
	"slices"
)

// The path hash survives catalog rescans. Only the resolved catalog index
// is used to change entries. Order is shared with the active recent list.
type recentDeletion struct {
	File  string `json:"file"`
	Order int    `json:"order"`
	id    int
}

func (s *Session) MarkRecent(id int) {
	s.files.forget(func(d *recentDeletion) bool { return d.id == id })
	s.Clock++
	s.Entries[id].Recent = s.Clock
	s.selection.dirty = true
}

func (s *Session) RemoveRecent(ids ...int) bool {
	step := make([]recentDeletion, 0, len(ids))
	for _, id := range ids {
		e := &s.Entries[id]
		if e.Recent > 0 {
			step = append(step, recentDeletion{File: fileKey(e.Path), Order: e.Recent, id: id})
		}
	}
	return s.files.remove(s, step, s.applyRecentDeletion)
}

func (s *Session) PurgeRecentHistory() {
	for i := range s.Entries {
		s.Entries[i].Recent = 0
	}
	s.Clock = 0
	s.files = deletionHistory[recentDeletion]{}
	s.offline.recent = nil
	s.selection.dirty = true
}

// HasOfflineRecent reports recent files kept for a temporarily missing
// folder. They are hidden from the tabs but still cleared by a purge.
func (s *Session) HasOfflineRecent() bool {
	return s.missingFolder() && len(s.offline.recent) > 0
}

func (s *Session) CanUndoRecentDeletion() bool { return len(s.files.undo) > 0 }
func (s *Session) CanRedoRecentDeletion() bool { return len(s.files.redo) > 0 }
func (s *Session) UndoRecentDeletion() bool    { return s.files.replay(s, false, s.applyRecentDeletion) }
func (s *Session) RedoRecentDeletion() bool    { return s.files.replay(s, true, s.applyRecentDeletion) }

func (s *Session) applyRecentDeletion(d *recentDeletion, redo bool) bool {
	e := &s.Entries[d.id]
	if redo {
		if e.Recent != d.Order {
			return false
		}
		e.Recent = 0
	} else {
		if e.Recent != 0 {
			return false
		}
		e.Recent = d.Order
	}
	return true
}

// Deleted files can be interleaved with active files. Preserve their relative
// positions across restarts, then renumber locally to avoid trusting counters.
func (s *Session) restoreRecent(state *selectionFile, ids map[string]int) {
	active := make(map[string]int, len(state.Recent))
	for i, key := range state.Recent {
		active[key] = i
	}
	seen := make(map[string]bool)
	s.files.restore(state.RecentUndo, state.RecentRedo, func(step []recentDeletion, redo bool) bool {
		if len(step) > MaxEntries-len(seen) {
			return false
		}
		for i := range step {
			d := &step[i]
			_, present := active[d.File]
			if seen[d.File] || present != redo || d.Order <= 0 {
				return false
			}
			seen[d.File] = true
			d.id = -1
			if id, ok := ids[d.File]; ok {
				d.id = id
			}
		}
		return true
	})
	s.files.forget(func(d *recentDeletion) bool { return d.id < 0 })
	// Legacy files and saves without outstanding deletions need only the
	// newest-first list. Redo references entries already in that list.
	ranks := state.RecentRanks
	if len(s.files.undo) == 0 {
		ranks = nil
	} else if !validRecentRanks(ranks, state.Recent, s.files.undo) {
		s.files = deletionHistory[recentDeletion]{}
		ranks = nil
	}
	type ranked struct {
		order int
		dest  *int
	}
	var items []ranked
	for i, key := range state.Recent {
		if id, ok := ids[key]; ok && active[key] == i {
			order := len(state.Recent) - i
			if ranks != nil {
				order = ranks[i]
			}
			items = append(items, ranked{order, &s.Entries[id].Recent})
		}
	}
	for _, step := range s.files.undo {
		for i := range step {
			items = append(items, ranked{step[i].Order, &step[i].Order})
		}
	}
	slices.SortStableFunc(items, func(a, b ranked) int { return cmp.Compare(a.order, b.order) })
	for _, item := range items {
		s.Clock++
		*item.dest = s.Clock
	}
	for _, step := range s.files.redo {
		for i := range step {
			step[i].Order = s.Entries[step[i].id].Recent
		}
	}
}

func validRecentRanks(ranks []int, recent []string, undo [][]recentDeletion) bool {
	if len(ranks) != len(recent) {
		return false
	}
	seen := make(map[int]bool, len(ranks))
	for i, rank := range ranks {
		if rank <= 0 || i > 0 && rank >= ranks[i-1] {
			return false
		}
		seen[rank] = true
	}
	for _, step := range undo {
		for _, d := range step {
			if seen[d.Order] {
				return false
			}
			seen[d.Order] = true
		}
	}
	return true
}
