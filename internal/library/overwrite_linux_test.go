package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOverwriteRig(t *testing.T) {
	dir, p := fixture(t)
	original, err := SaveAmpRig(dir, "amp.json", p, false)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for i := range 2 {
		q := Clone(original)
		q.InputDB = i + 1
		go func() { _, err := SaveAmpRig("", "", q, true); results <- err }()
	}
	if a, b := <-results, <-results; (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(original.RigPath, link); err != nil {
		t.Fatal(err)
	}
	original.RigPath = link
	if _, err = SaveAmpRig("", "", original, true); err == nil {
		t.Fatal("replaced symlink")
	}
	if _, err = os.Readlink(link); err != nil {
		t.Fatal(err)
	}
	if _, err = SaveAmpRig(dir, "amp.json", original, false); err == nil {
		t.Fatal("save as overwrote")
	}
}
