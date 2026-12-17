package library

import "slices"

// One step can span several tabs. Both kinds of history use the same bounded
// stacks, but only their owners know how to remove or restore an item.
type deletionHistory[T any] struct {
	undo, redo [][]T
}

// Initial deletion and redo use the same application path.
func (h *deletionHistory[T]) remove(s *Session, step []T, apply func(*T, bool) bool) bool {
	step = applyStep(step, true, apply)
	if len(step) == 0 {
		return false
	}
	h.undo = push(h.undo, step)
	h.redo = nil
	s.selection.dirty = true
	return true
}

// Only changes actually applied are eligible for the inverse operation.
func (h *deletionHistory[T]) replay(s *Session, redo bool, apply func(*T, bool) bool) bool {
	from, to := &h.undo, &h.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return false
	}
	last := len(*from) - 1
	step := (*from)[last]
	*from = slices.Delete(*from, last, last+1)
	kept := applyStep(step, redo, apply)
	if len(kept) > 0 {
		*to = push(*to, kept)
	}
	s.selection.dirty = true
	return true
}

func applyStep[T any](step []T, redo bool, apply func(*T, bool) bool) []T {
	kept := step[:0]
	for i := range step {
		if apply(&step[i], redo) {
			kept = append(kept, step[i])
		}
	}
	clear(step[len(kept):])
	return kept
}

func (h *deletionHistory[T]) restore(undo, redo [][]T, valid func([]T, bool) bool) {
	if len(undo)+len(redo) > undoLimit {
		return
	}
	for _, stack := range []struct {
		steps [][]T
		redo  bool
	}{{undo, false}, {redo, true}} {
		for _, step := range stack.steps {
			if len(step) == 0 || !valid(step, stack.redo) {
				return
			}
		}
	}
	h.undo, h.redo = undo, redo
}

// Re-selecting an item supersedes its old deletion in either direction.
// Keep the rest of each bulk operation intact.
func (h *deletionHistory[T]) forget(remove func(T) bool) {
	for _, stack := range []*[][]T{&h.undo, &h.redo} {
		for i, step := range *stack {
			(*stack)[i] = slices.DeleteFunc(step, remove)
		}
		*stack = slices.DeleteFunc(*stack, func(step []T) bool { return len(step) == 0 })
	}
}
