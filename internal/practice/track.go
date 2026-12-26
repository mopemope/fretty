// Package practice prepares local backing tracks for a single audio consumer.
package practice

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"syscall"

	"github.com/mopemope/fretty/internal/dsp"
)

const (
	Rate       = 48000
	maxSeconds = 600
	maxBytes   = Rate*8*maxSeconds + 1<<20
	MinLoop    = Rate / 4
)

type Track struct {
	Name, Hash  string
	left, right []float32
	cache       passCache
	pitch       pitchCache
}

// A ten-minute track fits in int32, but a ratio numerator may not.
func scale(n, mul, div int) int { return int(int64(n) * int64(mul) / int64(div)) }

func (t *Track) Len() int { return len(t.left) }

// Bound peak memory when a large decode is canceled and another is
// requested before the first worker has returned.
var decoding = make(chan struct{}, 1)

// Open reads only an explicitly chosen local regular file. Never open a
// device, follow a final symlink or trust a file size from the WAV header.
func Open(ctx context.Context, path string) (*Track, error) {
	select {
	case decoding <- struct{}{}:
		defer func() { <-decoding }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 44 || info.Size() > maxBytes {
		return nil, errors.New("Expected a regular WAV up to 10 min")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, errors.New("Cannot open WAV")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(st, info) || st.Size() != info.Size() {
		return nil, errors.New("WAV changed during open")
	}
	digest := sha256.New()
	reader := bufio.NewReaderSize(wavReader{ctx, f}, 64<<10)
	planes, rate, err := dsp.DecodeBackingReader(io.TeeReader(reader, digest), int(st.Size()), maxSeconds)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if end, err := f.Stat(); err != nil || end.Size() != st.Size() || !end.ModTime().Equal(st.ModTime()) {
		return nil, errors.New("WAV changed during read")
	}
	hash := fmt.Sprintf("%x", digest.Sum(nil))
	if len(planes[0]) < rate/4 {
		return nil, errors.New("WAV shorter than 250 ms")
	}
	for c, src := range planes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Float recordings may exceed full scale. Bound before interpolation.
		for i, x := range src {
			src[i] = max(-1, min(1, x))
		}
		if rate != Rate {
			dst := make([]float32, int((int64(len(src))*160+73)/147))
			for i := range dst {
				j := scale(i, 147, 160)
				frac := float32(i%160*147%160) / 160
				dst[i] = src[j] + frac*(src[min(j+1, len(src)-1)]-src[j])
			}
			planes[c] = dst
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Track{Name: filepath.Base(path), Hash: hash, left: planes[0], right: planes[len(planes)-1]}, nil
}

type wavReader struct {
	ctx  context.Context
	file *os.File
}

func (r wavReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.file.Read(p)
}

type Settings struct {
	Transpose                int    `json:"transpose,omitzero"`
	FollowDelay              bool   `json:"follow_delay,omitzero"`
	Target                   int    `json:"target,omitzero"`
	Meter                    string `json:"meter,omitempty"`
	A, B                     int    // 48 kHz source frames, exclusive B
	Loop, CountIn            bool
	Speed, Step, BPM, Volume int
}

func Default(frames, bpm int) Settings {
	return Settings{B: frames, Speed: 100, BPM: bpm, Volume: -18}
}

func (s Settings) Goal() int {
	if s.Target == 0 {
		return 100
	}
	return s.Target
}

func (s Settings) Valid(frames int) bool {
	return dsp.MeterBeats(s.Meter) > 0 &&
		(s.Target == 0 || s.Target > s.Speed && s.Target <= 100 && s.Target%5 == 0) &&
		frames <= maxSeconds*Rate && s.A >= 0 && s.B <= frames && s.B >= MinLoop && s.A <= s.B-MinLoop &&
		(s.Transpose == 0 || s.CanTranspose() && s.Transpose >= -MaxShift && s.Transpose <= MaxShift) &&
		s.Speed >= 50 && s.Speed <= 125 && s.Speed%5 == 0 && (s.Step == 0 || s.Loop && s.Speed < 100 && (s.Step == 5 || s.Step == 10)) &&
		s.BPM >= dsp.MinBPM && s.BPM <= dsp.MaxBPM && s.Volume >= -60 && s.Volume <= 0
}

// Schedule 20 ms synthesis hops with a 10 ms overlap. At each hop
// search near the absolute source time, so alignment errors do not
// accumulate. Both channels always use the same offset.
const hop = 960
const overlap = 480

type pass struct {
	start, end, speed, length int
	offsets                   []int
}

func (t *Track) schedule(ctx context.Context, a, b, speed int) (pass, error) {
	n := int((int64(b-a)*100 + int64(speed/2)) / int64(speed))
	return t.stretch(ctx, a, b, speed, n)
}

// A zero speed selects an exact duration ratio for pitch preparation.
// Normal playback retains its integer percentage even when n is rounded.
func (t *Track) stretch(ctx context.Context, a, b, speed, n int) (pass, error) {
	p := pass{start: a, end: b, speed: speed, length: n}
	if speed == 100 {
		return p, nil
	}
	p.offsets = make([]int, (n+hop-1)/hop)
	p.offsets[0] = a
	mul, div := speed, 100
	if speed == 0 {
		mul, div = b-a, n
	}
	for i := 1; i < len(p.offsets); i++ {
		if err := ctx.Err(); err != nil {
			return pass{}, err
		}
		at := a + scale(i*hop, mul, div)
		last := b - hop - overlap
		if i == len(p.offsets)-1 {
			last = b - max(overlap, n-i*hop)
		}
		p.offsets[i] = t.align(p.offsets[i-1]+hop, at, max(a, min(last, at-overlap)), min(last, at+overlap))
	}
	return p, nil
}

// WSOLA. Compare a decimated overlap, then refine the best coarse
// displacement at single-frame resolution. Prefer nominal time on ties.
func (t *Track) align(prev, at, lo, hi int) int {
	best := max(lo, min(hi, at))
	score := math.Inf(-1)
	search := func(from, to, step int) {
		for k := from; k <= to; k += step {
			var dot, norm float64
			for i := 0; i < overlap; i += 12 {
				l, r := float64(t.left[k+i]), float64(t.right[k+i])
				dot += l*float64(t.left[prev+i]) + r*float64(t.right[prev+i])
				norm += l*l + r*r
			}
			v := dot / math.Sqrt(norm+1e-16)
			if v > score || v == score && math.Abs(float64(k-at)) < math.Abs(float64(best-at)) {
				best, score = k, v
			}
		}
	}
	search(lo, hi, 8)
	search(max(lo, best-7), min(hi, best+7), 1)
	return best
}
