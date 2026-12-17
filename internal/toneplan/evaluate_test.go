package toneplan

import (
	"encoding/json/v2"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/riff"
)

func TestMeasurement(t *testing.T) {
	ms := []Measurement{
		measure([]float32{2, 0}, []float32{-.5, 0}),
		measure([]float32{.75}, []float32{0}),
		measure([]float32{0}, []float32{0}),
		measure([]float32{float32(math.Inf(1))}, []float32{float32(math.NaN())}),
	}
	match(ms)
	if _, err := json.Marshal(ms); err != nil {
		t.Fatal(err)
	}
	if !ms[0].Opposed || ms[0].Left.Clips != 1 || ms[0].Right.Clips != 0 || ms[0].Left.Peak != 2 || math.Abs(ms[0].Left.RMS-math.Sqrt2) > 1e-10 || !ms[1].Right.Silent {
		t.Fatal(ms)
	}
	if ms[2].Code != "silent" || ms[3].Code != "non_finite" || ms[2].Trim != nil || ms[3].Trim != nil {
		t.Fatal(ms)
	}
	for _, m := range ms[:2] {
		scale := math.Pow(10, *m.Trim/20)
		if scale > 1 || m.Left.Peak*scale > .890001 || math.Abs(m.level()*scale-ms[0].level()*.445) > 1e-8 {
			t.Fatal(m)
		}
	}
}
func TestEvaluate(t *testing.T) {
	_, c, s := fixture(t)
	b := s
	b.Bass = -2
	r := Evaluate(c, []PlanSpec{s, b, s}, false)
	if len(riff.Dry()) != 4*48000 || r.Code != "ok" || len(r.Measurements) != 3 {
		t.Fatal(r)
	}
	a := r.Measurements
	if a[0].Left.RMS == 0 || a[0].Left != a[2].Left || a[0].Left == a[1].Left || a[0].Left != a[0].Right {
		t.Fatal(a)
	}
}
func TestQueue(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", base)
	dir := filepath.Join(base, "fretty-tone")
	var id string
	for range maxBatches {
		var err error
		id, err = store([]PlanSpec{{Version: 1}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store(nil); err == nil {
		t.Fatal("full")
	}
	path := filepath.Join(dir, id+".plan")
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if batches, err := Batches(); err != nil || len(batches) != maxBatches-1 {
		t.Fatal(batches, err)
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Batches(); err == nil {
		t.Fatal("public")
	}
}

func TestCalibration(t *testing.T) {
	dir, c, _ := fixture(t)
	path := c.Entries[0].Path
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append([]byte(`{"metadata":{"input_level_dbu":2},`), data[1:]...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	c, err = library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := Search(c, Query{}).Assets[0].Ref
	a.Role = "amp_cab"
	s := PlanSpec{Version: 1, Amp: a}
	base := config.Preset{InputDB: -7, OutputDB: -4, Rig: &dsp.Rig{FullScale: new(3.0), Blocks: []dsp.Block{{Kind: "nam", Calibrate: true}}}}
	q, err := Resolve(c, s, base)
	if err != nil || !q.Rig.Blocks[0].Calibrate || q.Rig.FullScale != base.Rig.FullScale || q.InputDB != -7 || q.OutputDB != -4 {
		t.Fatal(err, q)
	}
	base.Rig.Blocks[0].SendCalibrated = true
	if _, err := Resolve(c, s, base); err != Unsupported {
		t.Fatal(err)
	}
}
