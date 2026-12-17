package dsp

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadBlockAsset(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "models")
	r := Rig{Blocks: []Block{{ID: "amp", Kind: "nam", File: filepath.Join(parent, "amp.nam")}}}
	if err := os.WriteFile(parent, nil, 0600); err != nil {
		t.Fatal(err)
	}
	_, _, err := r.ReadBlockAsset(0)
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || !strings.HasPrefix(err.Error(), "Stage 1 NAM Load failed") || pathErr.Path != r.Blocks[0].File {
		t.Errorf("unexpected path error: %v", err)
	}
	for _, i := range []int{-1, len(r.Blocks)} {
		if _, _, err := r.ReadBlockAsset(i); err == nil {
			t.Errorf("accepted index %d", i)
		}
	}
}
