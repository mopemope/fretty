package library

import (
	"github.com/mopemope/fretty.go/internal/dsp"
	"testing"
)

func TestReplaceRoomIR(t *testing.T) {
	_, p := fixture(t)
	for _, role := range []string{"room", "reverb", "cab"} {
		p.Rig.Blocks = []dsp.Block{{ID: "tail", Kind: "ir", Branch: "post", Role: role, File: "old.wav", Mix: .25}}
		d := Draft{Preset: p}
		if err := d.Apply("enter", Entry{Path: "new.wav", Kind: "ir"}); err != nil {
			t.Fatal(err)
		}
		b := d.Preset.Rig.Blocks[0]
		if b.Role != role || b.File != "new.wav" || b.Branch != "post" || b.Mix != .25 {
			t.Fatalf("replacement lost settings: %+v", b)
		}
		if err := d.Apply("enter", Entry{Path: "new.nam", Kind: "nam"}); err != nil {
			t.Fatal(err)
		}
		if d.Preset.Rig.Blocks[0].Role != "" {
			t.Fatal("IR role on NAM")
		}
	}
}
