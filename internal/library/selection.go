package library

import (
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// File identities resolve only through the current catalog.
type selection struct {
	HelpPage  int                   `json:"help_page,omitzero"`
	Tab       string                `json:"tab"`
	Positions map[string]position   `json:"positions"`
	Views     map[string]TabView    `json:"views,omitempty"`
	RigSlots  [RigSlotCount]rigSlot `json:"rig_slots,omitzero"`
	dirty     bool
}

const RigSlotCount = 3

type rigSlot struct {
	File string `json:"file,omitempty"`
	Hash string `json:"sha256,omitempty"`
}

type RigSlotStatus string

const (
	RigSlotEmpty   RigSlotStatus = "Empty"
	RigSlotReady   RigSlotStatus = "Ready"
	RigSlotMissing RigSlotStatus = "Missing"
	RigSlotChanged RigSlotStatus = "Changed"
)

// Keep the original tab and position fields at the top level. Each catalog
// entry can appear in both lists, once per list.
type selectionFile struct {
	selection
	RecentUndo  [][]recentDeletion `json:"recent_undo,omitempty"`
	RecentRedo  [][]recentDeletion `json:"recent_redo,omitempty"`
	RecentRanks []int              `json:"recent_ranks,omitempty"`
	QueryUndo   [][]queryDeletion  `json:"query_undo,omitempty"`
	QueryRedo   [][]queryDeletion  `json:"query_redo,omitempty"`
	Favorites   []string           `json:"favorites,omitempty"`
	Recent      []string           `json:"recent,omitempty"` // Most recent first.
}

// QueryInputLimit is the byte threshold for starting another UTF-8 rune.
const QueryInputLimit = 160
const queryHistoryLimit = 20

// 64 KiB covers cursors and five tabs of 20 queries, including JSON
// escaping. The two file lists use quoted SHA256 hashes.
// Each operation can hold all five tabs, including escaped queries and keys.
// Each file can occur in at most one deletion step across both stacks.
const selectionLimit = (64 << 10) + MaxEntries*(2*68+144) + undoLimit*(40<<10)

type position struct {
	File string `json:"file"` // SHA256 of the path, not the asset contents.
	Row  int    `json:"row"`
	id   int    // Catalog indices are stable for the lifetime of a session.
}

func (s *Session) ActiveTab() string { return s.selection.Tab }

func (s *Session) HelpPage() int { return s.selection.HelpPage }

func (s *Session) RememberHelpPage(page int) {
	if page > 0 && page != s.selection.HelpPage {
		s.selection.HelpPage = page
		s.selection.dirty = true
	}
}

// TabView is independent of the cursor, including when no entries match.
type TabView struct {
	QueryHistory  []string `json:"query_history,omitzero"` // Newest first.
	Query         string   `json:"query,omitempty"`
	FavoritesOnly bool     `json:"favorites_only"`
	RecentFirst   bool     `json:"recent_first"`
}

func (v *TabView) SetQuery(query string) {
	v.Query = query
	v.QueryHistory = cleanQueryHistory(append([]string{query}, v.QueryHistory...))
}

// CommitQuery records a new search even if the same text was just restored.
// A previous deletion must not remove that new search on redo.
func (s *Session) CommitQuery(tab, query string) {
	v := s.View(tab)
	v.SetQuery(query)
	if query != "" {
		s.queries.forget(func(d *queryDeletion) bool {
			if d.Tab == tab {
				d.Queries = slices.DeleteFunc(d.Queries, func(q string) bool { return q == query })
			}
			return len(d.Queries) == 0
		})
	}
	s.SetView(tab, v)
}

func validQuery(q string) bool {
	// Legacy input could finish a rune started just before the byte limit.
	if len(q) > QueryInputLimit {
		_, size := utf8.DecodeLastRuneInString(q)
		if len(q)-size >= QueryInputLimit {
			return false
		}
	}
	return strings.IndexFunc(q, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

// Recalled text is displayed directly in the prompt.
func cleanQueryHistory(queries []string) []string {
	history := make([]string, 0, queryHistoryLimit)
	for _, q := range queries {
		if q == "" || !validQuery(q) || slices.Contains(history, q) {
			continue
		}
		history = append(history, q)
		if len(history) == queryHistoryLimit {
			break
		}
	}
	return history
}

func (s *Session) View(tab string) TabView { return s.selection.Views[tab] }

func (s *Session) SetView(tab string, view TabView) {
	if s.selection.Views == nil {
		s.selection.Views = make(map[string]TabView)
	}
	s.selection.Views[tab] = view
	s.selection.dirty = true
}

// Each undo step holds only deleted queries, never the tab's active filters.
// Count from the oldest end so later searches stay at the front.
type queryDeletion struct {
	Tab     string   `json:"tab"`
	Queries []string `json:"queries"`
	Older   int      `json:"older"`
}

// Validate entire steps before replay. In particular, undo can put stored
// strings back into the terminal prompt and uses Older as a slice offset.
func validQueryStep(step []queryDeletion, _ bool) bool {
	if len(step) > 5 {
		return false
	}
	seen := make(map[string]bool, len(step))
	for _, d := range step {
		switch d.Tab {
		case "all", "nam", "ir", "preset", "rig":
		default:
			return false
		}
		if seen[d.Tab] || d.Older < 0 || d.Older >= queryHistoryLimit {
			return false
		}
		if len(d.Queries) == 0 || len(d.Queries) > queryHistoryLimit-d.Older ||
			!slices.Equal(d.Queries, cleanQueryHistory(d.Queries)) {
			return false
		}
		seen[d.Tab] = true
	}
	return true
}

// DeleteQueries removes one exact match, or all queries in the given
// tabs when query is empty. A bulk operation is one undo step.
func (s *Session) DeleteQueries(tabs []string, query string) bool {
	var step []queryDeletion
	for _, tab := range tabs {
		v := s.View(tab)
		if len(v.QueryHistory) == 0 {
			continue
		}
		d := queryDeletion{Tab: tab}
		if query == "" {
			d.Queries = slices.Clone(v.QueryHistory)
		} else {
			i := slices.Index(v.QueryHistory, query)
			if i < 0 {
				continue
			}
			d.Queries = []string{query}
			d.Older = len(v.QueryHistory) - i - 1
		}
		step = append(step, d)
	}
	return s.queries.remove(s, step, s.applyQueryDeletion)
}

func (s *Session) HasQueryData() bool {
	if s.CanUndoQueryDeletion() || s.CanRedoQueryDeletion() {
		return true
	}
	for _, v := range s.selection.Views {
		if v.Query != "" || len(v.QueryHistory) > 0 {
			return true
		}
	}
	return false
}

// PurgeQueryHistory also clears active searches, which would otherwise
// retain search text even after both deletion stacks are gone.
func (s *Session) PurgeQueryHistory() {
	for tab, v := range s.selection.Views {
		v.Query = ""
		v.QueryHistory = []string{}
		s.selection.Views[tab] = v
	}
	s.queries = deletionHistory[queryDeletion]{}
	s.selection.dirty = true
}

func (s *Session) CanUndoQueryDeletion() bool { return len(s.queries.undo) > 0 }

func (s *Session) CanRedoQueryDeletion() bool { return len(s.queries.redo) > 0 }

func (s *Session) UndoQueryDeletion() bool {
	return s.queries.replay(s, false, s.applyQueryDeletion)
}

func (s *Session) RedoQueryDeletion() bool {
	return s.queries.replay(s, true, s.applyQueryDeletion)
}

func (s *Session) applyQueryDeletion(d *queryDeletion, redo bool) bool {
	v := s.View(d.Tab)
	if redo {
		d.Queries = slices.DeleteFunc(d.Queries, func(q string) bool { return !slices.Contains(v.QueryHistory, q) })
		v.QueryHistory = slices.DeleteFunc(v.QueryHistory, func(q string) bool { return slices.Contains(d.Queries, q) })
	} else {
		d.Queries = slices.DeleteFunc(d.Queries, func(q string) bool { return slices.Contains(v.QueryHistory, q) })
		at := max(0, len(v.QueryHistory)-d.Older)
		d.Queries = d.Queries[:min(len(d.Queries), queryHistoryLimit-at)]
		v.QueryHistory = slices.Insert(v.QueryHistory, at, d.Queries...)
		v.QueryHistory = v.QueryHistory[:min(len(v.QueryHistory), queryHistoryLimit)]
	}
	s.SetView(d.Tab, v)
	return len(d.Queries) > 0
}

func (s *Session) ToggleFavorite(id int) {
	s.Entries[id].Favorite = !s.Entries[id].Favorite
	s.selection.dirty = true
}

func (s *Session) Remember(tab string, ids []int, row int) {
	if s.selection.Tab != tab {
		s.selection.Tab = tab
		s.selection.dirty = true
	}
	if len(ids) == 0 {
		return // An empty search must not erase the previous selection.
	}
	if s.selection.Positions == nil {
		s.selection.Positions = make(map[string]position)
	}
	id := ids[row]
	if old, ok := s.selection.Positions[tab]; !ok || old.id != id || old.Row != row {
		s.selection.Positions[tab] = position{File: fileKey(s.Entries[id].Path), Row: row, id: id}
		s.selection.dirty = true
	}
}

func (s *Session) Cursor(tab string, ids []int) int {
	pos, ok := s.selection.Positions[tab]
	if !ok || len(ids) == 0 {
		return 0
	}
	if row := slices.Index(ids, pos.id); row >= 0 {
		return row
	}
	if pos.id >= 0 {
		return 0 // Present in the catalog but hidden by a filter.
	}
	return max(0, min(pos.Row, len(ids)-1))
}

func fileKey(path string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
}

func stateDir() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("Set XDG_STATE_HOME or HOME to an absolute path")
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "fretty"), nil
}

func (c *Catalog) selectionPath() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "library", c.selectionKey()+".json"), nil
}

