package library

import "testing"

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
	if err := d.Apply("enter", Entry{Kind: "nam", Path: "replacement.nam", Gear: "amp_cab"}); err != nil {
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
