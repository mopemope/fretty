package tui

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"time"

	"github.com/mopemope/fretty/internal/library"
)

// Attached to the session rather than a processor. A failed stream open
// discards the pending selection without incrementing its usage.
type toneHistory struct {
	toneStats
	loaded, readOnly, dirty bool
	pending, selected       namChoice
	query                   string
	order                   int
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
	if !h.dirty {
		return true
	}
	if h.readOnly || library.ToneUsage.Save(h.toneStats) != nil {
		return false
	}
	h.dirty = false
	return true
}

var toneOrders = []string{"All", "Favorites", "Recent", "Frequent"}

func (h *toneHistory) used(choice namChoice) {
	if choice.hash == "" {
		return
	}
	if h.Usage == nil {
		h.Usage = make(map[string]int)
	}
	key := choice.identity()
	h.dirty = true
	h.Usage[key]++
	h.Recent = slices.DeleteFunc(h.Recent, func(v string) bool { return key == v })
	h.Recent = append([]string{key}, h.Recent...)
	h.Recent = h.Recent[:min(len(h.Recent), 32)]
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
		if h.Favorites == nil {
			h.Favorites = make(map[string]bool)
		}
		key := c.selected.identity()
		if h.Favorites[key] {
			delete(h.Favorites, key)
		} else {
			h.Favorites[key] = true
		}
		h.dirty = true
	} else {
		h.order = (h.order + 1) % len(toneOrders)
	}
	c.filter()
	if c.selected.hash == "" {
		c.selected = namChoice{}
		if c.matches > 0 {
			c.selected = c.visible[0]
		}
	}
	c.list.reset(c.visible)
	c.status = toneOrders[h.order] + " · f Favorite  s Sort"
	if h.loaded && !h.save() {
		c.status = "Cannot save favorites · session only"
	}
}

func (p *panel) successNotice(msg string) {
	p.saveNotice = msg
	p.errorNotice = ""
	p.expiringNotice = msg
	p.noticeDeadline = time.Now().Add(4 * time.Second)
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
