package library

import (
	"strings"
	"testing"
)

func TestNAMRole(t *testing.T) {
	_, p := fixture(t)
	d := Draft{Preset: p}
	before := p.Rig.Blocks[0]
	if err := d.SetNAMRole("room"); err == nil || len(d.undo) != 0 {
		t.Fatal("accepted IR role")
	}
	for _, role := range []string{"amp_head", "amp_cab", "cab", "pedal", "preamp", "power_amp", "eq", "unknown", ""} {
		if err := d.SetNAMRole(role); err != nil {
			t.Fatal(err)
		}
		b := d.Preset.Rig.Blocks[0]
		if b.Role != role || b.SHA256 != before.SHA256 || b.Size != before.Size || p.Rig.Blocks[0].Role != "" {
			t.Fatal("unexpected draft change", role)
		}
	}
	if err := d.SetNAMRole("amp_cab"); err != nil {
		t.Fatal(err)
	}
	same := Entry{Kind: "nam", Path: before.File, Hash: before.SHA256}
	current := d.Preset.Rig
	if err := d.Apply("enter", same); err != nil || d.Preset.Rig != current {
		t.Fatal("reselecting the same NAM changed the draft", err)
	}
	for _, replacement := range []Entry{
		{Kind: "nam", Path: "replacement.nam", Hash: before.SHA256, Gear: "amp_cab"},
		{Kind: "nam", Path: before.File, Hash: "different"},
	} {
		if err := d.Apply("enter", replacement); err != nil {
			t.Fatal(err)
		}
		if d.Preset.Rig.Blocks[0].Role != "" {
			t.Fatal("assumed replacement role")
		}
		d.Undo(false)
		if d.Preset.Rig.Blocks[0].Role != "amp_cab" {
			t.Fatal("undo lost role")
		}
	}
}

// Rig files may spell the hash in upper case. Picking the same capture
// again must keep the stage's own classification and size.
func TestPrepareAmpEditSameCaptureUpperHash(t *testing.T) {
	_, p := fixture(t)
	b := &p.Rig.Blocks[0]
	same := Entry{Kind: "nam", Path: b.File, Hash: b.SHA256}
	b.SHA256, b.Role, b.Size = strings.ToUpper(b.SHA256), "amp_head", "full"
	r, err := PrepareAmpEdit(p, 0, same)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Preset.Rig.Blocks[0]; got.Role != "amp_head" || got.Size != "full" {
		t.Fatalf("role %q size %q", got.Role, got.Size)
	}
}