func (c *Catalog) selectionKey() string {
	// A temporarily missing folder must not make a rescan overwrite the
	// history of a different library containing only the remaining folders.
	roots := slices.Clone(c.roots)
	for _, folder := range c.folders {
		if folder != "" && !slices.Contains(roots, folder) {
			roots = append(roots, folder)
		}
	}
	slices.Sort(roots)
	return fileKey(strings.Join(roots, "\x00"))
}

// RestoreSelection runs once before opening a device. Missing or invalid
// state leaves the normal first-run defaults in place.
func (s *Session) RestoreSelection() {
	s.ShowError = s.loadShow()
	_ = s.readSelection()
}

// PrepareSelection runs on the scan worker. A different set of roots owns
// independent histories. Do not overwrite an unreadable destination.
func (c *Catalog) PrepareSelection(previous *Catalog) (*Session, error) {
	if c.selectionKey() == previous.selectionKey() {
		return nil, nil
	}
	next := &Session{Catalog: c}
	next.ShowError = next.loadShow()
	if err := next.readSelection(); err != nil {
		return nil, fmt.Errorf("Cannot read destination history: %w", err)
	}
	return next, nil
}

// Read saved slots without restoring favorites or history into the catalog.
func (c *Catalog) readSelectionFile() (selectionFile, *stateRevision, error) {
	path, err := c.selectionPath()
	if err != nil {
		return selectionFile{}, nil, err
	}
	data, err := readState(path, selectionLimit)
	if err != nil || data == nil {
		return selectionFile{}, nil, err
	}
	// A present file must be an object. Decoding null into a value would
	// silently turn a damaged file into an empty set of assignments.
	var state *selectionFile
	if json.Unmarshal(data, &state) != nil || state == nil ||
		len(state.Favorites) > MaxEntries || len(state.Recent) > MaxEntries {
		return selectionFile{}, nil, errors.New("Invalid state file")
	}
	return *state, new(stateRevision(sha256.Sum256(data))), nil
}

