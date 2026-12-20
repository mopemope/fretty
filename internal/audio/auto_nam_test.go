package audio

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestAutoNAMTransition(t *testing.T) {
	path := t.TempDir() + "/test.nam"
	data := strings.Replace(doubleGainModel, "{", `{"metadata":{"input_level_dbu":15},`, 1)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	spec := dsp.Rig{Blocks: []dsp.Block{{Kind: "nam", File: path, ID: "amp", Mix: 1}}}
	m := prepared(t, spec)
	r, _ := newRoute(1, 0, 256, m)
	if got := r.configureAutoNAM(new(11.)); got != -4 {
		t.Fatal(got)
	}
	r.configureRoom(8)
	m.SetMuted(false)
	r.data(make([]byte, 2048), pcm(make([]float32, 256)...), 256)
	next, err := spec.Prepare2x()
	if err != nil {
		t.Fatal(err)
	}
	probe, _ := newRoute(1, 0, 256, next)
	probe.configureAutoNAM(r.autoNAMDBu)
	if next.Correction(0).Input != -4 {
		t.Fatal("probe settings")
	}
	target := prepared(t, spec)
	if r.candidate(target).next.Correction(0).Input != -4 {
		t.Fatal("switch lost calibration")
	}
	in := make([]byte, 1024)
	copy(in, pcm(.25))
	r.data(make([]byte, 2048), in, 256)
	peaks := m.TakePeaks()
	if peaks.Input != .25 || math.Abs(float64(peaks.Output)-.5*.92*math.Pow(10, -4./20)) > 1e-7 {
		t.Fatal(peaks)
	}
}
