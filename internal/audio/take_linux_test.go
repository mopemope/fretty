//go:build cgo

package audio

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/recording"
)

func TestNullTake(t *testing.T) {
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Free()
	defer ctx.Uninit()
	cfg := riffDevice(config.Audio{SampleRateHz: 48000, BlockFrames: 256}, new(malgo.DeviceID))
	for _, frames := range []int{333, 96000} {
		b := make([]byte, 44+frames*4)
		copy(b, "RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00\x80\xbb\x00\x00\x00\xee\x02\x00\x04\x00\x10\x00data")
		binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
		binary.LittleEndian.PutUint32(b[40:], uint32(len(b)-44))
		for i := 45; i < len(b); i += 4 {
			b[i] = 127
		}
		path := filepath.Join(t.TempDir(), "test.wav")
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		p, err := recording.OpenPlayer(path)
		if err != nil {
			t.Fatal(err)
		}
		err = runTake(ctx.Context, cfg, p, func() error {
			deadline := time.Now().Add(2 * time.Second)
			for !p.Start() {
				if time.Now().After(deadline) {
					t.Fatal("start")
				}
				time.Sleep(time.Millisecond)
			}
			if frames == 333 {
				for !p.Finished() {
					if time.Now().After(deadline) {
						t.Fatal("end")
					}
					time.Sleep(time.Millisecond)
				}
			} else {
				time.Sleep(45 * time.Millisecond)
				p.Stop()
				if p.Finished() {
					t.Fatal("early end")
				}
			}
			return nil
		})
		if closeErr := p.Close(); err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
		var out [8]byte
		p.Render(out[:])
		if out != [8]byte{} || p.Start() {
			t.Fatal("stale output")
		}
	}
}
