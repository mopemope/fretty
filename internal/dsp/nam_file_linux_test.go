package dsp

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLoadNAMRejectsFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe.nam")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}

	// No writer: opening the FIFO for a blocking read would hang the loader.
	done := make(chan error, 1)
	go func() {
		_, err := LoadNAM(path)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "通常ファイル") {
			t.Fatalf("expected a regular-file error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("LoadNAM blocked waiting for a FIFO writer")
	}
}
