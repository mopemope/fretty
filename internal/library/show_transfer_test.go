package library

import "testing"

func TestAmpToneShowCompatibility(t *testing.T) {
	dir, p := fixture(t)
	if err := SaveAs(dir, "test.json", p); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Portable reference exported by develop (b72c49c) before amp tone.
	// Both Show and slot backups must still resolve an unchanged Rig.
	ref := RigRef{fileKey("test.json"), "d718c05e56a9bce8576e8624e900fcf3309b49ac690221e09cfeafffe969e1da"}
	if err := c.transferResolver(true)(&ref, nil); err != nil {
		t.Fatal(err)
	}
}
