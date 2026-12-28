package dsp

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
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

// Compare against direct convolution independent of the mirrored ring.
// Exercise wraps after partial blocks and the entire tail after silence.
func TestFIRHistoryWrap(t *testing.T) {
	for _, n := range []int{4, 5, 7, 15, 16, 17, 31, 33, 127, 129, 257, 383} {
		taps := make([]float32, n)
		for i := range taps {
			taps[i] = float32(math.Cos(.19*float64(i)) * .02)
		}
		src := make([]float32, 5*n+256)
		for i := range len(src) - n {
			src[i] = float32(math.Sin(.01 * float64(i*i+1)))
		}
		f := newFIR(taps)
		f.process([]float32{1, 2, 3})
		f.reset()
		got := slices.Clone(src)
		sizes := [...]int{128, 1, 64, 7, 16, 3}
		for i, j := 0, 0; i < len(got); j++ {
			end := min(len(got), i+sizes[j%len(sizes)])
			f.process(got[i:end])
			i = end
		}
		for i, v := range got {
			var sum float64
			for j, tap := range taps[:min(i+1, n)] {
				sum += float64(tap) * float64(src[i-j])
			}
			if math.Float32bits(v) != math.Float32bits(float32(sum)) {
				t.Fatalf("taps %d sample %d: got %g want %g", n, i, v, float32(sum))
			}
		}
	}
}

// Single-sample calls exercise the scalar path. Grouping must preserve
// every product and the addition order, even across ring and FFT hops.
func TestFIRGrouped(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 15, 16, 17, 47, 48, 49, 127, 128, 129, 256, 511, 513, 4096} {
		taps := make([]float32, n)
		for i := range taps {
			taps[i] = float32(.01 * math.Cos(.19*float64(i)))
		}
		src := make([]float32, 4096+n)
		for i := range 4096 {
			src[i] = float32(math.Sin(.00023 * float64(i*i)))
		}
		for _, build := range []func([]float32) *fir{newFIR, newPartitioned} {
			ref, f := build(taps), build(taps)
			want, got := slices.Clone(src), slices.Clone(src)
			for i := range want {
				ref.process(want[i : i+1])
			}
			sizes := [...]int{1, 17, 64, 3, 128, 2, 256, 511, 512}
			for i, j := 0, 0; i < len(got); j++ {
				end := min(i+sizes[j%len(sizes)], len(got))
				f.process(got[i:end])
				i = end
			}
			for i, v := range got {
				if !finite(v) || math.Float32bits(v) != math.Float32bits(want[i]) {
					t.Fatalf("taps=%d partitioned=%t sample=%d got %g want %g", n, f.tail != nil, i, v, want[i])
				}
			}
		}
	}
}

// The decimator resumes each sum after inserting the even phase.
// Check the float64 accumulators before conversion to the output format.
func TestFIRPartialSums(t *testing.T) {
	taps := make([]float32, namDelay/2)
	for i := range taps {
		taps[i] = float32(.31 * math.Sin(float64(i+1)))
	}
	for _, limit := range []int{1, 4, 16} {
		if limit == 16 && dot16 == nil {
			continue
		}
		n := firGroup(limit)
		if n != limit {
			t.Fatalf("expected group %d, got %d", limit, n)
		}
		h := make([]float32, len(taps)+n-1)
		for i := range h {
			h[i] = float32(math.Cos(float64(3 * i)))
		}
		var sums firSums
		for i := range n {
			sums[i] = float64(i+1) + 1e-10
		}
		want := sums
		for i := range n {
			for j, tap := range taps {
				want[i] += float64(tap) * float64(h[i+j])
			}
		}
		sums.add(n, taps, h)
		if sums != want {
			t.Fatalf("group %d: got %v want %v", n, sums, want)
		}
	}
}

func monoWave(width, frames int) []byte {
	size := width * frames
	w := make([]byte, 44+size+size%2)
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
	le.PutUint32(w[40:], uint32(size))
	if width == 4 {
		w[20] = 3
	}
	return w
}

func TestWaveMaxImpulse(t *testing.T) {
	const n = 4096
	w := monoWave(4, n)
	want := make([]float32, n+17)
	want[0], want[n/2], want[n-1] = .5, -.25, .125
	for i, v := range want[:n] {
		binary.LittleEndian.PutUint32(w[44+4*i:], math.Float32bits(v))
	}
	planes, err := decodeIR(w)
	if err != nil || len(planes) != 1 || len(planes[0]) != n {
		t.Fatalf("expected %d mono taps, decode error %v", n, err)
	}
	x := make([]float32, len(want))
	x[0] = 1
	newFIR(planes[0]).process(x)
	// A unit impulse reproduces these binary fractions exactly, then silence.
	for i, v := range x {
		if v != want[i] {
			t.Fatalf("sample %d: got %g, want %g", i, v, want[i])
		}
	}
}

func TestWaveChunks(t *testing.T) {
	w := monoWave(3, 1)
	for name, invalid := range map[string][]byte{
		"missing pad":    slices.Clone(w[:len(w)-1]),
		"duplicate fmt":  slices.Concat(w[:36], w[12:]),
		"duplicate data": slices.Concat(w, w[36:]),
	} {
		// Keep the RIFF size valid so only the chunk layout is malformed.
		binary.LittleEndian.PutUint32(invalid[4:], uint32(len(invalid)-8))
		if _, err := decodeIR(invalid); err == nil {
			t.Error(name)
		}
	}
}