func (s *Session) readSelection() error {
	state, base, err := s.readSelectionFile()
	if err != nil || base == nil {
		return err
	}
	for tab, view := range state.Views {
		if !validQuery(view.Query) {
			view.Query = ""
		}
		// Only legacy state lacks the field. An explicit [] means the
		// last entry was deleted, even if its filter is still active.
		if view.QueryHistory == nil {
			view.SetQuery(view.Query)
		} else {
			view.QueryHistory = cleanQueryHistory(view.QueryHistory)
		}
		state.Views[tab] = view
	}
	s.selectionBase = base
	s.selection = state.selection
	s.queries.restore(state.QueryUndo, state.QueryRedo, validQueryStep)
	s.restoreEntries(&state)
	return nil
}

// SwitchLibrary preserves the live session and replaces only browser data.
func (s *Session) SwitchLibrary(next *Session) error {
	if err := s.SaveSelection(); err != nil {
		return err
	}
	s.showBase, s.selectionBase = next.showBase, next.selectionBase
	s.Show, s.ShowError, s.SongIndex, s.PendingSong = next.Show, next.ShowError, 0, 0
	s.Catalog, s.selection, s.Clock = next.Catalog, next.selection, next.Clock
	s.queries, s.files, s.offline = next.queries, next.files, next.offline
	return nil
}

// ReplaceCatalog transfers even unsaved state without reloading it from disk.
// Only the UI thread may replace the catalog and resolve new entry indices.
func (s *Session) ReplaceCatalog(next *Catalog) {
	state := s.selectionSnapshot()
	s.Catalog = next
	s.restoreEntries(&state)
	s.selection.dirty = true
}

