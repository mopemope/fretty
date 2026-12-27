package toneplan

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func songCall(t *testing.T, op string, args any) Result {
	t.Helper()
	b, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	r, commit := PrepareSong(t.Context(), "song_"+op, b)
	if commit != nil {
		return commit()
	}
	return r
}

func songFixture(t *testing.T) (string, PlanSpec) {
	t.Helper()
	dir, _, p := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	return filepath.Join(os.Getenv("XDG_DATA_HOME"), "fretty", "songs", songFile), p
}

func TestSongDirectorySyncFailure(t *testing.T) {
	path, _ := songFixture(t)
	store, err := openSongs(true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	if err := store.lockWriter(); err != nil {
		t.Fatal(err)
	}
	// In this private fixture only the directory sync needs this handle.
	// The separate root can still publish the new file.
	if err := store.lock.Close(); err != nil {
		t.Fatal(err)
	}
	r := store.publish([]savedSong{}, SongEntry{})
	if r.Code != "songs_unavailable" || len(r.Hints) != 1 || !strings.Contains(r.Hints[0], "Find the song part again") {
		t.Fatal(r)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "[]" {
		t.Fatalf("published file = %q, err = %v", data, err)
	}
}

func TestSongRecall(t *testing.T) {
	path, p := songFixture(t)
	if r := songCall(t, "find", struct{}{}); r.Code != "ok" || r.Count != 0 {
		t.Fatal(r)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	p.Version = 4
	p.GateDB = -51
	p.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 330, Mix: .2}}}
	p.Steps = []Adjustment{{Field: "middle_db", Delta: 2}}
	_, c, err := catalog(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	refined := Refine(c, Refinement{Base: &p, Field: "bass_db", Deltas: []int{-1}})
	ev := Evaluate(c, refined.Plans, true)
	if ev.Count != 2 || ev.Batch == "" {
		t.Fatal(ev)
	}
	args := map[string]any{"artist": "架空楽団", "song": "空色時計", "section": "Solo", "batch": ev.Batch, "stage_slot": 2}
	saved := songCall(t, "save", args)
	if saved.Code != "ok" || saved.Count != 1 || !validRevision(saved.Songs[0].Revision) {
		t.Fatal(saved)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, err)
	}
	h := Execute(t.Context(), "history", []byte("{}"))
	data, _ := json.Marshal(h)
	if h.Count != 1 || bytes.Contains(data, []byte("空色時計")) || bytes.Contains(data, []byte(saved.Songs[0].Revision)) {
		t.Fatal(string(data))
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, key := range []SongKey{{"架空楽団", "空色時計", "Rhythm"}, {"別の人", "空色時計", "Solo"}} {
		r := songCall(t, "save", map[string]any{"artist": key.Artist, "song": key.Song, "section": key.Section, "base": p})
		if r.Count != 1 {
			t.Fatal(r)
		}
	}
	found := songCall(t, "find", map[string]string{"artist": "楽団", "song": "時計", "section": "SOLO"})
	if found.Count != 1 || found.Songs[0] != saved.Songs[0] {
		t.Fatal(found)
	}
	id := map[string]string{"revision": found.Songs[0].Revision}
	loaded := songCall(t, "load", id)
	if loaded.PlanResult == nil || loaded.PlanResult.Count != 1 {
		t.Fatal(loaded)
	}
	plan := loaded.PlanResult.Plans[0]
	if plan.Middle != 2 || plan.Bass != -1 || plan.GateDB != -51 || plan.effects() != p.effects() || plan.Steps != nil {
		t.Fatal(plan)
	}
	data, _ = json.Marshal(loaded.PlanResult)
	if bytes.Contains(data, []byte("空色時計")) || Execute(t.Context(), "evaluate", data).Code != "ok" {
		t.Fatal(string(data))
	}
	if next := Refine(c, Refinement{Base: &plan, Field: "middle_db", Deltas: []int{1}}); next.Count != 2 || next.Plans[1].effects() != p.effects() {
		t.Fatal(next)
	}
	if err := os.WriteFile(c.Entries[0].Path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := songCall(t, "load", id); r.Code == "ok" || r.PlanResult != nil {
		t.Fatal(r)
	}
	if r := songCall(t, "delete", id); r.Count != 1 {
		t.Fatal(r)
	}
	if r := songCall(t, "find", struct{}{}); r.Count != 2 {
		t.Fatal(r)
	}
}

func TestSongRevision(t *testing.T) {
	_, p := songFixture(t)
	args := map[string]any{"song": "Demo", "section": "Lead", "base": p}
	saved := songCall(t, "save", args)
	if saved.Count != 1 {
		t.Fatal(saved)
	}
	old := saved.Songs[0].Revision
	args["song"] = "demo"
	if r := songCall(t, "save", args); r.Code != "song_changed" {
		t.Fatal(r)
	}
	args["replace_revision"] = old
	p.Gain = 1
	args["base"] = p
	input, _ := json.Marshal(args)
	ctx, cancel := context.WithCancel(t.Context())
	_, pending := PrepareSong(ctx, "song_save", input)
	cancel()
	if pending == nil || pending().Code != "cancelled" {
		t.Fatal("cancel did not block write")
	}
	store, err := openSongs(false)
	if err != nil || store == nil || store.lockWriter() != nil {
		t.Fatal(err)
	}
	if r := songCall(t, "save", args); r.Code != "songs_unavailable" {
		t.Fatal(r)
	}
	store.close()
	updated := songCall(t, "save", args)
	if updated.Count != 1 || updated.Songs[0].Revision == old {
		t.Fatal(updated)
	}
	if r := songCall(t, "save", args); r.Code != "song_changed" {
		t.Fatal(r)
	}
	if r := songCall(t, "delete", map[string]string{"revision": old}); r.Code != "song_changed" {
		t.Fatal(r)
	}
	id := map[string]string{"revision": updated.Songs[0].Revision}
	if r := songCall(t, "load", id); r.PlanResult == nil || r.PlanResult.Plans[0].Gain != 1 {
		t.Fatal(r)
	}
	if r := songCall(t, "delete", id); r.Code != "ok" {
		t.Fatal(r)
	}
	if r := songCall(t, "find", struct{}{}); r.Count != 0 || r.Code != "ok" {
		t.Fatal(r)
	}
}

func TestSongBounds(t *testing.T) {
	path, p := songFixture(t)
	for _, body := range []string{`{}`, `{"song":"../file","section":"test","base":{}}`, `{"song":"a","section":null}`, `{"song":"a","section":"b","path":"secret"}`} {
		r, commit := PrepareSong(t.Context(), "song_save", []byte(body))
		if r.Code != Invalid.Error() || commit != nil {
			t.Fatal(body, r)
		}
	}
	if r := songCall(t, "find", map[string]string{"song": ""}); r.Code != Invalid.Error() {
		t.Fatal(r)
	}
	for i := 0; i < 10; i++ {
		r := songCall(t, "save", map[string]any{"base": p, "song": "Test", "section": fmt.Sprint(i)})
		if r.Count != 1 {
			t.Fatal(r)
		}
	}
	a := songCall(t, "find", struct{}{})
	if a.Count != 8 || a.NextOffset == nil || *a.NextOffset != 8 || a.Songs[0].Section != "9" {
		t.Fatal(a)
	}
	if b := songCall(t, "find", map[string]int{"offset": 8}); b.Count != 2 || b.NextOffset != nil || b.Songs[1].Section != "0" {
		t.Fatal(b)
	}
	bad := []byte(`[{"song":"secret"}]`)
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"find", "save"} {
		args := map[string]any{}
		if op == "save" {
			args = map[string]any{"base": p, "song": "ok", "section": "a"}
		}
		r := songCall(t, op, args)
		b, _ := json.Marshal(r)
		if r.Code != "songs_unavailable" || strings.Contains(string(b), "secret") {
			t.Fatal(r)
		}
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, bad) {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".old", path); err != nil {
		t.Fatal(err)
	}
	if r := songCall(t, "save", map[string]any{"base": p, "song": "Example", "section": "Part"}); r.Code != "songs_unavailable" {
		t.Fatal(r)
	}
}

func TestSongLimitDoesNotEvict(t *testing.T) {
	path, p := songFixture(t)
	save := map[string]any{"base": p, "song": "Test", "section": "intro"}
	r := songCall(t, "save", save)
	if r.Count != 1 {
		t.Fatal(r)
	}
	rows, err := readSongs()
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	for i := 1; i < MaxSongs; i++ {
		next := rows[0]
		next.Section = fmt.Sprint(i)
		next.Revision = rand.Text()
		rows = append(rows, next)
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	save["section"] = "solo"
	if r := songCall(t, "save", save); r.Code != "song_limit" {
		t.Fatal(r)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, b) {
		t.Fatal(err)
	}
	save["section"] = "intro"
	save["replace_revision"] = rows[0].Revision
	if r := songCall(t, "save", save); r.Count != 1 {
		t.Fatal(r)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if r := songCall(t, "find", struct{}{}); r.Code != "songs_unavailable" {
		t.Fatal(r)
	}
}
