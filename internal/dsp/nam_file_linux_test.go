package dsp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLoadNAMRejectsFIFO(t *testing.T) {
	const fifoEnv = "FRETTY_TEST_NAM_FIFO"
	if path := os.Getenv(fifoEnv); path != "" {
		m, err := LoadNAM(path)
		if m != nil || err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("expected a regular-file error, got model=%v err=%v", m, err)
		}
		return
	}

	path := filepath.Join(t.TempDir(), "pipe.nam")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}

	// A blocked FIFO open cannot be canceled in a goroutine. Run the probe
	// in a child and wait for it to exit even when the deadline kills it.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), fifoEnv+"="+path)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatal("LoadNAM blocked waiting for a FIFO writer")
	}
	if err != nil {
		t.Fatalf("FIFO probe failed: %v\n%s", err, out)
	}
}
