package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToneProfile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	path := filepath.Join(base, "fretty", "tone-profile.json")
	if p, err := ReadToneProfile(); err != nil || p.Count != 0 {
		t.Fatal(p, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("read created state")
	}
	v := ToneVote{-1, 1, 0, -1}
	for i := 1; i <= 3; i++ {
		p, err := SaveToneVote(v)
		if err != nil || p.Count != i || p.Low.Lower != i || p.High.Higher != 0 || (p.Low.Trend == "lower") != (i == 3) {
			t.Fatal(p, err)
		}
	}
	p, err := SaveToneVote(v.Reverse())
	if err != nil || p.Middle.Trend != "higher" || p.Crest.Higher != 1 {
		t.Fatal(p, err)
	}
	if p, err = UndoToneVote(); err != nil || p.Count != 3 || p.Crest.Higher != 0 {
		t.Fatal(p, err)
	}
	if err := ClearToneProfile(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("not cleared")
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveToneVote(v); err == nil {
		t.Fatal("overwrote invalid profile")
	}
	if err := os.Rename(path, path+".bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".bak", path); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveToneVote(v); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestToneProfileRetention(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	v := ToneVote{1, 0, 0, 0}
	if _, err := SaveToneVote(v.Reverse()); err != nil {
		t.Fatal(err)
	}
	for range profileLimit {
		if _, err := SaveToneVote(v); err != nil {
			t.Fatal(err)
		}
	}
	p, err := ReadToneProfile()
	if err != nil || p.Count != profileLimit || p.Low.Higher != profileLimit || p.Low.Lower != 0 {
		t.Fatal(p, err)
	}
	if _, err := SaveToneVote(ToneVote{}); err == nil {
		t.Fatal("empty vote")
	}
	if _, err := SaveToneVote(ToneVote{0, 2}); err == nil {
		t.Fatal("invalid vote")
	}
}
