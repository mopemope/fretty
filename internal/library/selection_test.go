package library

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSelectionFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "relative")
	root, _ := fixture(t)
	c, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{Catalog: c}
	path, err := s.selectionPath()
	if err != nil || filepath.Dir(path) != filepath.Join(home, ".local/state/fretty/library") {
		t.Fatal(path, err)
	}
	s.RestoreSelection()
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unused library saved state")
	}
	s.Remember("nam", []int{0}, 0)
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte(root)) || bytes.Contains(data, []byte("test.nam")) {
		t.Fatal(string(data), err)
	}
	other, err := Scan(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	isolated := &Session{Catalog: other}
	isolated.RestoreSelection()
	if isolated.ActiveTab() != "" {
		t.Fatal("shared state with another library")
	}
	for _, bad := range [][]byte{[]byte("{"), make([]byte, selectionLimit+1)} {
		if err := os.WriteFile(path, bad, 0600); err != nil {
			t.Fatal(err)
		}
		next := &Session{Catalog: c}
		next.RestoreSelection()
		if next.ActiveTab() != "" || next.Cursor("nam", []int{0}) != 0 {
			t.Fatal("bad state applied")
		}
	}
}

func TestSelectionDeletedFile(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root, _ := fixture(t)
	path := filepath.Join(root, "z.nam")
	if err := os.WriteFile(path, []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	scan := func() *Session {
		c, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		s := &Session{Catalog: c}
		s.RestoreSelection()
		return s
	}
	s := scan()
	s.Remember("nam", []int{0, 1}, 1)
	s.Remember("nam", nil, 0)
	s.Remember("ir", nil, 0)
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	next := scan()
	if next.ActiveTab() != "ir" || next.Cursor("ir", nil) != 0 || next.Cursor("nam", []int{0}) != 0 {
		t.Fatal("empty or shortened list")
	}
	if err := os.WriteFile(filepath.Join(root, "a.nam"), []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	if scan().Cursor("nam", []int{0, 1}) != 1 {
		t.Fatal("missing file lost previous row")
	}
}

func TestHistoryAcrossRestarts(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	scan := func(names ...string) *Session {
		t.Helper()
		c := &Catalog{roots: []string{root}}
		for _, name := range names {
			c.Entries = append(c.Entries, Entry{Path: filepath.Join(root, name)})
		}
		s := &Session{Catalog: c}
		s.RestoreSelection()
		return s
	}
	save := func(s *Session) {
		t.Helper()
		if err := s.SaveSelection(); err != nil {
			t.Fatal(err)
		}
	}
	// Old files with only a tab and cursors remain readable.
	s := scan("a.nam", "b.nam", "c.nam")
	s.Remember("nam", []int{0, 1, 2}, 1)
	save(s)
	s = scan("a.nam", "b.nam", "c.nam")
	if s.ActiveTab() != "nam" || s.Clock != 0 || s.Cursor("nam", []int{0, 1, 2}) != 1 {
		t.Fatal("old state")
	}
	s.ToggleFavorite(1)
	save(s)
	s = scan("a.nam", "b.nam", "c.nam")
	if !s.Entries[1].Favorite {
		t.Fatal("favorite-only change lost")
	}
	s.MarkRecent(2)
	s.MarkRecent(1)
	s.MarkRecent(0)
	s.MarkRecent(2)
	save(s)
	s = scan("b.nam", "new.nam", "c.nam", "a.nam")
	if s.Clock != 3 || !slices.Equal(s.Filter("", false, true), []int{2, 3, 0, 1}) || !slices.Equal(s.Filter("", true, false), []int{0}) {
		t.Fatal(s.Clock, s.Entries)
	}
	s.ToggleFavorite(0)
	s.MarkRecent(0)
	save(s)
	s = scan("a.nam", "b.nam", "new.nam")
	if s.Clock != 2 || !slices.Equal(s.Filter("", false, true), []int{1, 0, 2}) || len(s.Filter("", true, false)) != 0 {
		t.Fatal(s.Clock, s.Entries)
	}
}

func TestFullHistory(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	c := &Catalog{roots: []string{t.TempDir()}, Entries: make([]Entry, MaxEntries)}
	s := &Session{Catalog: c}
	for i := range c.Entries {
		c.Entries[i].Path = fmt.Sprintf("private-%d.nam", i)
		s.ToggleFavorite(i)
		s.MarkRecent(i)
	}
	tabs := []string{"all", "nam", "ir", "preset", "rig"}
	for n := range undoLimit + 1 {
		for _, tab := range tabs {
			v := TabView{}
			for i := range queryHistoryLimit {
				v.QueryHistory = append(v.QueryHistory, fmt.Sprintf("%02d%02d", n, i)+strings.Repeat(`"`, QueryInputLimit-4))
			}
			s.SetView(tab, v)
		}
		s.DeleteQueries(tabs, "")
	}
	s.RemoveRecent(s.Filter("", false, true)...)
	s.UndoRecentDeletion()
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	path, err := s.selectionPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("private-")) || len(data) > selectionLimit {
		t.Fatal(len(data), err)
	}
	for i := range c.Entries {
		c.Entries[i].Favorite = false
		c.Entries[i].Recent = 0
	}
	next := &Session{Catalog: c}
	next.RestoreSelection()
	if len(next.queries.undo) != undoLimit || !next.CanRedoRecentDeletion() {
		t.Fatal(len(next.queries.undo))
	}
	next.UndoQueryDeletion()
	for _, tab := range tabs {
		history := next.View(tab).QueryHistory
		if len(history) != queryHistoryLimit || !strings.HasPrefix(history[0], "3200") {
			t.Fatal(tab, history)
		}
	}
	if ids := next.Filter("", true, true); len(ids) != MaxEntries || ids[0] != MaxEntries-1 || next.Clock != MaxEntries {
		t.Fatal(len(ids), next.Clock)
	}
}

func TestQueryHistoryRestore(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	c := &Catalog{roots: []string{t.TempDir()}}
	s := &Session{Catalog: c}
	s.SetView("all", TabView{Query: "old"})
	s.SetView("ir", TabView{QueryHistory: []string{"\x1b[2J", "ok"}})
	v := TabView{FavoritesOnly: true, RecentFirst: true}
	for i := 0; i <= queryHistoryLimit; i++ {
		v.SetQuery(fmt.Sprint(i))
	}
	s.SetView("nam", v)
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	next := &Session{Catalog: c}
	next.RestoreSelection()
	if !slices.Equal(next.View("all").QueryHistory, []string{"old"}) || !slices.Equal(next.View("ir").QueryHistory, []string{"ok"}) {
		t.Fatal(next.selection.Views)
	}
	got := next.View("nam")
	if !got.FavoritesOnly || !got.RecentFirst || len(got.QueryHistory) != queryHistoryLimit || got.QueryHistory[0] != fmt.Sprint(queryHistoryLimit) || got.QueryHistory[queryHistoryLimit-1] != "1" {
		t.Fatal(got)
	}
}

func TestUndoQueryDeletionOrder(t *testing.T) {
	s := &Session{}
	tab := []string{"nam"}
	add := func(query string) {
		v := s.View("nam")
		v.SetQuery(query)
		s.SetView("nam", v)
	}
	for _, q := range []string{"a", "b", "c"} {
		add(q)
	}
	s.DeleteQueries(tab, "b")
	add("d")
	s.UndoQueryDeletion()
	if got := s.View("nam").QueryHistory; !slices.Equal(got, []string{"d", "c", "b", "a"}) {
		t.Fatal(got)
	}
	s.DeleteQueries(tab, "")
	add("a")
	s.UndoQueryDeletion()
	if got := s.View("nam").QueryHistory; !slices.Equal(got, []string{"a", "d", "c", "b"}) {
		t.Fatal(got)
	}
	for i := range 33 {
		add(fmt.Sprint(i))
		s.DeleteQueries(tab, "")
	}
	for range 32 {
		s.UndoQueryDeletion()
	}
	if s.CanUndoQueryDeletion() || len(s.View("nam").QueryHistory) != queryHistoryLimit {
		t.Fatal(s.View("nam"))
	}
}

func TestRedoQueryDeletion(t *testing.T) {
	s := &Session{}
	tabs := []string{"nam", "ir"}
	add := func(tab, query string) {
		v := s.View(tab)
		v.SetQuery(query)
		s.SetView(tab, v)
	}
	add("nam", "a")
	add("nam", "b")
	add("ir", "c")
	s.DeleteQueries(tabs, "")
	add("nam", "a")
	s.UndoQueryDeletion()
	add("ir", "new")
	s.RedoQueryDeletion()
	if !slices.Equal(s.View("nam").QueryHistory, []string{"a"}) || !slices.Equal(s.View("ir").QueryHistory, []string{"new"}) {
		t.Fatal(s.selection.Views)
	}
	s.UndoQueryDeletion()
	s.DeleteQueries(tabs, "missing")
	if !s.CanRedoQueryDeletion() {
		t.Fatal("no-op lost redo")
	}
	s.DeleteQueries(tabs, "a")
	if s.CanRedoQueryDeletion() {
		t.Fatal("new deletion kept redo")
	}
	s.RedoQueryDeletion()
	if !slices.Equal(s.View("nam").QueryHistory, []string{"b"}) || !slices.Equal(s.View("ir").QueryHistory, []string{"new", "c"}) {
		t.Fatal(s.selection.Views)
	}
}

func TestInvalidQuerySteps(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	c := &Catalog{roots: []string{t.TempDir()}}
	path, err := c.selectionPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{
		`{"tab":"nam","queries":["x"],"older":-1}`,
		`{"tab":"nam","queries":["\u001b[2J"],"older":0}`,
		`{"tab":"other","queries":["x"],"older":0}`,
	} {
		data := `{"tab":"nam","query_undo":[[` + step + `]],"query_redo":[[{"tab":"nam","queries":["ok"],"older":0}]]}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		s := &Session{Catalog: c}
		s.RestoreSelection()
		if s.ActiveTab() != "nam" || s.CanUndoQueryDeletion() || s.CanRedoQueryDeletion() {
			t.Fatal(step)
		}
	}
}

func TestPurgeSavedQueryHistory(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	c := &Catalog{roots: []string{t.TempDir()}}
	s := &Session{Catalog: c}
	s.SetView("nam", TabView{Query: "secret-filter", QueryHistory: []string{"secret-undo", "secret-redo", "secret-history"}})
	s.DeleteQueries([]string{"nam"}, "secret-undo")
	s.DeleteQueries([]string{"nam"}, "secret-redo")
	s.UndoQueryDeletion()
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	path, err := s.selectionPath()
	if err != nil {
		t.Fatal(err)
	}
	s = &Session{Catalog: c}
	s.RestoreSelection()
	if !s.CanUndoQueryDeletion() || !s.CanRedoQueryDeletion() {
		t.Fatal("missing saved steps")
	}
	s.PurgeQueryHistory()
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"secret-", "query_undo", "query_redo"} {
		if bytes.Contains(data, []byte(token)) {
			t.Fatal(string(data))
		}
	}
	next := &Session{Catalog: c}
	next.RestoreSelection()
	if next.HasQueryData() {
		t.Fatal(next.selection.Views)
	}
	next.SetView("ir", TabView{QueryHistory: []string{"only-undo"}})
	next.DeleteQueries([]string{"ir"}, "")
	if !next.HasQueryData() {
		t.Fatal("undo only")
	}
	next.PurgeQueryHistory()
	if next.HasQueryData() {
		t.Fatal("undo survived purge")
	}
}

func TestRecentDeletionUndoLimit(t *testing.T) {
	s := &Session{Catalog: &Catalog{Entries: make([]Entry, undoLimit+1)}}
	for id := range s.Entries {
		s.MarkRecent(id)
		if !s.RemoveRecent(id) || s.RemoveRecent(id) {
			t.Fatal(id)
		}
	}
	for id := undoLimit; id > 0; id-- {
		if !s.UndoRecentDeletion() || s.Entries[id].Recent != id+1 {
			t.Fatal(id)
		}
	}
	if s.UndoRecentDeletion() || s.Entries[0].Recent != 0 {
		t.Fatal("undo limit")
	}
	s.RemoveRecent(1)
	s.RemoveRecent(2)
	s.MarkRecent(2)
	if !s.UndoRecentDeletion() || s.Entries[1].Recent != 2 || s.Entries[2].Recent != s.Clock || s.CanUndoRecentDeletion() {
		t.Fatal("reselection should supersede only its own deletion")
	}
}

func TestRecentUndoRedoAcrossRescans(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	open := func(names string) *Session {
		c := &Catalog{roots: []string{root}}
		for _, name := range names {
			c.Entries = append(c.Entries, Entry{Path: filepath.Join(root, string(name)+".nam"), Name: string(name)})
		}
		s := &Session{Catalog: c}
		s.RestoreSelection()
		return s
	}
	s := open("abcde")
	check := func(names, want string) {
		t.Helper()
		if err := s.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		s = open(names)
		var got string
		for _, id := range s.Filter("", false, true) {
			if e := s.Entries[id]; e.Recent > 0 {
				got += e.Name
			}
		}
		if got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	for i := range s.Entries {
		s.MarkRecent(i)
	}
	s.RemoveRecent(1, 3)
	s.RemoveRecent(2)
	s.UndoRecentDeletion()
	check("edcbax", "eca")
	s.RedoRecentDeletion()
	check("edcbax", "ea")
	s.UndoRecentDeletion()
	s.UndoRecentDeletion()
	check("edcbax", "edcba")
	// Re-select b and add x. Redo should now delete d only.
	s.MarkRecent(3)
	s.MarkRecent(5)
	check("xedcba", "xbedca")
	s.RedoRecentDeletion()
	check("xedcba", "xbeca")
	s.RedoRecentDeletion()
	check("xedba", "xbea")
	s.UndoRecentDeletion()
	check("xedba", "xbeda")
	s.RemoveRecent(0)
	check("xedba", "beda")
	if s.CanRedoRecentDeletion() {
		t.Fatal("new deletion retained redo")
	}
	s.UndoRecentDeletion()
	check("xedba", "xbeda")
}

func TestIndependentDeletionHistories(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	open := func() *Session {
		s := &Session{Catalog: &Catalog{roots: []string{root}, Entries: []Entry{{Path: "private.nam"}, {Path: "other.nam"}}}}
		s.RestoreSelection()
		return s
	}
	s := open()
	s.SetView("nam", TabView{QueryHistory: []string{"query"}})
	s.MarkRecent(0)
	s.MarkRecent(1)
	s.RemoveRecent(0, 1)
	s.DeleteQueries([]string{"nam"}, "query")
	s.UndoQueryDeletion()
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	path, _ := s.selectionPath()
	if data, err := os.ReadFile(path); err != nil || bytes.Contains(data, []byte("private.nam")) {
		t.Fatal(string(data), err)
	}
	s = open()
	if !s.CanRedoQueryDeletion() || !s.UndoRecentDeletion() {
		t.Fatal("lost independent stacks")
	}
	s.RedoQueryDeletion()
	if !s.CanRedoRecentDeletion() {
		t.Fatal("query changed files")
	}
	s.PurgeQueryHistory()
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	s = open()
	if s.HasQueryData() || !s.RedoRecentDeletion() || s.Entries[0].Recent != 0 || s.Entries[1].Recent != 0 {
		t.Fatal("lost file redo")
	}
}

func TestSwitchLibraryPreservesStateOnFailure(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	old, err := Scan(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dest, err := Scan(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	current := &Session{Catalog: old, Offline: true}
	current.SetView("nam", TabView{Query: "keep"})
	other := &Session{Catalog: dest}
	other.SetView("nam", TabView{Query: "different"})
	if err := other.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	path, err := dest.selectionPath()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := dest.PrepareSelection(old); err == nil {
		t.Fatal("accepted unreadable destination")
	}
	if err := os.WriteFile(path, saved, 0600); err != nil {
		t.Fatal(err)
	}
	next, err := dest.PrepareSelection(old)
	if err != nil || next == nil {
		t.Fatal(err)
	}
	blocked, err := old.selectionPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	if err := current.SwitchLibrary(next); err == nil || current.Catalog != old || current.View("nam").Query != "keep" {
		t.Fatal("lost unsaved state")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := current.SwitchLibrary(next); err != nil || current.View("nam").Query != "different" || !current.Offline {
		t.Fatal("failed to switch", err)
	}
	previous := &Session{Catalog: old}
	previous.RestoreSelection()
	if previous.View("nam").Query != "keep" {
		t.Fatal("previous search not saved")
	}
}

func TestRigSlotsSelection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root, fixtureRig := fixture(t)
	asset := fixtureRig.Rig.Blocks[0].File
	scan := func(dir string) *Catalog {
		t.Helper()
		c, err := Scan(dir)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	writeRig := func(name string) {
		t.Helper()
		body := fmt.Sprintf(`{"schema_version":1,"name":"Same","input_db":0,"output_db":-18,"blocks":[{"id":"amp","kind":"nam","file":%q}]}`, asset)
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"b.json", "c.json", "d.json"} {
		writeRig(name)
	}
	s := &Session{Catalog: scan(root)}
	path, err := s.selectionPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"tab":"rig","views":{"rig":{"query":"Same"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	s.RestoreSelection()
	for i := range RigSlotCount {
		if _, status := s.ResolveRigSlot(i); status != RigSlotEmpty {
			t.Fatal(status)
		}
	}
	paths := []string{"d.json", "b.json", "c.json"}
	for i, name := range paths {
		id := slices.IndexFunc(s.Entries, func(e Entry) bool { return e.Path == filepath.Join(root, name) })
		if id < 0 {
			t.Fatal(s.Entries)
		}
		entry := s.Entries[id]
		if err := s.AssignRigSlot(i, entry); err != nil {
			t.Fatal(err)
		}
		s.MarkRecent(id)
		s.ToggleFavorite(id)
	}
	s.EnableAsyncSelection()
	if err := s.QueueSelection(); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	check := func(i int, status RigSlotStatus, path string) {
		t.Helper()
		got, state := s.ResolveRigSlot(i)
		if state != status || path != "" && filepath.Base(got.Path) != path {
			t.Fatal(i, got.Path, state, path, status)
		}
	}
	writeRig("a.json") // Every old catalog index shifts.
	s.ReplaceCatalog(scan(root))
	for i, name := range paths {
		check(i, RigSlotReady, name)
	}
	s = &Session{Catalog: scan(root)}
	s.RestoreSelection()
	for i, name := range paths {
		check(i, RigSlotReady, name)
		entry, _ := s.ResolveRigSlot(i)
		if !entry.Favorite || entry.Recent == 0 || s.View("rig").Query != "Same" {
			t.Fatal(entry, s.View("rig"))
		}
	}

	if err := os.Rename(filepath.Join(root, "b.json"), filepath.Join(root, "renamed.json")); err != nil {
		t.Fatal(err)
	}
	preset := fmt.Sprintf(`{"schema_version":1,"name":"Same","input_db":0,"output_db":-18,"model_file":%q}`, asset)
	if err := os.WriteFile(filepath.Join(root, "c.json"), []byte(preset), 0600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(root, "d.json")
	body, err := os.ReadFile(bad)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, bytes.ReplaceAll(body, []byte("Same"), []byte("Edited")), 0600); err != nil {
		t.Fatal(err)
	}
	s.ReplaceCatalog(scan(root))
	check(0, RigSlotChanged, "d.json")
	if err := os.WriteFile(bad, []byte("invalid Rig"), 0600); err != nil {
		t.Fatal(err)
	}
	s.ReplaceCatalog(scan(root))
	check(0, RigSlotChanged, "")
	check(1, RigSlotMissing, "")
	check(2, RigSlotChanged, "")
	entry, _ := s.ResolveRigSlot(2)
	if entry.Kind != "preset" || s.AssignRigSlot(2, entry) == nil {
		t.Fatal("not a Rig", entry)
	}

	other := scan(t.TempDir())
	next, err := other.PrepareSelection(s.Catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SwitchLibrary(next); err != nil {
		t.Fatal(err)
	}
	check(0, RigSlotEmpty, "")
	home, err := scan(root).PrepareSelection(s.Catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SwitchLibrary(home); err != nil {
		t.Fatal(err)
	}
	check(0, RigSlotChanged, "")
	check(1, RigSlotMissing, "")
	check(2, RigSlotChanged, "")
	s.ClearRigSlot(1)
	check(1, RigSlotEmpty, "")
	check(2, RigSlotChanged, "")
}

func TestRestoreInvalidActiveQuery(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	c := &Catalog{roots: []string{t.TempDir()}}
	s := &Session{Catalog: c}
	s.SetView("nam", TabView{Query: "bad\nfilter", QueryHistory: []string{"clean"}, FavoritesOnly: true})
	s.SetView("ir", TabView{Query: strings.Repeat("x", QueryInputLimit+1), RecentFirst: true})
	legacy := strings.Repeat("x", QueryInputLimit-1) + "春"
	s.SetView("rig", TabView{Query: legacy})
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	next := &Session{Catalog: c}
	if err := next.readSelection(); err != nil {
		t.Fatal(err)
	}
	if v := next.View("nam"); v.Query != "" || !v.FavoritesOnly || !slices.Equal(v.QueryHistory, []string{"clean"}) {
		t.Errorf("current format: %+v", v)
	}
	if v := next.View("ir"); v.Query != "" || !v.RecentFirst || len(v.QueryHistory) != 0 {
		t.Errorf("legacy format: %+v", v)
	}
	if v := next.View("rig"); v.Query != legacy || !slices.Equal(v.QueryHistory, []string{legacy}) {
		t.Error("lost final multibyte character", v)
	}
}

func TestCommitQueryPrunesOnlyMatchingDeletion(t *testing.T) {
	s := &Session{}
	tabs := []string{"nam"}
	s.CommitQuery("nam", "clean")
	s.DeleteQueries(tabs, "clean")
	s.CommitQuery("nam", "clean")
	if s.CanUndoQueryDeletion() {
		t.Fatal("repeated search left an empty undo step")
	}
	s.DeleteQueries(tabs, "clean")
	s.UndoQueryDeletion()
	s.CommitQuery("nam", "")
	s.CommitQuery("ir", "clean")
	if !s.CanRedoQueryDeletion() {
		t.Fatal("clearing a filter or searching another tab discarded redo")
	}
	s.CommitQuery("nam", "clean")
	if s.CanRedoQueryDeletion() {
		t.Fatal("repeated search left an empty redo step")
	}
}

// A configured folder that is temporarily missing shares the state file
// with the full library. Its favorites and recent files must survive saves.
func TestSelectionKeepsMissingFolderEntries(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a, b := t.TempDir(), t.TempDir()
	open := func(present ...string) *Session {
		c := &Catalog{folders: []string{a, b}}
		for _, root := range present {
			c.roots = append(c.roots, root)
			for _, name := range []string{"x", "y"} {
				c.Entries = append(c.Entries, Entry{Path: filepath.Join(root, name+".nam"), Name: filepath.Base(root) + name})
			}
		}
		s := &Session{Catalog: c}
		s.RestoreSelection()
		return s
	}
	recent := func(s *Session) (names []string) {
		for _, id := range s.Filter("", false, true) {
			if e := s.Entries[id]; e.Recent > 0 {
				names = append(names, e.Name)
			}
		}
		return names
	}
	save := func(s *Session) {
		t.Helper()
		if err := s.SaveSelection(); err != nil {
			t.Fatal(err)
		}
	}
	ax, ay, bx, by := filepath.Base(a)+"x", filepath.Base(a)+"y", filepath.Base(b)+"x", filepath.Base(b)+"y"

	s := open(a, b)
	s.ToggleFavorite(2) // bx
	s.MarkRecent(2)     // bx
	s.MarkRecent(3)     // by
	s.MarkRecent(0)     // ax
	save(s)

	// b is unmounted: a new recent file and a pending deletion in a.
	s = open(a)
	if !s.HasOfflineRecent() {
		t.Fatal("offline recent files are not reported for purge")
	}
	s.MarkRecent(1) // ay
	s.RemoveRecent(0)
	save(s)
	if s = open(a); !slices.Equal(recent(s), []string{ay}) || !s.UndoRecentDeletion() || !slices.Equal(recent(s), []string{ay, ax}) {
		t.Fatalf("offline session recent %v", recent(s))
	}
	save(s)

	s = open(a, b)
	if !s.Entries[2].Favorite || s.Entries[3].Favorite {
		t.Fatalf("favorites %v %v", s.Entries[2].Favorite, s.Entries[3].Favorite)
	}
	if got, want := recent(s), []string{ay, ax, by, bx}; !slices.Equal(got, want) {
		t.Fatalf("recent %v want %v", got, want)
	}

	// With every folder present, unresolved keys belong to deleted files.
	var left []Entry
	for _, e := range slices.Delete(slices.Clone(s.Entries), 2, 3) {
		left = append(left, Entry{Path: e.Path, Name: e.Name})
	}
	gone := &Session{Catalog: &Catalog{folders: []string{a, b}, roots: []string{a, b}, Entries: left}}
	gone.RestoreSelection()
	if gone.HasOfflineRecent() {
		t.Fatal("deleted file reported while every folder is present")
	}
	gone.Remember("nam", []int{0}, 0)
	save(gone)
	if s = open(a, b); s.Entries[2].Favorite || slices.Contains(recent(s), bx) {
		t.Fatalf("deleted file kept: favorite %v recent %v", s.Entries[2].Favorite, recent(s))
	}
}

// Only purge clears recent files of a missing folder, including when
// nothing else is left to purge.
func TestPurgeOfflineRecent(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a, b := t.TempDir(), t.TempDir()
	full := &Session{Catalog: &Catalog{folders: []string{a, b}, roots: []string{a, b}, Entries: []Entry{{Path: filepath.Join(a, "x.nam")}, {Path: filepath.Join(b, "y.nam")}}}}
	full.MarkRecent(1)
	if err := full.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	offline := &Session{Catalog: &Catalog{folders: []string{a, b}, roots: []string{a}, Entries: []Entry{{Path: filepath.Join(a, "x.nam")}}}}
	offline.RestoreSelection()
	if !offline.HasOfflineRecent() {
		t.Fatal("nothing to purge")
	}
	offline.PurgeRecentHistory()
	if offline.HasOfflineRecent() {
		t.Fatal("purge kept offline recent files")
	}
	if err := offline.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	full = &Session{Catalog: &Catalog{folders: []string{a, b}, roots: []string{a, b}, Entries: []Entry{{Path: filepath.Join(a, "x.nam")}, {Path: filepath.Join(b, "y.nam")}}}}
	full.RestoreSelection()
	if full.Entries[1].Recent != 0 {
		t.Fatal("purged recent file returned")
	}
}

// Positions and views are maps. Saving the same state twice gives the same bytes.
func TestSelectionFileDeterministic(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	c := &Catalog{roots: []string{root}}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		c.Entries = append(c.Entries, Entry{Path: filepath.Join(root, name+".nam")})
	}
	s := &Session{Catalog: c}
	for i, tab := range []string{"all", "nam", "ir", "rig", "fav"} {
		s.Remember(tab, []int{i}, 0)
		s.SetView(tab, TabView{Query: tab, RecentFirst: i%2 == 0})
	}
	path, err := s.selectionPath()
	if err != nil {
		t.Fatal(err)
	}
	var first []byte
	for i := range 20 {
		s.selection.dirty = true
		if err := s.SaveSelection(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = data
		} else if !bytes.Equal(data, first) {
			t.Fatalf("state differs:\n%s\n%s", first, data)
		}
	}
}
