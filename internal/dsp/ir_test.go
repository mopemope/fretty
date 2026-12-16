package dsp

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"testing"
)

func TestFIR(t *testing.T) {
	for _, h := range [][]float32{{1}, {0, 1}, {.5, -.25, .125}} {
		f := newFIR(h)
		x := []float32{1, 0, 0, 0, 0}
		f.process(x[:1])
		f.process(x[1:3])
		f.process(x[3:])
		if !slices.Equal(x[:len(h)], h) || x[3] != 0 || x[4] != 0 {
			t.Fatal(x)
		}
	}
}
func TestWave(t *testing.T) {
	for _, width := range []int{2, 3, 4} {
		w := make([]byte, 44+width+width%2)
		copy(w, "RIFF")
		copy(w[8:], "WAVEfmt ")
		copy(w[36:], "data")
		le := binary.LittleEndian
		le.PutUint32(w[4:], uint32(len(w)-8))
		w[16] = 16
		w[20] = 1
		w[22] = 1
		le.PutUint32(w[24:], 48000)
		le.PutUint32(w[28:], 48000*uint32(width))
		w[32] = byte(width)
		w[34] = byte(width * 8)
		w[40] = byte(width)
		w[43+width] = 128
		if width == 4 {
			w[20] = 3
			le.PutUint32(w[44:], math.Float32bits(-1))
		}
		x, err := decodeIR(w)
		if err != nil || len(x) != 1 || len(x[0]) != 1 || x[0][0] != -1 {
			t.Fatal(width, x, err)
		}
		for _, i := range []int{4, 16, 20, 22, 24, 28, 32, 34, 40} {
			w[i]++
			if _, err := decodeIR(w); err == nil {
				t.Fatal(i)
			}
			w[i]--
		}
		if width == 4 {
			le.PutUint32(w[44:], 0x7fc00000)
			if _, err := decodeIR(w); err == nil {
				t.Fatal("NaN")
			}
			w = append(w, make([]byte, 4096*4)...)
			le.PutUint32(w[4:], uint32(len(w)-8))
			le.PutUint32(w[40:], uint32(len(w)-44))
			if _, err := decodeIR(w); err == nil {
				t.Fatal("long")
			}
		}
	}
}
func BenchmarkIR(b *testing.B) {
	for _, n := range []int{64, 128, 256, 512} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			f := newFIR(tone(4096))
			x := make([]float32, n)
			b.ReportAllocs()
			for b.Loop() {
				f.process(x)
			}
		})
	}
}

func TestStereoWave(t *testing.T) {
	le := binary.LittleEndian
	for _, width := range []int{2, 3, 4} {
		stride := 2 * width
		w := make([]byte, 44+stride*maxTaps)
		copy(w, "RIFF")
		copy(w[8:], "WAVEfmt ")
		copy(w[36:], "data")
		w[16], w[20], w[22], w[32], w[34] = 16, 1, 2, byte(stride), byte(width*8)
		le.PutUint32(w[24:], 48000)
		le.PutUint32(w[28:], 48000*uint32(stride))
		lengths := func(w []byte) {
			le.PutUint32(w[4:], uint32(len(w)-8))
			le.PutUint32(w[40:], uint32(len(w)-44))
		}
		lengths(w)
		w[44+width-1], w[len(w)-1] = 64, 128
		if width == 4 {
			w[20] = 3
			le.PutUint32(w[44:], math.Float32bits(.5))
			le.PutUint32(w[len(w)-4:], math.Float32bits(-1))
		}
		x, err := decodeIR(w)
		if err != nil || len(x) != 2 || len(x[0]) != maxTaps || len(x[1]) != maxTaps || x[0][0] != .5 || x[1][0] != 0 || x[0][maxTaps-1] != 0 || x[1][maxTaps-1] != -1 {
			t.Fatal(width, err)
		}
		for _, invalid := range [][]byte{w[:len(w)-2], append(w, make([]byte, stride)...)} {
			lengths(invalid)
			if _, err := decodeIR(invalid); err == nil {
				t.Fatal(width, len(invalid))
			}
		}
		if width == 4 {
			lengths(w)
			le.PutUint32(w[len(w)-4:], math.Float32bits(float32(math.Inf(1))))
			if _, err := decodeIR(w); err == nil {
				t.Fatal("non-finite right")
			}
		}
	}
}
