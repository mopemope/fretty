package toneplan

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
)

func TestSimilarFeatures(t *testing.T) {
	// Scaling by an exact power of two must preserve all ratios. The
	// two pick windows in the shared dry stimulus differ by exactly 20 dB.
	x := evaluationRiff()
	a, err := features(x)
	if err != nil || math.Abs(a.Picking-20) > 0.001 {
		t.Fatal(a, err)
	}
	y := make([]float32, len(x))
	for i, v := range x {
		y[i] = v * 2
	}
	b, err := features(y)
	if err != nil || a != b {
		t.Fatal("level affected features", a, b, err)
	}
	for i := range y {
		y[i] = .25
	}
	if _, err := features(y); err == nil {
		t.Fatal("DC accepted")
	}
	clear(y)
	if _, err := features(y); err == nil {
		t.Fatal("silence accepted")
	}
}

func TestSimilarRank(t *testing.T) {
	dir, c, s := fixture(t)
	raw, err := os.ReadFile(c.Entries[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"copy": string(raw), "same": string(raw) + " ", "duplicate": string(raw) + " ", "other": strings.Replace(string(raw), "-0.5, 1, 3", "-0.5, 1, 0.5", 1), "gone": string(raw) + "  "} {
		if err := os.WriteFile(filepath.Join(dir, name+".nam"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// The first copy has a broken receipt. The other path is usable.
	if err := os.WriteFile(filepath.Join(dir, "duplicate.nam.credit"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err = c.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "gone.nam")); err != nil {
		t.Fatal(err)
	}
	var q similarRequest
	q.Reference.ID, q.Reference.SHA, q.Goal = s.Amp.ID, s.Amp.SHA, "similar"
	rank := func() Result { return q.rank(t.Context(), c, config.Audio{}) }
	r := rank()
	v := r.Similarity
	if v == nil || r.Count != 2 || v.Examined != 3 || v.Skipped != 1 || v.Total != 3 || v.Matches[0].Asset.Name != "same.nam" || v.Matches[0].Distance != 0 || v.Matches[1].Distance <= 0 {
		t.Fatal(r, v)
	}
	data, err := json.Marshal(r)
	if err != nil || strings.Contains(string(data), dir) || !strings.Contains(string(data), "vs_reference") {
		t.Fatal(string(data), err)
	}
	q.Query = "OTHER"
	if r := rank(); r.Count != 1 || r.Similarity.Matches[0].Distance <= 0 {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := q.rank(ctx, c, config.Audio{}); r.Code != cancelled.Error() {
		t.Fatal(r)
	}
	q.Reference.SHA = strings.Repeat("0", 64)
	if r := rank(); r.Code != Changed.Error() {
		t.Fatal(r)
	}
}

func TestSimilarPageAndValidation(t *testing.T) {
	_, c, s := fixture(t)
	var q similarRequest
	q.Reference.ID, q.Reference.SHA, q.Goal = s.Amp.ID, s.Amp.SHA, "similar"
	for i := 0; i <= SimilarPage; i++ {
		e := c.Entries[0]
		e.Hash = fmt.Sprintf("%064x", i)
		c.Entries = append(c.Entries, e)
	}
	for _, offset := range []int{0, SimilarPage} {
		q.Offset = offset
		r := q.rank(t.Context(), c, config.Audio{})
		v := r.Similarity
		if v == nil || v.Examined != min(SimilarPage, SimilarPage+1-offset) || v.Skipped != v.Examined || v.Next != SimilarPage-offset || r.Count != 0 {
			t.Fatal(r, v)
		}
	}
	for _, field := range []string{`"goal":""`, `"goal":"unknown"`, `"limit":0`, `"limit":6`, `"offset":-1`, `"stage":true`, `"path":"x"`} {
		req := fmt.Sprintf(`{"reference":{"id":%q,"sha256":%q},%s}`, s.Amp.ID, s.Amp.SHA, field)
		if r := Execute(t.Context(), "similar", []byte(req)); r.Code != Invalid.Error() {
			t.Fatal(req, r)
		}
	}
}

func TestSimilarGoals(t *testing.T) {
	for goal, want := range map[string]Features{"similar": {}, "tighter": {Low: -1, PalmLow: -2}, "responsive": {Picking: 2}, "tighter_responsive": {Low: -1, PalmLow: -2, Picking: 2}, "brighter": {High: 2}, "warmer": {High: -2}, "sustain": {Sustain: 3}} {
		m := MatchTone(Features{}, Profile{Features: want}, goal)
		if m.Delta != want || m.Distance != 0 {
			t.Fatal(goal, m)
		}
	}
}
