package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func checkShowCLI(t *testing.T, dir string, code int, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if got := runCLI(append([]string{"show", "check", "--dir", dir}, args...), &out, &out, nil); got != code {
		t.Fatalf("%v exit %d, want %d: %.600s", args, got, code, &out)
	}
	return out.String()
}

func checkRig(t *testing.T, dir, name string, rate, output int) library.Entry {
	t.Helper()
	for file, data := range map[string]string{
		name + ".nam":  fmt.Sprintf(`{"version":"0.5.4","architecture":"Linear","sample_rate":%d,"config":{"receptive_field":1,"bias":false},"weights":[1]}`, rate),
		name + ".json": fmt.Sprintf(`{"schema_version":1,"name":%q,"input_db":0,"output_db":%d,"blocks":[{"id":"amp","kind":"nam","file":"%s.nam"}]}`, name, output, name),
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range c.Entries {
		if e.Kind == "rig" && e.Name == name {
			return e
		}
	}
	t.Fatal("missing Rig", name)
	return library.Entry{}
}

func TestShowCheckAll(t *testing.T) {
	dir, state := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	old := checkRig(t, dir, "Lead", 48000, 0)
	ready, err := old.PrepareRig(nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := library.Reference(old.Path, old.Hash)
	bank := library.SceneBank{Rig: ref, Chain: library.SceneChain(ready.Preset.Rig), Count: 1}
	bank.Slots[0] = &library.Scene{Name: "Clean", Edit: ready.Mono.Settings()}
	next := checkRig(t, dir, "Lead", 48000, -3)
	latest := library.Reference(next.Path, next.Hash)
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: c}
	show := library.Show{Songs: []library.Song{{Name: "Intro", Rig: latest, BPM: 120}}, Banks: []library.SceneBank{bank},
		Programs: []library.Program{{PC: 7, Rig: ref}, {PC: 8, Rig: latest}}}
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	for i, e := range []library.Entry{old, next} {
		if err := s.AssignRigSlot(i, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	if got := checkShowCLI(t, dir, 0); got != "1 OK \"Intro\"\n" {
		t.Fatal(got)
	}
	if err := c.BackupShow(filepath.Join(t.TempDir(), "show.json"), false); err == nil {
		t.Fatal("stale bank should block backup")
	}
	out := checkShowCLI(t, dir, 1, "--all")
	for _, part := range []string{`1 OK "Intro"`, `Bank 1: Rig "Lead" changed`, `PC 7: Rig "Lead" changed`, "PC 8: OK", `Slot 1: Rig "Lead" changed`, "Slot 2: OK", "Show references: FAILED", "Slot references: FAILED"} {
		if !strings.Contains(out, part) {
			t.Fatalf("missing %q: %s", part, out)
		}
	}
	show.Banks = nil
	show.Programs = show.Programs[1:]
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	s.ClearRigSlot(0)
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	out = checkShowCLI(t, dir, 0, "--all")
	if !strings.Contains(out, "Show references: OK") || !strings.Contains(out, "Slot references: OK") {
		t.Fatal(out)
	}
	files, err := filepath.Glob(filepath.Join(state, "fretty", "library", "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	for _, invalid := range []string{"{", "null"} {
		if err := os.WriteFile(files[0], []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		out = checkShowCLI(t, dir, 1, "--all")
		if !strings.Contains(out, "Slot references: unreadable") || !strings.Contains(out, "Show references: OK") {
			t.Fatal(out)
		}
		checkShowCLI(t, dir, 0)
	}
	if err := os.WriteFile(files[0], []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if out := checkShowCLI(t, dir, 0, "--all"); !strings.Contains(out, "Slot references: none assigned") {
		t.Fatal(out)
	}
}

func TestShowSoundContinues(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	bad := checkRig(t, dir, "Bad", 44100, 0)
	good := checkRig(t, dir, "Good", 48000, 0)
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: c}
	songs := make([]library.Song, 128)
	for i := range songs {
		songs[i] = library.Song{Rig: library.Reference(bad.Path, bad.Hash), BPM: 100, Name: "Wrong rate"}
	}
	songs[127] = library.Song{Rig: library.Reference(good.Path, good.Hash), BPM: 90, Name: "End"}
	if err := s.SaveShow(library.Show{Songs: songs}); err != nil {
		t.Fatal(err)
	}
	checkShowCLI(t, dir, 0)
	out := checkShowCLI(t, dir, 1, "--sound", "--all")
	if strings.Count(out, "expected explicit 48000 Hz, got 44100") != 127 || !strings.Contains(out, `128 OK "End"`) || !strings.Contains(out, "90 BPM") || !strings.Contains(out, "extended riff") || !strings.Contains(out, "Show references: OK") {
		t.Fatal(out[:min(len(out), 800)])
	}
}

func TestShowSoundScenes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	e := checkRig(t, dir, "Lead", 48000, 0)
	r, err := e.PrepareRig(nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := library.Reference(e.Path, e.Hash)
	edit := r.Mono.Settings()
	edit.Blocks[0].OutDB = -3
	bank := library.SceneBank{Rig: ref, Chain: library.SceneChain(r.Preset.Rig), Count: 1}
	bank.Slots[0] = &library.Scene{Name: "Quiet", Input: -1, Output: -2, Edit: edit}
	edit.Blocks[0].OutDB = 0
	bank.Slots[1] = &library.Scene{Name: "Hot", Input: 12, Output: 12, Edit: edit}
	edit.FX.Delay = dsp.Delay{Enabled: true, Sync: "1/4", TimeMS: 350, Mix: 1}
	bank.Slots[2] = &library.Scene{Name: "Echo", Edit: edit}
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: c}
	show := library.Show{Banks: []library.SceneBank{bank}}
	for _, song := range []library.Song{{Name: "Start", BPM: 120}, {Name: "Soft", Scene: 1, BPM: 120}, {Name: "Too loud", Scene: 2, BPM: 120}, {Name: "Slow", Scene: 3, BPM: 40}, {Name: "Fast", Scene: 3, BPM: 120}, {Name: "End", BPM: 120}} {
		song.Rig = ref
		show.Songs = append(show.Songs, song)
	}
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	dry := filepath.Join(t.TempDir(), "dry.wav")
	if err := os.WriteFile(dry, comparisonSine(1, 48000), 0600); err != nil {
		t.Fatal(err)
	}
	// A 0.1 peak sine through unity should read -20 dBTP at two decimals.
	// The scene attenuates exactly 6 dB across the input, stage and output.
	out := checkShowCLI(t, dir, 1, "--sound", "--dry", dry)
	for _, part := range []string{"dry WAV", `1 OK "Start"`, "-20.00 dBTP", `2 OK "Soft"`, "Scene A", "-26.00 dBTP", "-6.00 LU", `3 CLIP "Too loud"`, `4 SILENT "Slow"`, `5 OK "Fast"`, `6 OK "End"`, "clips", "trim", "LUFS"} {
		if !strings.Contains(out, part) {
			t.Errorf("missing %q: %s", part, out)
		}
	}
	t.Log(out)
	for _, args := range [][]string{{"--dry", dry}, {"--sound", "--dry", ""}, {"--sound", "--sound"}, {"--all", "--all"}, {"--full-scale-dbu", "0"}, {"--sound", "--full-scale-dbu", "NaN"}, {"--sound", "--dry", dry, "--dry", dry}} {
		checkShowCLI(t, dir, 2, args...)
	}
	checkShowCLI(t, dir, 1, "--sound", "--dry", e.Path)
}

func TestShowSoundReadOnly(t *testing.T) {
	dir, state := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	e := checkRig(t, dir, "Clean", 48000, 0)
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: c}
	song := library.Song{Name: "Repeat", Rig: library.Reference(e.Path, e.Hash), BPM: 120}
	if err := s.SaveShow(library.Show{Songs: []library.Song{song, song}}); err != nil {
		t.Fatal(err)
	}
	if err := s.AssignRigSlot(1, e); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(state, "fretty", "*", "*.json"))
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := map[string][]byte{}
	for _, file := range append(files, e.Path) {
		before[file] = read(file)
	}
	out := checkShowCLI(t, dir, 0, "--all", "--file", "../../examples/config.json", "--sound", "--full-scale-dbu", "-3")
	if !strings.Contains(out, "Slot 2: OK") || !strings.Contains(out, "Δ prev 0.00 LU") || strings.Count(out, "trim 0.00 dB") != 2 {
		t.Fatal(out)
	}

	// A short valid DI has no 400 ms loudness window, but still has a peak.
	dry := filepath.Join(t.TempDir(), "short.wav")
	w := comparisonSine(1, 19199)
	if err := os.WriteFile(dry, w, 0600); err != nil {
		t.Fatal(err)
	}
	out = checkShowCLI(t, dir, 0, "--sound", "--dry", dry)
	if strings.Count(out, "n/a LUFS · -20.00 dBTP") != 2 || strings.Contains(out, "Inf") || strings.Contains(out, "NaN") {
		t.Fatal(out)
	}
	// Two samples at +0.8 followed by two at -0.8 have intersample
	// peaks above full scale despite zero clipped samples.
	for i := range 19199 {
		x := int16(26214)
		if i%4 >= 2 {
			x = -x
		}
		binary.LittleEndian.PutUint16(w[44+2*i:], uint16(x))
	}
	if err := os.WriteFile(dry, w, 0600); err != nil {
		t.Fatal(err)
	}
	out = checkShowCLI(t, dir, 1, "--sound", "--dry", dry)
	if strings.Count(out, " PEAK ") != 2 || strings.Count(out, "clips 0/0") != 2 || strings.Count(out, "trim n/a") != 2 {
		t.Fatal(out)
	}
	for file, want := range before {
		if !bytes.Equal(read(file), want) {
			t.Fatalf("check altered %s", file)
		}
	}

	for _, file := range files {
		if filepath.Base(filepath.Dir(file)) == "shows" {
			if err := os.WriteFile(file, []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	out = checkShowCLI(t, dir, 1, "--sound", "--all")
	if !strings.Contains(out, "Invalid show file") || !strings.Contains(out, "Slot 2: OK") {
		t.Fatal(out)
	}
}

func TestShowCheckAllAmbiguousName(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	e := checkRig(t, dir, "Twin.rig", 48000, 0)
	data, err := os.ReadFile(e.Path)
	if err != nil {
		t.Fatal(err)
	}
	// The legacy .rig name maps to the same .rig.json path on restore.
	if err := os.WriteFile(filepath.Join(dir, "Twin.rig"), data, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &library.Session{Catalog: c}
	song := library.Song{Name: "Intro", Rig: library.Reference(e.Path, e.Hash), BPM: 120}
	if err := s.SaveShow(library.Show{Songs: []library.Song{song}}); err != nil {
		t.Fatal(err)
	}
	checkShowCLI(t, dir, 0)
	out := checkShowCLI(t, dir, 1, "--all", "--sound")
	if !strings.Contains(out, "Song 1: Ambiguous relative Rig name") || !strings.Contains(out, "Show references: FAILED") || !strings.Contains(out, `1 OK "Intro"`) {
		t.Fatal(out)
	}
}

func TestShowSoundCalibration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for file, data := range map[string]string{
		"amp.nam":     `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"metadata":{"input_level_dbu":0},"weights":[1]}`,
		"manual.json": `{"schema_version":1,"name":"Manual","input_db":0,"output_db":0,"blocks":[{"id":"amp","kind":"nam","file":"amp.nam","calibrate":true}]}`,
		"auto.json":   `{"schema_version":1,"name":"Auto","input_db":0,"output_db":0,"blocks":[{"id":"amp","kind":"nam","file":"amp.nam"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	var show library.Show
	for _, e := range c.Entries {
		if e.Kind == "rig" {
			show.Songs = append(show.Songs, library.Song{Name: e.Name, Rig: library.Reference(e.Path, e.Hash), BPM: 120})
		}
	}
	s := &library.Session{Catalog: c}
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	dry := filepath.Join(t.TempDir(), "dry.wav")
	if err := os.WriteFile(dry, comparisonSine(1, 48000), 0600); err != nil {
		t.Fatal(err)
	}
	out := checkShowCLI(t, dir, 1, "--sound", "--dry", dry)
	if !strings.Contains(out, "Specify the device level with --full-scale-dbu") || !strings.Contains(out, "-20.00 dBTP") {
		t.Fatal(out)
	}
	cfg := filepath.Join(t.TempDir(), "config.json")
	data := `{"schema_version":1,"audio":{"input_device":"IN","output_device":"OUT","input_channel":0,"sample_rate_hz":48000,"block_frames":128,"auto_nam_dbu":-3},"model_file":""}`
	if err := os.WriteFile(cfg, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	// With a 0 dBu model reference, -3 dBu automatic and +3 dBu explicit
	// calibration must move the same -20 dBTP input in opposite directions.
	out = checkShowCLI(t, dir, 0, "--sound", "--file", cfg, "--dry", dry, "--full-scale-dbu", "3")
	for _, part := range []string{`Rig "Manual" · 120 BPM · -17.00 LUFS · -17.00 dBTP`, `Rig "Auto" · 120 BPM · -23.00 LUFS · -23.00 dBTP`} {
		if !strings.Contains(out, part) {
			t.Fatal(out)
		}
	}
}

func TestShowTransitions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := checkRig(t, dir, "Intro", 48000, 0)
	b := checkRig(t, dir, "Solo", 48000, -3)
	ready, err := a.PrepareRig(nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	ref := library.Reference(a.Path, a.Hash)
	bank := library.SceneBank{Rig: ref, Count: 1, Chain: library.SceneChain(ready.Preset.Rig)}
	bank.Slots[0] = &library.Scene{Name: "Clean", Edit: ready.Mono.Settings()}
	s := &library.Session{Catalog: c}
	if err := s.SaveShow(library.Show{Banks: []library.SceneBank{bank}, Songs: []library.Song{
		{Name: "Intro", Rig: ref, BPM: 120}, {Name: "Scene", Rig: ref, Scene: 1, BPM: 90}, {Name: "Base", Rig: ref, BPM: 120}, {Name: "Solo", Rig: library.Reference(b.Path, b.Hash), BPM: 100},
	}}); err != nil {
		t.Fatal(err)
	}
	out := checkShowCLI(t, dir, 0, "--all", "--sound", "--transitions")
	for _, part := range []string{"1 -> 2  Scene in place", "2 -> 3  Reload", "3 -> 4  Reload", "Scene candidate", "Different chain or mixer", "budget not measured", "warmup", "not switch latency"} {
		if !strings.Contains(out, part) {
			t.Fatal(part, out)
		}
	}
	if strings.Contains(out, "4 -> 1") {
		t.Fatal(out)
	}
	if out := checkShowCLI(t, dir, 0, "--transitions", "--probe", "--oversample", "1"); !strings.Contains(out, "1 -> 2  Scene in place") || strings.Count(out, "Steady · 1x") != 3 || strings.Contains(out, "budget not measured") {
		t.Fatal(out)
	}
	if err := os.Remove(b.Path); err != nil {
		t.Fatal(err)
	}
	out = checkShowCLI(t, dir, 1, "--transitions", "--wrap", "--probe")
	if !strings.Contains(out, " -> unavailable") || !strings.Contains(out, "unavailable -> 1x") || strings.Contains(out, "0x") {
		t.Fatal(out)
	}
	if !strings.Contains(out, "4 -> 1  Unavailable") || !strings.Contains(out, "3 -> 4  Unavailable") || !strings.Contains(out, "1 -> 2  Scene in place") {
		t.Fatal(out)
	}
	for _, args := range [][]string{{"--wrap"}, {"--probe"}, {"--transitions", "--oversample", "2"}, {"--transitions", "--probe", "--oversample", "3"}, {"--transitions", "--transitions"}} {
		checkShowCLI(t, dir, 2, args...)
	}
}
