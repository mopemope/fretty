package tui

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mopemope/fretty/internal/library"
)

// Attached to the session rather than a processor. A failed stream open
// discards the pending selection without incrementing its usage.
type toneHistory struct {
	toneStats
	changes           toneStats // Favorite intents, usage increments and recent loads since the last save.
	loaded, readOnly  bool
	pending, selected namChoice
	query             string
	order             int
}

type toneStats struct {
	Favorites map[string]bool
	Usage     map[string]int
	Recent    []string
}

func (e namChoice) identity() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(e.path+"\x00"+e.hash)))
}

func (h *toneHistory) restore() {
	if h.loaded {
		return
	}
	h.loaded = true
	var stats toneStats
	if err := library.ToneUsage.Load(&stats); err != nil || len(stats.Recent) > 32 {
		h.readOnly = true
		return
	}
	h.toneStats = stats
}

func (h *toneHistory) save() bool {
	if len(h.changes.Favorites) == 0 && len(h.changes.Usage) == 0 {
		return true
	}
	if h.readOnly {
		return false
	}
	var latest toneStats
	err := library.ToneUsage.Update(&latest, func() error {
		if len(latest.Recent) > 32 {
			return errors.New("Invalid tone history")
		}
		for key, on := range h.changes.Favorites {
			latest.setFavorite(key, on)
		}
		for key, count := range h.changes.Usage {
			latest.addUses(key, count)
		}
		// Replay oldest first to preserve this session's order.
		for _, key := range slices.Backward(h.changes.Recent) {
			latest.touch(key)
		}
		return nil
	})
	if err != nil {
		return false
	}
	h.toneStats, h.changes = latest, toneStats{}
	return true
}

var toneOrders = []string{"All", "Favorites", "Recent", "Frequent"}

func (h *toneHistory) used(choice namChoice) {
	if choice.hash == "" {
		return
	}
	key := choice.identity()
	h.addUses(key, 1)
	h.touch(key)
	h.changes.addUses(key, 1)
	h.changes.touch(key)
}

func (s *toneStats) addUses(key string, count int) {
	if s.Usage == nil {
		s.Usage = make(map[string]int)
	}
	s.Usage[key] += count
}

func (s *toneStats) touch(key string) {
	s.Recent = slices.DeleteFunc(s.Recent, func(v string) bool { return key == v })
	s.Recent = append([]string{key}, s.Recent...)
	s.Recent = s.Recent[:min(len(s.Recent), 32)]
}

func (s *toneStats) setFavorite(key string, on bool) {
	if !on {
		delete(s.Favorites, key)
		return
	}
	if s.Favorites == nil {
		s.Favorites = make(map[string]bool)
	}
	s.Favorites[key] = true
}

func (c *chooser) orderTones() {
	h := c.history
	if h == nil {
		return
	}
	switch h.order {
	case 1:
		c.visible = slices.DeleteFunc(c.visible, func(e namChoice) bool { return !h.Favorites[e.identity()] })
	case 2:
		available := make(map[string]namChoice, len(c.visible))
		for _, e := range c.visible {
			available[e.identity()] = e
		}
		c.visible = c.visible[:0]
		for _, e := range h.Recent {
			if e, ok := available[e]; ok {
				c.visible = append(c.visible, e)
			}
		}
	case 3:
		counts := make(map[namChoice]int, len(c.visible))
		for _, e := range c.visible {
			counts[e] = h.Usage[e.identity()]
		}
		slices.SortStableFunc(c.visible, func(a, b namChoice) int { return cmp.Compare(counts[b], counts[a]) })
	}
}

func (c *chooser) rememberTone() {
	if c.history == nil || !c.scanned {
		return
	}
	h := c.history
	h.query = c.query
	choice := c.selected
	if c.editing == "Search" {
		choice = c.beforeSearch
	}
	if choice.hash != "" {
		h.selected = choice
	}
}

func (c *chooser) changeOrder(key string) {
	h := c.history
	if key == "f" {
		if c.selected.hash == "" {
			return
		}
		key := c.selected.identity()
		h.setFavorite(key, !h.Favorites[key])
		if h.changes.Favorites == nil {
			h.changes.Favorites = make(map[string]bool)
		}
		h.changes.Favorites[key] = h.Favorites[key]
	} else {
		h.order = (h.order + 1) % len(toneOrders)
	}
	saved := !h.loaded || h.save()
	c.filter()
	if c.selected.hash == "" {
		c.selected = namChoice{}
		if c.matches > 0 {
			c.selected = c.visible[0]
		}
	}
	c.list.reset(c.visible)
	c.status = toneOrders[h.order] + " · f Favorite  s Sort"
	if !saved {
		c.status = "Cannot save favorites · session only"
	}
}

const noticeDuration = 4 * time.Second

func (p *panel) successNotice(msg string) {
	p.saveNotice = msg
	p.errorNotice = ""
	p.expiringNotice = msg
	p.noticeDeadline = time.Now().Add(noticeDuration)
}

func (p panel) noticeRow() string {
	if p.saveNotice == p.expiringNotice && !p.noticeDeadline.IsZero() {
		return "✓ " + p.saveNotice
	}
	if p.noticeError() {
		return "× " + p.saveNotice + " · Esc Dismiss"
	}
	return p.saveNotice
}
func (p panel) noticeError() bool { return p.saveNotice != "" && p.saveNotice == p.errorNotice }

func (p *panel) failureNotice(msg string) {
	p.errorNotice, p.saveNotice = msg, msg
	p.expiringNotice = ""
}
