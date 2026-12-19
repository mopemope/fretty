package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/library"
)

func BenchmarkChooserFilter(b *testing.B) {
	c := &chooser{query: "amp"}
	for i := range 4096 {
		c.entries = append(c.entries, newSearchableNAM(library.Entry{Path: fmt.Sprintf("/tmp/models/folder-%d/clean-amp-%04d.nam", i/10, i), Hash: strings.Repeat("1", 64)}))
	}
	c.filter()
	b.ReportAllocs()
	for b.Loop() {
		c.filter()
		if len(c.visible) != 4098 {
			b.Fatal(len(c.visible))
		}
	}
}
