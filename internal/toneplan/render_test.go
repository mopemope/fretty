package toneplan

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/riff"
)

func TestMixerMonoCheck(t *testing.T) {
	// Two otherwise identical cabinets, with the second inverted and 1 ms late.
	cab := func(side string, offset int, gain int16) dsp.Block {
		data := make([]byte, 44+64*2)
		copy(data, "RIFF")
		copy(data[8:], "WAVEfmt ")
		copy(data[36:], "data")
		for i, v := range map[int]int{4: len(data) - 8, 16: 16, 24: 48000, 28: 96000, 40: 128} {
			binary.LittleEndian.PutUint32(data[i:], uint32(v))
		}
		for i, v := range map[int]int{20: 1, 22: 1, 32: 2, 34: 16, 44 + offset*2: int(gain)} {
			binary.LittleEndian.PutUint16(data[i:], uint16(v))
		}
		path := filepath.Join(t.TempDir(), side+".wav")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return dsp.Block{ID: side, Branch: side, Kind: "ir", File: path, Mix: 1}
	}
	mix := dsp.DefaultMixer()
	p := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{cab("left", 0, 16384), cab("right", 48, -16384)}}}
	dry := riff.Extended()
	rows, err := CheckMixer(t.Context(), p, mix, true, dry, nil, 120)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		if r.LUFS == nil || r.Correlation == nil || r.MonoDB() == nil || r.Left.Clips+r.Right.Clips != 0 {
			t.Fatal(i, r)
		}
	}
	if rows[1].Added != [2]int{48, 0} || *rows[1].Correlation != -1 || !math.IsInf(*rows[1].MonoDB(), -1) || *rows[3].Correlation != 1 || math.Abs(*rows[3].MonoDB()) > 1e-9 || !rows[3].Mix.Right.Invert || rows[3].Mix.Left.Invert {
		t.Fatal(rows)
	}
	if p.Rig.Mixer != nil || mix != dsp.DefaultMixer() {
		t.Fatal("draft changed")
	}
	// Loud bass hides a much deeper null around 2 kHz at a 12-frame lag.
	p.Rig.Blocks[1] = cab("right", 12, 16384)
	two := make([]float32, 48000)
	for i := range two {
		phase := 2 * math.Pi * float64(i) / 48000
		two[i] = float32((.25*math.Sin(100*phase) + .04*math.Sin(2000*phase)) * float64(min(i, len(two)-1-i, 480)) / 480)
	}
	rows, err = CheckMixer(t.Context(), p, mix, true, two, nil, 120)
	if err != nil {
		t.Fatal(err)
	}
	loss, aligned := rows[0].MonoBands, rows[1].MonoBands
	k := loss.Deepest()
	if k != 3 || *loss[k].DB > -40 || *rows[0].MonoDB() < -.2 || aligned[k].DB == nil || math.Abs(*aligned[k].DB) > 1e-8 || rows[1].Added != [2]int{12, 0} {
		t.Fatal("hidden null", k, loss, aligned, rows[1].Added)
	}
	t.Logf("mono %.3f dB, %d–%d Hz %.2f dB, aligned %.2f dB", *rows[0].MonoDB(), loss[k].Low, loss[k].High, *loss[k].DB, *aligned[k].DB)
	mix.Left.Solo = true
	rows, err = CheckMixer(t.Context(), p, mix, false, dry[:1024], nil, 120)
	if err != nil || rows[1].Correlation != nil || rows[1].Added != [2]int{} || !rows[2].Mix.Left.Invert {
		t.Fatal(err, rows)
	}
}

