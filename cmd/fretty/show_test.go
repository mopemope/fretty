package main

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/practice"
)

func TestShowCheck(t *testing.T) {
	dir, state := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	check := func(code int, want ...string) {
		t.Helper()
		var out bytes.Buffer
		if got := run([]string{"show", "check", "--dir", dir}, &out, &out); got != code {
			t.Fatalf("exit %d: %.180s", got, out.String())
		}
		for _, part := range want {
			if !strings.Contains(out.String(), part) {
				t.Fatalf("missing %q in %s", part, &out)
			}
		}
	}
	check(1, "Setlist empty")
	if entries, err := os.ReadDir(state); err != nil || len(entries) != 0 {
		t.Fatal("created state", err)
	}
	for name, body := range map[string]string{
		"amp.nam":   `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`,
		"lead.json": `{"schema_version":1,"name":"Lead","input_db":0,"output_db":0,"blocks":[{"id":"amp","kind":"nam","file":"amp.nam"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: c}
	var rig library.RigRef
	for _, e := range c.Entries {
		if e.Kind == "rig" {
			rig = library.Reference(e.Path, e.Hash)
		}
	}
	song := library.Song{Name: "Lead", Rig: rig, BPM: 120}
	if err := s.SaveShow(library.Show{Songs: []library.Song{song}}); err != nil {
		t.Fatal(err)
	}
	check(0, `1 OK "Lead"`)
	// An orphaned scene must not hide later songs. Playback still rejects it.
	files, err := filepath.Glob(filepath.Join(state, "fretty", "shows", "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	saved, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	broken := song
	broken.Scene = 2
	data, err := json.Marshal(struct {
		Version int `json:"version"`
		library.Show
	}{1, library.Show{Songs: []library.Song{broken, song}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[0], data, 0600); err != nil {
		t.Fatal(err)
	}
	check(1, "1 Scene B missing", `2 OK "Lead"`)
	out := checkShowCLI(t, dir, 1, "--all", "--sound")
	if !strings.Contains(out, "Show references: FAILED") || !strings.Contains(out, "Scene B missing") ||
		!strings.Contains(out, `2 OK "Lead"`) || !strings.Contains(out, "Δ prev n/a LU") {
		t.Fatal(out)
	}
	// Even a bad DI should leave the reference error visible.
	out = checkShowCLI(t, dir, 1, "--all", "--sound", "--dry", files[0])
	if !strings.Contains(out, "1 Scene B missing") || !strings.Contains(out, "48 kHz mono dry WAV") {
		t.Fatal(out)
	}
	other := library.Session{Catalog: c}
	other.RestoreSelection()
	if other.ShowError == nil {
		t.Fatal("accepted broken show for playback")
	}
	if err := os.WriteFile(files[0], saved, 0600); err != nil {
		t.Fatal(err)
	}
	missing, changed := song, song
	missing.Rig = library.Reference("missing", rig.Hash)
	changed.Rig.Hash = strings.Repeat("a", 64)
	if err := s.SaveShow(library.Show{Songs: []library.Song{missing, changed, song}}); err != nil {
		t.Fatal(err)
	}
	check(1, "1 Rig Missing", "2 Rig Changed", `3 OK "Lead"`)
	if err := os.Remove(filepath.Join(dir, "amp.nam")); err != nil {
		t.Fatal(err)
	}
	check(1, "3 Stage 1 NAM Not found")
}

func TestMIDIOutputFlags(t *testing.T) {
	args := []string{"tui", "--file", "../../examples/config.json", "--rig", "../../examples/rig.json", "--library", "--midi", "/dev/snd/midiC0D0"}
	for _, tc := range []struct {
		flags  string
		pickup bool
		limit  *int
	}{
		{"", false, nil}, {"--midi-pickup", true, nil}, {"--midi-max-db 0", false, new(0)}, {"--midi-pickup --midi-max-db -6", true, new(-6)},
	} {
		var out bytes.Buffer
		called := false
		play := func(cfg config.Config, _ io.Writer, _ bool, _ string, _ *dsp.Mono) error {
			called = true
			v := cfg.MIDIOutput
			if v.Pickup != tc.pickup || (v.MaxDB == nil) != (tc.limit == nil) || v.MaxDB != nil && *v.MaxDB != *tc.limit {
				t.Errorf("bad options for %s: %+v", tc.flags, v)
			}
			return nil
		}
		if runCLI(append(args, strings.Fields(tc.flags)...), &out, &out, play) != 0 || !called {
			t.Fatal(tc.flags, out.String())
		}
	}
	for _, flags := range []string{"--midi-max-db 13", "--midi-max-db -61", "--midi-max-db bad", "--midi-max-db", "--midi-pickup --midi-pickup"} {
		if got := runCLI(append(args, strings.Fields(flags)...), io.Discard, io.Discard, nil); got != 2 {
			t.Errorf("%s: exit %d", flags, got)
		}
	}
}

func TestShowTransfer(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	src, dst := t.TempDir(), t.TempDir()
	for _, dir := range []string{src, dst} {
		for n, data := range map[string]string{
			"amp.nam":   `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`,
			"lead.json": `{"schema_version":1,"name":"Lead","input_db":0,"output_db":0,"blocks":[{"id":"amp","kind":"nam","file":"amp.nam"}]}`,
		} {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	open := func(dir string) *library.Session {
		c, err := library.Scan(dir)
		if err != nil {
			t.Fatal(err)
		}
		s := &library.Session{Catalog: c}
		s.RestoreSelection()
		if s.ShowError != nil {
			t.Fatal(s.ShowError)
		}
		return s
	}
	s := open(src)
	e := s.Entries[1]
	if err := s.AssignRigSlot(0, e); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	ref := library.Reference(e.Path, e.Hash)
	show := library.Show{Songs: []library.Song{{Name: "Intro", BPM: 120, Rig: ref}}, Programs: []library.Program{{PC: 7, Rig: ref}}, Bindings: []library.Binding{{Action: "Output", CC: 9, Low: -30}}}
	ready, err := e.PrepareRig(nil)
	if err != nil {
		t.Fatal(err)
	}
	show.Banks = []library.SceneBank{{Rig: ref, Chain: library.SceneChain(ready.Preset.Rig), Count: 1, Slots: [3]*library.Scene{{Name: "Verse", Edit: ready.Mono.Settings()}}}}
	show.Songs[0].Scene = 1
	settings := practice.Default(48000, 120)
	settings.Loop, settings.Speed, settings.Target = true, 75, 90
	show.Songs[0].Practice = &library.Practice{Hash: strings.Repeat("a", 64), Frames: 48000, Settings: settings, Sections: library.Sections{&library.Section{Name: "Solo", Settings: settings}}}
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	call := func(code int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if got := run(args, &out, &out); got != code {
			t.Fatalf("%v: exit %d %.160s", args, got, out.String())
		}
		return out.String()
	}
	for _, part := range []string{"show", "slots"} {
		file := filepath.Join(t.TempDir(), "show.backup")
		backup := []string{"show", "backup", "--dir", src, "--part", part, "--out", file}
		call(2, append(backup, "--dir", src)...)
		call(2, append(backup, "--config=")...)
		call(2, append(backup, "--out", "  ")...)
		call(0, backup...)
		call(1, backup...)
		data, err := os.ReadFile(file)
		if err != nil || bytes.Contains(data, []byte(src)) || bytes.Contains(data, []byte("weights")) {
			t.Fatal(err)
		}
		restore := []string{"show", "restore", "--dir", dst, "--file", file}
		// The active sound is identical, but pressing A/B on the
		// destination would recall a different drive or level trim.
		rig := filepath.Join(dst, "lead.json")
		original, err := os.ReadFile(rig)
		if err != nil {
			t.Fatal(err)
		}
		for _, gain := range []string{`"other_db":3`, `"other_compensate":true`} {
			changed := bytes.Replace(original, []byte(`"id":"amp"`), []byte(`"id":"amp","amp_gain":{`+gain+`}`), 1)
			if err := os.WriteFile(rig, changed, 0600); err != nil {
				t.Fatal(err)
			}
			if got := call(1, append(restore, "--check")...); !strings.Contains(got, `Rig "Lead" changed`) {
				t.Fatal(got)
			}
		}
		if err := os.WriteFile(rig, original, 0600); err != nil {
			t.Fatal(err)
		}
		if part == "slots" {
			local := open(dst)
			local.ToggleFavorite(0)
			if err := local.SaveSelection(); err != nil {
				t.Fatal(err)
			}
		}
		preview := call(0, append(restore, "--check")...)
		call(2, append(restore, "--check", "--apply=")...)
		if part == "show" && (!strings.Contains(preview, "+ Song 1") || !strings.Contains(preview, "Solo")) {
			t.Fatal("missing song diff")
		}
		token := strings.Fields(preview)
		apply := append(restore, "--apply", token[len(token)-1])
		call(2, append(apply, "--check=false")...)
		call(2, append(apply, "--check")...)
		call(2, append(apply, "--check", "--check=false")...)
		if part == "show" {
			if len(open(dst).Show.Songs) != 0 {
				t.Fatal("check wrote Show")
			}
			if err := open(dst).SaveShow(library.Show{Channel: 4}); err != nil {
				t.Fatal(err)
			}
			call(1, apply...)
			if open(dst).Show.Channel != 4 {
				t.Fatal("stale overwrite")
			}
			token = strings.Fields(call(0, append(restore, "--check")...))
			apply = append(restore, "--apply", token[len(token)-1])
		}
		call(0, apply...)
		if part == "slots" {
			if err := os.WriteFile(filepath.Join(dst, "amp.nam"), []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			call(1, append(restore, "--check")...)
			original, err := os.ReadFile(filepath.Join(src, "amp.nam"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dst, "amp.nam"), original, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	dest := open(dst)
	if len(dest.Show.Songs) != 1 || len(dest.Show.Bindings) != 1 || len(dest.Show.Programs) != 1 || dest.Show.Songs[0].Rig == ref {
		t.Fatal(dest.Show)
	}
	if v := dest.Show.Songs[0].Practice; v == nil || v.Sections[0] == nil || v.Sections[0].Settings.Target != 90 || !dest.Entries[0].Favorite {
		t.Fatal("lost exercise or favorite")
	}
	if _, status := dest.ResolveRigSlot(0); status != library.RigSlotReady {
		t.Fatal(status)
	}
	call(0, "show", "check", "--dir", dst)
}
