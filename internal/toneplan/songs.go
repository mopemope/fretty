package toneplan

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
)

// Labels stay out of PlanSpec, staged batches and ordinary history.
type SongKey struct {
	Artist  string `json:"artist,omitempty"`
	Song    string `json:"song"`
	Section string `json:"section"`
}

type SongEntry struct {
	SongKey
	Revision string `json:"revision"`
}

type savedSong struct {
	SongEntry
	Plan PlanSpec `json:"plan"`
}

// Reject explicitly empty search filters so a missing title cannot turn
// a targeted lookup into a request for the entire library.
type songFilter struct {
	Artist  *string `json:"artist"`
	Song    *string `json:"song"`
	Section *string `json:"section"`
	Offset  int     `json:"offset"`
}

func (q songFilter) key() (SongKey, bool) {
	value := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	for _, v := range []*string{q.Artist, q.Song, q.Section} {
		if v != nil && *v == "" {
			return SongKey{}, false
		}
	}
	k := SongKey{value(q.Artist), value(q.Song), value(q.Section)}
	return k.lower(), k.valid()
}

func (k SongKey) valid() bool {
	for _, v := range []string{k.Artist, k.Song, k.Section} {
		if clean(v) != v || strings.TrimSpace(v) != v || v == "." || v == ".." {
			return false
		}
	}
	return true
}

func (k SongKey) lower() SongKey {
	return SongKey{strings.ToLower(k.Artist), strings.ToLower(k.Song), strings.ToLower(k.Section)}
}

func (k SongKey) matches(q SongKey) bool {
	k = k.lower()
	return strings.Contains(k.Artist, q.Artist) && strings.Contains(k.Song, q.Song) && strings.Contains(k.Section, q.Section)
}

func songResult(entries ...SongEntry) Result {
	return Result{Version: 1, Code: "ok", Count: len(entries), Songs: entries}
}

func songError(code, hint string) Result {
	return Result{Version: 1, Code: code, Hints: []string{hint}}
}

func songChanged() Result {
	return songError("song_changed", "Find the current song part again. Confirm the exact revision before replacing or deleting it.")
}

// A single saved plan must also work as a standalone evaluation. Flatten
// refinement steps, pin only library references and recheck every asset.
func songPlan(ctx context.Context, p PlanSpec) Result {
	if p.Amp.downloaded() || p.Cab != nil && p.Cab.downloaded() {
		return Failure(Invalid)
	}
	if _, err := p.annotated(); err != nil {
		return Failure(err)
	}
	v, err := p.controls()
	if err != nil {
		return Failure(err)
	}
	_, c, err := catalog(ctx, "")
	if err != nil {
		return Failure(err)
	}
	r, _ := (&Resolver{Catalog: c}).resolvePlans(ctx, []PlanSpec{v.snapshot(p)})
	return r
}

// PrepareSong performs slow asset resolution in the worker. Only the caller
// that accepts the result may commit a write, after queued cancellations.
func PrepareSong(ctx context.Context, op string, data []byte) (Result, func() Result) {
	if ctx.Err() != nil {
		return Failure(cancelled), nil
	}
	switch op {
	case "song_find":
		var q songFilter
		if Decode(data, &q) != nil || q.Offset < 0 || q.Offset >= MaxSongs {
			return Failure(Invalid), nil
		}
		filter, ok := q.key()
		if !ok {
			return Failure(Invalid), nil
		}
		rows, err := readSongs()
		if err != nil {
			return songsUnavailable(), nil
		}
		offset := q.Offset
		r := songResult()
		for _, row := range rows {
			if !row.SongKey.matches(filter) {
				continue
			}
			if offset > 0 {
				offset--
				continue
			}
			if r.Count == 8 {
				r.NextOffset = new(q.Offset + r.Count)
				break
			}
			r.Songs = append(r.Songs, row.SongEntry)
			r.Count++
		}
		return r, nil
	case "song_load", "song_delete":
		var q struct {
			Revision string `json:"revision"`
		}
		if Decode(data, &q) != nil || !validRevision(q.Revision) {
			return Failure(Invalid), nil
		}
		if op == "song_delete" {
			return Result{}, func() Result { return changeSong(ctx, nil, q.Revision) }
		}
		rows, err := readSongs()
		if err != nil {
			return songsUnavailable(), nil
		}
		for _, row := range rows {
			if row.Revision != q.Revision {
				continue
			}
			plan := songPlan(ctx, row.Plan)
			if plan.Code != "ok" {
				return plan, nil
			}
			r := songResult(row.SongEntry)
			r.PlanResult = &plan
			return r, nil
		}
		return songChanged(), nil
	case "song_save":
		var q struct {
			SongKey
			pick
			Replace *string `json:"replace_revision"`
		}
		if Decode(data, &q) != nil || !q.validKey() || !q.pick.valid() || q.Replace != nil && !validRevision(*q.Replace) {
			return Failure(Invalid), nil
		}
		var queue proposalSnapshot
		p, err := queue.selectPlan(q.pick)
		if err != nil {
			return Failure(err), nil
		}
		plan := songPlan(ctx, p)
		if plan.Code != "ok" {
			return plan, nil
		}
		entry := savedSong{SongEntry{q.SongKey, rand.Text()}, plan.Plans[0]}
		var previous string
		if q.Replace != nil {
			previous = *q.Replace
		}
		return Result{}, func() Result { return changeSong(ctx, &entry, previous) }
	default:
		return Failure(Invalid), nil
	}
}

func (k SongKey) validKey() bool { return k.valid() && k.Song != "" && k.Section != "" }

func validRevision(s string) bool { return batchName.MatchString(s + ".plan") }

// The revision check and publication share a writer lock. A stale find
// result can never authorize a change to a later replacement.
func changeSong(ctx context.Context, next *savedSong, revision string) Result {
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	store, err := openSongs(next != nil && revision == "")
	if err != nil {
		return songsUnavailable()
	}
	if store == nil {
		return songChanged()
	}
	defer store.close()
	if store.lockWriter() != nil {
		return songsUnavailable()
	}
	rows, err := store.read()
	if err != nil {
		return songsUnavailable()
	}
	i := slices.IndexFunc(rows, func(row savedSong) bool {
		if next == nil {
			return row.Revision == revision
		}
		return row.lower() == next.lower()
	})
	if i < 0 && revision != "" || i >= 0 && rows[i].Revision != revision {
		return songChanged()
	}
	var entry SongEntry
	if i >= 0 {
		entry = rows[i].SongEntry
		rows = slices.Delete(rows, i, i+1)
	}
	if next != nil {
		if len(rows) >= MaxSongs {
			return songError("song_limit", "Remove an unused song part with explicit approval before adding another.")
		}
		entry = next.SongEntry
		rows = slices.Insert(rows, 0, *next)
	}
	return store.publish(rows, entry)
}

func (s *songStore) publish(rows []savedSong, entry SongEntry) Result {
	if err := s.replace(rows); err != nil {
		return songsUnavailable()
	}
	if err := s.lock.Sync(); err != nil {
		return songError("songs_unavailable", "The change is visible but may not survive a crash. Find the song part again before retrying.")
	}
	return songResult(entry)
}
