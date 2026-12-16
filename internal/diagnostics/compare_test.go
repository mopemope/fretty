package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	const path = "testdata/v1.json"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, body string) string {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return f
	}
	zero := write("zero", `{"version":1,"started_at":"2026-01-01T00:00:00Z","ui":"line","mode":"bypass",
 "requested_frames":512,"input_period_frames":null,"output_period_frames":null,
 "callbacks":0,"min_frames":0,"max_frames":0,"go_max_ns":0,"go_max_at_ns":0,"go_p99_ns":0,"go_over_budget":0,
 "interval_max_ns":0,"interval_max_at_ns":0,"interval_over_budget":0,
 "mute_changes":[],"mute_changes_dropped":0,"last_block_end_ns":0,"events":[],"events_dropped":0,"first_audio_error":{"at_ns":0,"kind":"stopped"}}`)
	lost := write("lost", strings.NewReplacer(`changes_dropped":0`, `changes_dropped":1`, `events_dropped":0`, `events_dropped":2`).Replace(string(data)))
	rig := write("rig", strings.NewReplacer(`"version":1`, `"version":2`, `"mode":"nam"`, `"mode":"rig"`).Replace(string(data)))
	var out strings.Builder
	if err := Compare(&out, []string{path, rig}); err != nil || !strings.Contains(out.String(), "tui/rig") {
		t.Fatal(err, out.String())
	}
	out.Reset()
	if err := Compare(&out, []string{zero, path, lost}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	for i, want := range []string{"line/bypass 512 — — 0 — — — — — — — — 0 0 stopped@0.000", "tui/nam 256 — 128 2 128-256 6.000 6.000 1 50.000 8.000 1 6.000 0 0 —", "8.000 1 — 2 1 —"} {
		if !strings.Contains(strings.Join(strings.Fields(lines[i+1]), " "), want) {
			t.Fatal(out.String())
		}
	}
	for _, body := range []string{"{}", string(data) + "x", string(data) + "{}", strings.Repeat(" ", limit) + string(data),
		strings.Replace(string(data), `"version":1`, `"version":2`, 1),
		strings.Replace(string(data), `"version":1`, `"version":1,"version":1`, 1),
		strings.Replace(string(data), `"at_ns":0`, `"at_ns":0,"at_ns":0`, 1),
		strings.Replace(string(data), `"at_ns":0`, `"at_ns":-1`, 1),
		strings.Replace(string(data), `"callbacks":2`, `"callbacks":null`, 1),
		strings.Replace(string(data), `"max_frames":256`, `"max_frames":257`, 1),
		strings.Replace(string(data), `"go_max_at_ns":14000000`, `"go_max_at_ns":1`, 1),
		strings.Replace(string(data), `"first_audio_error":null`, `"first_audio_error":{"kind":"unknown","at_ns":0}`, 1),
		strings.Replace(string(data), "6000000", "-1", 1)} {
		out.Reset()
		if err := Compare(&out, []string{path, write("bad\n\x1b", body)}); err == nil || strings.ContainsAny(err.Error(), "\n\x1b") || out.Len() != 0 {
			t.Fatal(err, out.String())
		}
	}
	if _, err := read(dir); err == nil {
		t.Fatal("directory")
	}
}
