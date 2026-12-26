package practice

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResampleSpectrum(t *testing.T) {
	const rate = 44100
	data := make([]byte, 44+rate*8)
	copy(data, "RIFF....WAVEfmt \x10\x00\x00\x00\x03\x00\x02\x00........\x08\x00\x20\x00data")
	for i, v := range map[int]int{4: len(data) - 8, 24: rate, 28: rate * 8, 40: len(data) - 44} {
		binary.LittleEndian.PutUint32(data[i:], uint32(v))
	}
	for i := range rate {
		v := .5 * float32(math.Cos(2*math.Pi*10000*float64(i)/rate))
		binary.LittleEndian.PutUint32(data[44+i*8:], math.Float32bits(v))
		binary.LittleEndian.PutUint32(data[48+i*8:], math.Float32bits(-v))
	}
	path := filepath.Join(t.TempDir(), "stereo.wav")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	track, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	y := track.left
	if len(y) != Rate || len(track.right) != Rate {
		t.Fatal("length", len(y), len(track.right))
	}
	for i, v := range y {
		if v != -track.right[i] {
			t.Fatal("channel alignment", i)
		}
	}
	// Measure whole cycles away from the extended endpoints.
	y = y[4800:43200]
	amplitude := func(hz int) float64 {
		var re, im float64
		for i, v := range y {
			sn, cs := math.Sincos(2 * math.Pi * float64(i*hz) / Rate)
			re += cs * float64(v)
			im += sn * float64(v)
		}
		return 2 * math.Hypot(re, im) / float64(len(y))
	}
	if main, image := amplitude(10000), amplitude(13900); !(math.Abs(main-.5) < .0001 && image < main*.0001) {
		t.Fatal("10 kHz gain or upper image", main, image)
	}
}

func TestResampleEdges(t *testing.T) {
	src := make([]float32, 1471)
	for i := range src {
		src[i] = .25
	}
	y, err := resample44100(t.Context(), src)
	if err != nil || len(y) != 1601 || slices.Min(y) != .25 || slices.Max(y) != .25 {
		t.Fatal("length or DC", len(y), err)
	}
	for _, i := range []int{0, 735, 1470} {
		clear(src)
		src[i] = 1
		y, err = resample44100(t.Context(), src)
		if err != nil || slices.Index(y, slices.Max(y)) != i*160/147 {
			t.Fatal("shifted impulse", i, err)
		}
	}
	for i := range src {
		src[i] = 1
	}
	clear(src[:735])
	y, err = resample44100(t.Context(), src)
	if err != nil || slices.Max(y) != 1 || slices.Min(y) < -1 {
		t.Fatal("step overshoot", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if y, err = resample44100(ctx, src); y != nil || err != context.Canceled {
		t.Fatal("cancel", err)
	}
}