func TestWave(t *testing.T) {
	le := binary.LittleEndian
	for _, width := range []int{2, 3, 4} {
		w := monoWave(width, 1)
		w[43+width] = 128
		if width == 4 {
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
			for _, v := range []float64{math.NaN(), math.Inf(-1)} {
				le.PutUint32(w[44:], math.Float32bits(float32(v)))
				if _, err := decodeIR(w); err == nil {
					t.Fatal(v)
				}
			}
			w = monoWave(4, 4097)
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

func TestDryExtensible(t *testing.T) {
	// Two signed PCM24 samples (-1 and 0.5) with a mono extensible header.
	w := make([]byte, 74)
	copy(w, "RIFF")
	copy(w[8:], "WAVEfmt ")
	copy(w[60:], "data")
	for i, v := range map[int]int{4: 66, 16: 40, 24: 48000, 28: 144000, 40: 4, 44: 1, 64: 6} {
		binary.LittleEndian.PutUint32(w[i:], uint32(v))
	}
	for i, v := range map[int]int{20: 65534, 22: 1, 32: 3, 34: 24, 36: 22, 38: 24} {
		binary.LittleEndian.PutUint16(w[i:], uint16(v))
	}
	copy(w[48:], []byte{0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113})
	w[70], w[73] = 128, 64
	x, err := decodeSamples(w, 2, true)
	if err != nil || !slices.Equal(x[0], []float32{-1, .5}) {
		t.Fatal(x, err)
	}
	if _, err := decodeIR(w); err == nil {
		t.Fatal("changed IR acceptance")
	}
	if _, err := decodeSamples(w, 1, true); err == nil {
		t.Fatal("ignored dry length")
	}
	w[59]++
	if _, err := decodeSamples(w, 2, true); err == nil {
		t.Fatal("unknown subtype")
	}
}

func TestPracticeWaveFormats(t *testing.T) {
	for _, width := range []int{2, 3, 4} {
		w := monoWave(width, 7)
		binary.LittleEndian.PutUint32(w[24:], 44100)
		binary.LittleEndian.PutUint32(w[28:], 44100*uint32(width))
		if _, err := decodeWave(w, 7); err == nil {
			t.Fatal("CD rate IR accepted")
		}
		if _, err := decodeSamples(w, 7, true); err == nil {
			t.Fatal("CD rate DI accepted")
		}
		planes, rate, err := DecodeBacking(w, 1)
		if err != nil || rate != 44100 || len(planes) != 1 || len(planes[0]) != 7 {
			t.Fatal(width, rate, err)
		}
	}
	bad := monoWave(4, 1)
	binary.LittleEndian.PutUint32(bad[44:], math.Float32bits(float32(math.NaN())))
	for _, data := range [][]byte{bad, monoWave(2, 48001), nil, monoWave(2, 4)[:45]} {
		if _, _, err := DecodeBacking(data, 1); err == nil {
			t.Fatal("invalid WAV accepted")
		}
	}
}

func TestReadReference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "target.wav")
	check := func(w []byte, ok bool) {
		t.Helper()
		if err := os.WriteFile(path, w, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadReference(path); (err == nil) != ok {
			t.Fatal(len(w), err)
		}
	}
	for _, width := range []int{2, 3, 4} {
		check(monoWave(width, 12001), true)
	}
	check(monoWave(2, 12000), true)
	check(monoWave(2, 11999), false)
	check(monoWave(2, 30*48000), true)
	check(monoWave(2, 30*48000+1), false)
	w := monoWave(4, 12000)
	check(w[:len(w)-1], false)
	binary.LittleEndian.PutUint32(w[44:], math.Float32bits(float32(math.NaN())))
	check(w, false)
	w = monoWave(2, 12000)
	binary.LittleEndian.PutUint32(w[24:], 44100)
	binary.LittleEndian.PutUint32(w[28:], 88200)
	check(w, false)
}

func TestPracticeStreamingWAV(t *testing.T) {
	w := monoWave(3, 16385)
	w[44+3*16384+2] = 64
	r := bytes.NewReader(w)
	samples, _, err := DecodeBackingReader(r, len(w), 1)
	if err != nil || samples[0][16384] != .5 || r.Len() != 0 {
		t.Fatal("last sample or padding", err)
	}
	for _, n := range []int{7, 15, 37, 44 + 8192*3 + 20, len(w) - 1} {
		if _, _, err := DecodeBackingReader(bytes.NewReader(w[:n]), len(w), 1); err == nil {
			t.Fatal("truncation", n)
		}
	}
	for _, tail := range []string{"data\x00\x00\x00\x00", "fmt \x00\x00\x00\x00", "JUNK\xff\xff\xff\xff"} {
		bad := append(w, tail...)
		binary.LittleEndian.PutUint32(bad[4:], uint32(len(bad)-8))
		if _, _, err := DecodeBacking(bad, 1); err == nil {
			t.Fatal("accepted invalid tail", tail)
		}
	}
}

func TestWaveSampleRate(t *testing.T) {
	v := monoWave(2, 1)
	v = slices.Concat(v[:12], []byte("JUNK\x01\x00\x00\x00ab"), v[12:])
	binary.LittleEndian.PutUint32(v[4:], uint32(len(v)-8))
	if got := WaveSampleRate(v); got != 48000 {
		t.Fatal(got)
	}
	binary.LittleEndian.PutUint32(v[34:], 44100)
	if got := WaveSampleRate(v); got != 44100 {
		t.Fatal(got)
	}
	binary.LittleEndian.PutUint32(v[16:], 0xffffffff)
	if got := WaveSampleRate(v); got != 0 {
		t.Fatal(got)
	}
}
