package dsp

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func BenchmarkNAM(b *testing.B) {
	for _, n := range []int{64, 128, 256, 512} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			data, err := os.ReadFile("../nam/testdata/synthetic.nam")
			if err != nil {
				b.Fatal(err)
			}
			m, err := NewNAM(data)
			if err != nil {
				b.Fatal(err)
			}
			in := tone(n)
			out := make([]float32, len(in))
			m.SetMuted(false)
			b.ReportAllocs()
			for b.Loop() {
				if !m.Process(out, in) {
					b.Fatal("model fault")
				}
			}
		})
	}
}

func TestNAMGainOrder(t *testing.T) {
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	load := func() *Mono {
		m, err := NewNAM(data)
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		return m
	}
	m, ref := load(), load()
	m.SetGains(-20, 6)
	in := tone(257)
	got, want := make([]float32, len(in)), make([]float32, len(in))
	if !m.Process(got, in) {
		t.Fatal("gain fault")
	}
	for i := range in {
		in[i] *= .1
	}
	if !ref.Process(want, in) {
		t.Fatal("reference fault")
	}
	for i, x := range got {
		if x != want[i]*float32(1.9952623149688795) {
			t.Fatalf("gain order at %d: %g vs %g before output gain", i, x, want[i])
		}
	}
}

func sizeFixtures() (string, string) {
	const head = `{"version":"0.5.4","sample_rate":48000,"architecture":`
	const linear = head + `"Linear","config":{"receptive_field":1,"bias":false},"weights":[`
	const small = linear + `1]}`
	const data = head + `"SlimmableContainer","metadata":{"input_level_dbu":0},"config":{"submodels":[{"max_value":0.5,"model":` + small + `},{"max_value":1,"model":` + linear + `2]}}]}}`
	return small, data
}

func TestSizes(t *testing.T) {
	small, data := sizeFixtures()
	if _, err := NewSizedNAM([]byte(small), "smallest"); err == nil {
		t.Fatal("fixed size")
	}
	for size, gain := range map[string]float32{"default": 2, "full": 2, "smallest": 1} {
		m, err := NewSizedNAM([]byte(data), size)
		if err != nil {
			t.Fatal(err)
		}
		if m.info.InputLevelDBu == nil || *m.info.InputLevelDBu != 0 || m.info.OutputLevelDBu != nil {
			t.Fatal(m.info)
		}
		m.SetMuted(false)
		for _, n := range []int{1, 17, 64, 128, 256, 512, 3} {
			x := tone(n)
			y := make([]float32, n)
			if !m.Process(y, x) {
				t.Fatal(size)
			}
			for i, v := range x {
				if y[i] != gain*v {
					t.Fatal(size, i)
				}
			}
		}
	}
}

func TestRigBuilder(t *testing.T) {
	_, data := sizeFixtures()
	path := filepath.Join(t.TempDir(), "size.nam")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(data)
	r := Rig{Blocks: []Block{
		{ID: "a", Kind: "nam", File: path, Size: "smallest", Mix: 1},
		{ID: "b", Kind: "nam", File: path, Size: "full", Mix: 1},
	}}
	_, hash, err := r.ReadBlockAsset(0)
	if err != nil {
		t.Fatal(err)
	}
	r.Blocks[0].SHA256 = hash
	var b RigBuilder

	for range 2 {
		old := b.files[hash]
		m, err := b.Prepare(r)
		if err != nil {
			t.Fatal(err)
		}
		if old != nil && b.files[hash] != old {
			t.Fatal("reparsed unchanged NAM")
		}
		if len(b.files) != 1 || m.chain.stages[0].model == m.chain.stages[1].model {
			t.Fatal("expected one parse and distinct models")
		}
		m.SetMuted(false)
		out := []float32{.25}
		if !m.Process(out, out) || out[0] != .5 {
			t.Fatal(out)
		}
	}
	write(data + " ")
	if _, err := b.Prepare(r); err == nil || !strings.Contains(err.Error(), "SHA256 mismatch") {
		t.Fatal("cached model bypassed pin", err)
	}
}
