package diagnostics

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSummary(t *testing.T) {
	var out bytes.Buffer
	if err := Summary(&out, "testdata/v4.json"); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{
		"gapless=1 fallback=2 stopped=1 incomplete=1",
		"restart_requested=true restart_ms=10.000 result=started",
		"non_transition 2 64-64 0.300 0.400 0.400 0 1.400 1",
		"transition#1 0 — — — — — — —",
		"transition#2 1 64-64 1.500 1.500 1.500 1 1.300 0",
		"transition#3 1 64-64 0.800 0.800 0.800 0 2.000 1",
		"outcome=incomplete", "outcome=gapless preflight=admitted", "outcome=fallback preflight=admitted abort=deadline",
		"stream 2", "outcome=stopped", "stream 3", "restart_ms=— result=open_error", "outcome=fallback preflight=over_budget", "stream 4", "first_error@ms=open@91.000",
	} {
		_, rest, ok := strings.Cut(got, want)
		if !ok {
			t.Fatalf("missing or out of order: %s\n%s", want, out.String())
		}
		got = rest
	}
}

func TestSummaryLimits(t *testing.T) {
	data, err := os.ReadFile("testdata/v4.json")
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "log")
	check := func(want ...string) {
		t.Helper()
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err = Summary(&out, path)
		if len(want) == 0 {
			if err == nil || out.Len() != 0 {
				t.Fatal("expected rejection", err, out.String())
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range want {
			if !strings.Contains(out.String(), part) {
				t.Fatal(part, out.String())
			}
		}
	}
	streams := s["streams"].([]any)
	s["streams"] = streams[:1]
	first := streams[0].(map[string]any)
	normal := first["non_transition"].(map[string]any)
	thread := map[string]any{"samples": 2, "over_half_budget": 0, "low_cpu_over_budget": 0, "at_go_max": map[string]any{"cpu_ns": 100000, "policy": "other", "priority": 0}}
	normal["thread"] = thread
	check("other/nice=0", "0.100", "0.300")
	thread["samples"] = 3
	check()
	delete(normal, "thread")
	orig := first["switches"].([]any)
	repeated := make([]any, 129)
	for i := range repeated {
		repeated[i] = orig[0]
	}
	first["switches"] = repeated
	check()
	first["switches"] = repeated[:128]
	check("incomplete=128")
	first["switches"] = orig
	s["streams"] = streams[:3]
	check("restart_ms=— result=unknown")
	s["streams"] = []any{}
	s["setup_error"] = "model"
	check("streams=0", "setup_error=model")
	delete(s, "setup_error")
	var many []any
	for i := 0; i < 65; i++ {
		st := map[string]any{}
		for k, v := range streams[1].(map[string]any) {
			st[k] = v
		}
		offset := float64(i * 30000000)
		for _, k := range []string{"open_at_ns", "started_at_ns", "closing_at_ns", "closed_at_ns"} {
			st[k] = st[k].(float64) + offset
		}
		st["switches"] = []any{}
		many = append(many, st)
	}
	s["streams"] = many
	check()
	s["streams"] = many[:64]
	s["streams_dropped"] = 1
	s["switches_dropped"] = 2
	check("streams=64 streams_dropped=1 switches_dropped=2", "stream 64", "restart_ms=11.000 result=started")
}

func TestSummaryInvalid(t *testing.T) {
	data, err := os.ReadFile("testdata/v4.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bad\nfile")
	for _, pair := range [][2]string{
		{`"version": 4`, `"version": 3`},
		{`"mode":`, `"mode":"library","mode":`},
		{`"live": true`, `"live": null`},
		{`"go_over_budget": 0`, `"go_over_budget": 3`},
		{`"go_p99_ns": 400000`, `"go_p99_ns": 500000`},
		{`"restart_ns": 10000000`, `"restart_ns": -1`},
		{`"closed_at_ns": 92000000`, `"closed_at_ns": 1`},
		{`"go_total_ns": 600000`, `"go_total_ns": 800001`},
		{`"open_at_ns": 90000000`, `"open_at_ns": 90000000, "started_at_ns": 90500000`},
		{`"at_ns": 91000000`, `"at_ns": 81000000`},
		{"deadline", "other"}, {"gapless", "fallback"}, {"incomplete", "unknown"},
		{`"switches_dropped": 0`, `"other": 0`},
		{"library", strings.Repeat("a", limit)}, {"library", "\xff"},
	} {
		bad := strings.Replace(string(data), pair[0], pair[1], 1)
		if bad == string(data) {
			t.Fatal(pair[0])
		}
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := Summary(&out, path); err == nil || out.Len() != 0 || strings.Contains(err.Error(), "\n") {
			t.Fatal(pair[0], err, out.String())
		}
	}
}

func TestSummarySwitchTimes(t *testing.T) {
	var out bytes.Buffer
	if err := Summary(&out, "testdata/v4.json"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"to_fade_ms=1.000 to_applied_ms=2.500", "to_fade_ms=— to_applied_ms=—", "block estimates"} {
		if !strings.Contains(out.String(), want) {
			t.Error(want)
		}
	}
}
