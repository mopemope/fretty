package toneplan

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/mopemope/fretty.go/internal/assetcredit"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func rankingCatalog(t testing.TB, n int) *library.Catalog {
	dir := t.TempDir()
	c := new(library.Catalog)
	for i := range n {
		name := fmt.Sprintf("Clean Twin %04d", i)
		c.Entries = append(c.Entries, library.Entry{Kind: "nam", Path: filepath.Join(dir, name+".nam"), Name: name, Make: "Example", Tags: []string{"warm", "clean"}})
	}
	return c
}

func BenchmarkRankedGuide(b *testing.B) {
	c := rankingCatalog(b, 1024)
	for _, query := range []string{"", "クリーン twin", "absent twin"} {
		b.Run("query="+query, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r := rankedGuide(b.Context(), c, query, config.Audio{})
				if r.Count != 3 || !r.HasMore {
					b.Fatal(r)
				}
			}
		})
	}
}

func TestRankedGuideLateMatch(t *testing.T) {
	c := rankingCatalog(t, 100)
	c.Entries[99].Name = "Clean Twin"
	r := rankedGuide(t.Context(), c, "clean twin", config.Audio{})
	if r.Count != 3 || !r.HasMore || r.Candidates[0].Name != "Clean Twin" || r.Candidates[1].Name != "Clean Twin 0000" || r.Candidates[2].Name != "Clean Twin 0001" {
		t.Fatal(r.Candidates)
	}
}

func TestRepeatedSearchMetadata(t *testing.T) {
	c := rankingCatalog(t, 4)
	c.Entries[0].Tags = []string{"メタル", "Shared Tag"}
	c.Entries[2].Model = "メタル"
	c.Entries[2].Tags = []string{"Shared Tag"}
	for _, audio := range []config.Audio{{}, {OutputDevice: "SHARED TAG"}, {}} {
		want := 2
		if audio.OutputDevice != "" {
			want = 0
		}
		search := SearchLocal(c, Query{Query: "shared"}, audio)
		guide := rankedGuide(t.Context(), c, "shared", audio)
		if search.Count != want || guide.Count != want {
			t.Fatalf("search %d, guide %d, want %d", search.Count, guide.Count, want)
		}
	}
	r := rankedGuide(t.Context(), c, "metal", config.Audio{})
	if r.Count != 2 || r.Candidates[0].Name != c.Entries[0].Name || r.Candidates[1].Name != c.Entries[2].Name {
		t.Fatal(r.Candidates)
	}
}

func TestRankedGuideOverflow(t *testing.T) {
	for _, query := range []string{"", "Clean Twin"} {
		c := rankingCatalog(t, 6)
		for i := range c.Entries {
			c.Entries[i].Name = "Clean Twin"
		}
		// A changed receipt cannot fill an output or overflow slot.
		c.Entries[0].CreditState = assetcredit.Invalid
		c.Entries[3].CreditState = assetcredit.Invalid
		for _, n := range []int{5, 6} {
			sub := *c
			sub.Entries = c.Entries[:n]
			r := rankedGuide(t.Context(), &sub, query, config.Audio{})
			if r.Count != 3 || r.HasMore != (n == 6) {
				t.Fatal(n, r.GuideResult)
			}
			for i, k := range []int{1, 2, 4} {
				if r.Candidates[i].ID != id(c.Entries[k]) {
					t.Fatal("tie order", r.Candidates)
				}
			}
		}
	}
}
