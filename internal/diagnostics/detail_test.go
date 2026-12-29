package diagnostics

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSummaryNodeWindows(t *testing.T) {
	const ms = time.Millisecond
	h := &Timeline{End: 4 * ms, Recent: []Incident{{At: ms}, {At: ms + 1}, {At: 2 * ms}}, Markers: []Marker{{At: 2 * ms}, {At: 3 * ms}}}
	const samples = `[
		{"node":1,"at_ms":1,"err":4},
		{"node":2,"at_ms":0,"err":8},
		{"node":1,"at_ms":2,"err":6},
		{"node":2,"at_ms":3,"err":0},
		{"node":1,"at_ms":4,"err":6},
		{"node":1,"at_ms":5,"err":7}]`
	var b bytes.Buffer
	if _, err := renderNodes(&b, []byte(samples), h); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(b.String()), " ")
	for _, want := range []string{"1 — 1.000 — — —", "1 1.000 2.000 2 2 1", "2 0.000 3.000 — 3 2", "1 2.000 4.000 0 0 1", "1 4.000 5.000 1 — —"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestSummaryNodesValidation(t *testing.T) {
	const good = `{"node":1,"at_ms":1,"err":4}`
	path := filepath.Join(t.TempDir(), "samples")
	for _, input := range []string{
		"null", "[]", good, "[" + good + "," + good + "]",
		"[" + strings.Repeat(good+",", 4096) + good + "]",
		`[{"node":0,"at_ms":1,"err":1}]`,
		`[{"node":65,"at_ms":1,"err":1}]`,
		`[{"node":1,"at_ms":-1,"err":1}]`,
		`[{"node":1,"at_ms":9223372036855,"err":1}]`,
		`[{"node":1,"at_ms":1,"err":null}]`,
		`[{"node":1,"at_ms":1,"err":1,"err":2}]`,
		`[{"node":1,"at_ms":1,"err":1,"name":"private"}]`,
		`[{"node":"private","at_ms":1,"err":1}]`,
	} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if err := SummaryWithNodes(&b, "testdata/v4.json", path); err == nil || b.Len() != 0 || strings.Contains(err.Error(), "private") {
			t.Fatalf("invalid input of length %d: err=%v output=%d", len(input), err, b.Len())
		}
	}
}

func TestMarkerWindow(t *testing.T) {
	const ms = time.Millisecond
	h := Timeline{End: 100 * ms, Recent: []Incident{
		{Stream: 1, At: 50 * ms, Frames: 1},
		{Stream: 2, At: 52*ms - 1, Frames: 2},
		{Stream: 2, At: 52 * ms, Frames: 48, Go: ms + 1, CPU: -1, Muted: true},
		{Stream: 2, At: 60 * ms, Frames: 96, Go: ms, CPU: ms / 2, Previous: 48, Interval: 2 * ms, Transition: true},
		{Stream: 2, At: 60*ms + 1, Frames: 3},
	}, Markers: []Marker{{Stream: 2, At: 60 * ms}, {Stream: 3, At: 95 * ms}}}
	nodes := []nodeSample{{at: 50 * ms, node: 1, err: 4}, {at: 60 * ms, node: 1, err: 1}, {at: 62 * ms, node: 1, err: 4}}
	var b bytes.Buffer
	h.renderMarkers(&b, 8*ms, nodes)
	got := b.String()
	for _, want := range []string{"0.000 ms before · transition_unmuted", "CPU_ms=0.500 off_CPU_ms=0.500", "long_interval", "8.000 ms before · steady_muted", "CPU_ms=— off_CPU_ms=— processing_overrun", "Check switch", "ERR_delta=— (reset)", "No retained incident", "Node interval at key press: —"} {
		if !strings.Contains(got, want) {
			t.Fatal(want, got)
		}
	}
	if strings.Count(got, " ms before ·") != 2 || strings.Count(got, "ERR_delta=") != 1 || strings.Index(got, "transition") > strings.Index(got, "steady") {
		t.Fatal(got)
	}
	b.Reset()
	h.Overwritten = 1
	h.Markers = []Marker{{Stream: 1, At: 49 * ms}}
	h.renderMarkers(&b, 8*ms, nil)
	if !strings.Contains(b.String(), "incomplete") || strings.Contains(b.String(), "No retained") {
		t.Fatal(b.String())
	}
}