func TestRenderTail(t *testing.T) {
	// A 100% wet echo falls 250 ms beyond the original 1 s take.
	p := config.Preset{OutputDB: -12, Rig: &dsp.Rig{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 500, Mix: 1}}, Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1, Bypass: true}}}}
	dry := make([]float32, 48000)
	dry[36000] = .5
	before := slices.Clone(dry)
	for _, factor := range []int{1, 2, 4} {
		plain, err := RenderRig(t.Context(), p, dry, nil, factor, 120, 0)
		if err != nil || plain.Tail != nil || plain.TruePeak != 0 || len(plain.Audio[0]) != len(dry) {
			t.Fatal(factor, err)
		}
		got, err := RenderRig(t.Context(), p, dry, nil, factor, 120, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, ch := range got.Audio {
			// The bypass path is sample exact. Only the float32 gain needs tolerance.
			if len(ch) != 96000 || !slices.Equal(ch[:48000], plain.Audio[0]) || math.Abs(float64(ch[60000])-.5*math.Pow(10, -12.0/20)) > 1e-7 {
				t.Fatal(factor, len(ch))
			}
		}
		if got.LUFS != nil || got.TruePeak != 0 || got.Tail == nil || math.Abs(20*math.Log10(got.Tail.TruePeak)+18.0206) > .001 || got.Tail.EndPeak != 0 {
			t.Fatal(factor, got.Tail)
		}
	}
	rows, err := CompareRigWithTail(p, dry, nil, []int{1}, 120, 251)
	if err != nil || len(rows) != 1 || rows[0].Tail.EndPeak < .12 || !slices.Equal(dry, before) {
		t.Fatal(rows, err)
	}
}

func TestRenderBoundaryPeak(t *testing.T) {
	// The adjacent echoes straddle the DI boundary. Interpolation across them
	// exceeds unity even though both parts measured in isolation stay below it.
	p := config.Preset{Rig: &dsp.Rig{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 500, Mix: 1}}, Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1, Bypass: true}}}}
	dry := make([]float32, 48000)
	dry[23999], dry[24000] = .9, .9
	r, err := RenderRig(t.Context(), p, dry, nil, 1, 120, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.TruePeak >= 1 || r.Tail.TruePeak >= 1 || math.Abs(r.Tail.FullPeak-1.12038574) > 1e-5 {
		t.Fatal(r.TruePeak, r.Tail)
	}
}

func TestRenderBeyondEnd(t *testing.T) {
	dry := make([]float32, 481)
	dry[len(dry)-1] = .25
	for _, tc := range []struct {
		delay, tail int
		sync        string
		bpm         int
		peakDB      float64
	}{
		{350, 2000, "", 120, -26.31}, {1500, 5000, "", 120, -25.42}, {10, 0, "1/8.", 100, -24.08},
	} {
		d := dsp.Delay{Enabled: true, KeepDry: true, TimeMS: tc.delay, Sync: tc.sync, Feedback: .95, Mix: .25}
		p := config.Preset{Rig: &dsp.Rig{Drive2x: true, FX: dsp.FX{Delay: d}, Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Bypass: true, Mix: 1}}}}
		r, err := RenderRig(t.Context(), p, dry, nil, 2, tc.bpm, tc.tail)
		if err != nil {
			t.Fatal(err)
		}
		if r.ProbeFrames != d.Frames(tc.bpm) || len(r.Audio[0]) != len(dry)+tc.tail*48 || (tc.tail > 0 && r.Tail.EndPeak != 0) || !(math.Abs(20*math.Log10(r.BeyondPeak)-tc.peakDB) < .01) {
			t.Fatal(tc, r.ProbeFrames, r.BeyondPeak, r.Tail)
		}
		rows, err := CompareRigWithTail(p, dry, nil, []int{2}, tc.bpm, tc.tail)
		if err != nil || rows[0].BeyondPeak != r.BeyondPeak || rows[0].TruePeak != r.TruePeak {
			t.Fatal("comparison", err)
		}
		show, err := CompareRigAtTempo(p, dry, nil, []int{2}, tc.bpm)
		if err != nil || show[0].ProbeFrames != 0 || show[0].BeyondPeak != 0 || show[0].TruePeak != r.TruePeak {
			t.Fatal("show check must stop at DI end", err)
		}
		t.Logf("tail %d ms, checked %d frames, %.2f dBFS", tc.tail, r.ProbeFrames, 20*math.Log10(r.BeyondPeak))
	}
}
