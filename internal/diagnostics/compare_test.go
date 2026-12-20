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
	// A v4 library report belongs to summary. Say so instead of calling it invalid.
	out.Reset()
	if err := Compare(&out, []string{path, "testdata/v4.json"}); err == nil || !strings.Contains(err.Error(), "Unsupported diagnostics version") || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
	for _, version := range []string{`"version":0`, `"version":-1`} {
		if err := Compare(&out, []string{write("version", strings.Replace(string(data), `"version":1`, version, 1))}); err == nil || err.Error() == "" || strings.Contains(err.Error(), "Unsupported") {
			t.Fatal(version, err)
		}
	}
}

func TestCompareOversampling(t *testing.T) {
	const legacy = "testdata/v1.json"
	data, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatal(err)
	}
	const fields = `"nam_oversampling":{"requested":2,"applied":1,"fallback_reason":"over_budget"}`
	v3 := strings.Replace(string(data), `"version":1`, `"version":3,`+fields, 1)
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	rig := strings.NewReplacer(`"version":1`, `"version":2`, `"mode":"nam"`, `"mode":"rig"`).Replace(string(data))
	var out strings.Builder
	if err := Compare(&out, []string{legacy, write("rig", rig), write("v3", v3)}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	for i, want := range []string{"—", "—", "2x→1x/over_budget"} {
		row := strings.Fields(lines[i+1])
		if row[len(row)-2] != want {
			t.Fatal(out.String())
		}
	}
	for _, change := range [][2]string{
		{fields + ",", ""}, {fields, fields + "," + fields}, {`"version":3`, `"version":1`},
		{`"mode":"nam"`, `"mode":"bypass"`}, {`"requested":2`, `"requested":1`},
		{`"requested":2`, `"requested":8`}, {`"applied":1`, `"applied":2`},
		{`"applied":1`, `"applied":null`}, {`"applied":1`, `"applied":1,"applied":1`},
		{`"applied":1,`, ""}, {"over_budget", "none"}, {"over_budget", "unknown"},
	} {
		out.Reset()
		bad := strings.Replace(v3, change[0], change[1], 1)
		if err := Compare(&out, []string{legacy, write("bad", bad)}); err == nil || out.Len() != 0 {
			t.Fatalf("accepted %q", change)
		}
	}
}

func TestCompareThread(t *testing.T) {
	data, err := os.ReadFile("testdata/v1.json")
	if err != nil {
		t.Fatal(err)
	}
	const thread = `"thread":{"samples":2,"over_half_budget":1,"low_cpu_over_budget":1,"at_go_max":{"cpu_ns":1000000,"policy":"rr","priority":3}},`
	parse := func(field string) error {
		var r report
		return r.parse([]byte(strings.Replace(string(data), `"version"`, field+`"version"`, 1)))
	}
	if err := parse(thread); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{"1000000", "6000001"}, {"1000000", "-1"},
		{`"samples":2`, `"samples":3`}, {`"samples":2`, `"samples":0`},
		{`"rr"`, `"invalid"`}, {`"priority":3`, `"priority":0`},
		{`"priority":3`, `"priority":1,"priority":3`},
		{`"low_cpu_over_budget":1`, `"low_cpu_over_budget":2`},
		{`"over_half_budget":1`, `"over_half_budget":3`},
	} {
		if parse(strings.Replace(thread, change[0], change[1], 1)) == nil {
			t.Fatal(change)
		}
	}
}