func (s *Session) restoreEntries(state *selectionFile) {
	ids := make(map[string]int, len(s.Entries))
	for i, e := range s.Entries {
		ids[fileKey(e.Path)] = i
	}
	for tab, pos := range state.Positions {
		id, ok := ids[pos.File]
		if !ok {
			id = -1
		}
		pos.id = id
		state.Positions[tab] = pos
	}
	s.offline = offlineSelection{}
	for _, key := range state.Favorites {
		if id, ok := ids[key]; ok {
			s.Entries[id].Favorite = true
		} else if !slices.Contains(s.offline.favorites, key) {
			s.offline.favorites = append(s.offline.favorites, key)
		}
	}
	for _, key := range state.Recent {
		if _, ok := ids[key]; !ok && !slices.Contains(s.offline.recent, key) {
			s.offline.recent = append(s.offline.recent, key)
		}
	}
	s.Clock = 0
	s.files = deletionHistory[recentDeletion]{}
	s.restoreRecent(state, ids)
}

func (s *Session) selectionSnapshot() selectionFile {
	state := selectionFile{selection: s.selection,
		QueryUndo: s.queries.undo, QueryRedo: s.queries.redo,
		RecentUndo: s.files.undo, RecentRedo: s.files.redo,
	}
	for _, id := range s.Filter("", false, true) {
		e := &s.Entries[id]
		if !e.Favorite && e.Recent == 0 {
			continue
		}
		key := fileKey(e.Path)
		if e.Favorite {
			state.Favorites = append(state.Favorites, key)
		}
		if e.Recent > 0 {
			state.Recent = append(state.Recent, key)
			if len(state.RecentUndo) > 0 {
				state.RecentRanks = append(state.RecentRanks, e.Recent)
			}
		}
	}
	if s.missingFolder() {
		s.keepOffline(&state)
	}
	return state
}

// offlineSelection holds favorite and recent keys that the current catalog
// cannot resolve. They are written back only while a configured folder is
// missing, because that folder shares the state file with the full library.
type offlineSelection struct {
	favorites, recent []string
}

func (c *Catalog) missingFolder() bool {
	for _, folder := range c.folders {
		if folder != "" && !slices.Contains(c.roots, folder) {
			return true
		}
	}
	return false
}

// keepOffline appends the unresolved keys after the catalog's own entries.
// Offline recent files become the oldest entries. With outstanding
// deletions every rank, including the deletion orders, moves above them.
func (s *Session) keepOffline(state *selectionFile) {
	for _, key := range s.offline.favorites {
		if len(state.Favorites) >= MaxEntries {
			break
		}
		state.Favorites = append(state.Favorites, key)
	}
	recent := s.offline.recent[:min(len(s.offline.recent), MaxEntries-len(state.Recent))]
	if len(recent) == 0 {
		return
	}
	state.Recent = append(state.Recent, recent...)
	if len(state.RecentUndo) == 0 {
		return
	}
	shift := len(recent)
	for i := range state.RecentRanks {
		state.RecentRanks[i] += shift
	}
	for i := range recent {
		state.RecentRanks = append(state.RecentRanks, shift-i)
	}
	state.RecentUndo = shiftOrders(state.RecentUndo, shift)
	state.RecentRedo = shiftOrders(state.RecentRedo, shift)
}

// The live history keeps its own orders, so shift a copy.
func shiftOrders(steps [][]recentDeletion, shift int) [][]recentDeletion {
	out := make([][]recentDeletion, len(steps))
	for i, step := range steps {
		out[i] = slices.Clone(step)
		for j := range out[i] {
			out[i][j].Order += shift
		}
	}
	return out
}

// SaveSelection publishes a complete private file after library changes or at shutdown.
func (s *Session) SaveSelection() error {
	s.waitSelection()
	s.SelectionError() // Mark failed snapshots dirty for the synchronous retry.
	if !s.selection.dirty {
		return nil
	}
	path, err := s.selectionPath()
	if err != nil {
		return err
	}
	state := s.selectionSnapshot()
	data, err := json.Marshal(state, json.Deterministic(true))
	if err != nil {
		return err
	}
	if err := s.selectionRevision().save(path, data, selectionLimit); err != nil {
		return err
	}
	s.selection.dirty = false
	return nil
}

// The single writer advances this shared revision in publication order.
// Synchronous saves and library switches drain that writer first.
func (s *Session) selectionRevision() *stateRevision {
	if s.selectionBase == nil {
		s.selectionBase = new(stateRevision)
	}
	return s.selectionBase
}

func writeState(path string, data []byte) error {
	return writeStateBytes(path, append(data, '\n'))
}

func writeStateBytes(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".selection-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		// Recovery drafts must not reappear empty after a crash.
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
