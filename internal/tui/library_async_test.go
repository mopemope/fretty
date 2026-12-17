package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLibraryAsyncRetry(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "blocked")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", file)
	p := openOfflineLibrary(t, dir)
	p.Init()
	sendLibrary(&p, 'g')
	b := p.browser
	if b.prompt != "" {
		t.Fatal("save blocked key")
	}
	deadline := time.Now().Add(3 * time.Second)
	for b.prompt != "SelectionSaveError" {
		if time.Now().After(deadline) {
			t.Fatal("no error")
		}
		p.Update(meterTick{})
		time.Sleep(time.Millisecond)
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	sendLibrary(&p, 'r')
	if err := b.session.SaveSelection(); err != nil || b.prompt != "" {
		t.Fatal(err, b.prompt)
	}
	if !openOfflineLibrary(t, dir).browser.view().FavoritesOnly {
		t.Fatal("retry did not save")
	}
}
