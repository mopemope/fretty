package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"math"

	"github.com/mopemope/fretty/internal/recording"
)

// SavePractice runs on a UI worker. Reuse the live writer's private
// destination, asset exclusions, PCM16 conversion and atomic publication.
func (r *recorder) SavePractice(ctx context.Context, a [2][]float32, extra ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(a[0]) == 0 || len(a[0]) != len(a[1]) || len(a[0]) > recording.MaxDIFrames {
		return "", errors.New("Invalid practice take")
	}
	w, err := r.open(extra...)
	if err != nil {
		return "", err
	}
	var buf [512 * 8]byte
	for i := 0; i < len(a[0]); i += 512 {
		if err = ctx.Err(); err != nil {
			break
		}
		n := min(512, len(a[0])-i)
		for j := range n {
			binary.NativeEndian.PutUint32(buf[8*j:], math.Float32bits(a[0][i+j]))
			binary.NativeEndian.PutUint32(buf[8*j+4:], math.Float32bits(a[1][i+j]))
		}
		if err = w.WriteBlock(buf[:8*n]); err != nil {
			break
		}
	}
	return w.Finish(err, nil, ctx.Err)
}
