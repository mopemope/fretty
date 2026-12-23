package toneplan

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryReadOnly(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // Listing doesn't require any device configuration.
	call := func(data string) Result { return Execute(t.Context(), "history", []byte(data)) }
	queue := filepath.Join(cache, "fretty-tone")
	if r := call("{}"); r.Code != "ok" || r.Count != 0 || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	if _, err := os.Stat(queue); !os.IsNotExist(err) {
		t.Fatal("history created cache", err)
	}
	base := PlanSpec{Version: 1, Amp: Ref{ID: "/private_key", SHA: "private_key", Role: "amp_cab"}}
	metal := comparison(base, "metal")[0]
	metal.Steps = []Adjustment{{"gate_threshold_db", -2}, {"tighter", 2}}
	other := base
	other.Amp.ID = "/another_private_key"
	var newest string
	for i := range 5 {
		id, err := store([]PlanSpec{metal, other, base})
		if err != nil {
			t.Fatal(err)
		}
		newest = id
		at := time.Now().Add(time.Duration(i-6) * time.Minute)
		if err := os.Chtimes(filepath.Join(queue, id+".plan"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	r := call("{}")
	if r.Code != "ok" || r.Count != 3 || len(r.History) != 3 || r.History[0].Batch != newest {
		t.Fatal(r)
	}
	first := r.History[0].Slots[0]
	if first.Style != "metal" || first.Variant != "Tight" || first.Slot != 1 || first.LastStep == nil ||
		*first.LastStep != metal.Steps[1] || first.Settings != (ToneSettings{Gain: 3, Bass: -4, Middle: 1, Treble: 1, Gate: -50}) {
		t.Fatal(first)
	}
	for _, b := range r.History {
		if len(b.Slots) != 3 || b.Slots[1].AssetGroup == first.AssetGroup ||
			b.Slots[2].AssetGroup != first.AssetGroup || b.Slots[2].Slot != 3 || b.Slots[2].LastStep != nil {
			t.Fatal(b)
		}
	}
	wire, err := json.Marshal(r)
	if err != nil || bytes.Contains(wire, []byte("private_key")) || bytes.Contains(wire, []byte("sha256")) {
		t.Fatal(string(wire), err)
	}
	if call(`{"limit":1}`).Count != 1 || call(`{"limit":8}`).Count != 5 {
		t.Fatal("limit ignored")
	}
	for _, bad := range []string{`{"limit":0}`, `{"limit":9}`, `{"limit":null}`, `{"limit":1,"limit":2}`, `{"batch":"latest"}`} {
		if r := call(bad); r.Code != "invalid_request" || len(r.History) != 0 || len(r.Hints) == 0 {
			t.Fatal(bad, r)
		}
	}
	path := filepath.Join(queue, newest+".plan")
	expired := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(path, expired, expired); err != nil {
		t.Fatal(err)
	}
	if r := call(`{"limit":8}`); r.Count != 4 || r.History[0].Batch == newest {
		t.Fatal(r)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("expired file removed", err)
	}
	if err := os.Chmod(queue, 0755); err != nil {
		t.Fatal(err)
	}
	if r := call("{}"); r.Code != "history_unavailable" || len(r.History) != 0 {
		t.Fatal(r)
	}
}

func TestHistoryRejectsInvalidCache(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := Execute(ctx, "history", []byte("{}")); r.Code != "cancelled" {
		t.Fatal(r)
	}
	id, err := store([]PlanSpec{{Version: 1, Reason: "/private_key"}})
	if err != nil {
		t.Fatal(err)
	}
	r := Execute(t.Context(), "history", []byte("{}"))
	if r.Code != "history_unavailable" || len(r.History) != 0 || bytes.Contains(fmt.Append(nil, r), []byte("private_key")) {
		t.Fatal(id, r)
	}
}
