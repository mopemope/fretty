package toneplan

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestRigLevelTrim(t *testing.T) {
	// No NAM loudness metadata. Include a 3 dB automatic input trim and
	// check the result against the offline stereo renderer to 0.001 LU.
	for _, gain := range []float64{0, .25, 2, 16} {
		path := filepath.Join(t.TempDir(), "amp.nam")
		model := fmt.Sprintf(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[%g],"metadata":{"input_level_dbu":5}}`, gain)
		if err := os.WriteFile(path, []byte(model), 0600); err != nil {
			t.Fatal(err)
		}
		p := config.Preset{InputDB: 2, Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}}
		ref := new(8.)
		for _, output := range []int{0, 12} {
			p.OutputDB = output
			db, err := RigLevelTrim(t.Context(), p, config.Audio{AutoNAMDBu: ref}, 1)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := RenderRig(t.Context(), p, levelPhrase(), ref, 1, 120, 0)
			if err != nil {
				t.Fatal(err)
			}
			if gain == 0 {
				if db != 0 || raw.LUFS != nil {
					t.Fatal("silent probe", db)
				}
				continue
			}
			if raw.LUFS == nil || gain == .25 && output == 0 && db <= 0 || gain >= 2 && db >= 0 {
				t.Fatal("unmatched", gain, db)
			}
			loudness := *raw.LUFS + db
			peak := 20*math.Log10(raw.TruePeak) + db
			t.Logf("NAM gain %g, OUTPUT %+d dB: %.3f -> %.3f LUFS, %.3f dBTP", gain, output, *raw.LUFS, loudness, peak)
			if output == 0 && math.Abs(loudness+26) > .001 || output == 12 && math.Abs(peak+3) > .001 {
				t.Fatal("wrong trim", db)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RigLevelTrim(ctx, config.Preset{}, config.Audio{}, 1); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestLevelCorrection(t *testing.T) {
	for _, c := range []struct {
		lufs       *float64
		peak       float64
		output     int
		fine, want float64
	}{
		{new(-32.), .1, 0, 0, 6}, {new(-45.), .1, 0, 1, 6}, {new(-51.), .01, 0, 3, 0}, {nil, 0, 0, 2, 0},
		{new(-29.), .2, -6, 0, 3}, {new(-29.), 1, 0, 0, -3}, {new(-29.), .5, 6, 0, -9 + 20*math.Log10(2)},
		{new(-22.), .3, 0, .5, -3.5}, {nil, 1, 0, 0, -3},
	} {
		if db := levelCorrection(c.lufs, c.peak, c.output, -26, c.fine); math.Abs(db-c.want) > 1e-9 {
			t.Fatal(db, c.want)
		}
	}
}

func TestRigCalibrationDI(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dry := steppedDI()
	intersample := steppedDI()
	for i := range intersample {
		intersample[i] *= 9.8
	}
	if monoTruePeak(intersample) < 1 {
		t.Fatal("test needs an intersample over")
	}
	for _, bad := range [][]float32{dry[:10000], make([]float32, 24000), append([]float32{1}, dry...), intersample} {
		if _, err := calibrationSource(referenceFile(t, bad)); err == nil {
			t.Fatal("accepted invalid DI")
		}
	}
	p := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1, Bypass: true}}}}
	a := config.Audio{RigLevelDI: referenceFile(t, dry)}
	db, err := RigLevelTrim(t.Context(), p, a, 1)
	if err != nil {
		t.Fatal(err)
	}
	var meter levelMeter
	meter.add(dry, dry)
	lufs, _ := meter.finish()
	if math.Abs(db+*lufs+26) > .001 {
		t.Fatal("wrong DI level", db, *lufs)
	}
	// Replace the waveform at the same path, with the same sample count.
	for i := range dry {
		dry[i] *= .5
	}
	if err := os.Rename(referenceFile(t, dry), a.RigLevelDI); err != nil {
		t.Fatal(err)
	}
	changed, err := RigLevelTrim(t.Context(), p, a, 1)
	if err != nil || math.Abs(changed-db-20*math.Log10(2)) > .001 {
		t.Fatal("stale DI", db, changed, err)
	}
}

func TestRigLevelReference(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := t.TempDir()
	file := filepath.Join(dir, "amp.nam")
	if err := os.WriteFile(file, []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ref.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":1,"name":"reference","input_db":-3,"output_db":-12,"blocks":[{"id":"amp","kind":"nam","file":"amp.nam"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	a := config.Audio{RigLevelReference: path, RigLevelDirs: config.AssetDirs{ModelDir: dir}, RigLevelDI: referenceFile(t, steppedDI())}
	p := config.Preset{Rig: &dsp.Rig{FineTrimDB: .5, Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: file, Mix: 1}}}}
	db, err := RigLevelTrim(t.Context(), p, a, 1)
	// A 3 dB stronger input into the same linear amp, with a half dB fine trim.
	if err != nil || math.Abs(db+2.5) > .001 {
		t.Fatal(db, err)
	}
	a.MatchRigLevels = true
	preview := RenderSettings{}.context(nil).matchPreview(t.Context(), &a, levelPhrase(), "synthetic")
	if preview == nil || preview.Target == nil {
		t.Fatal("no reference preview")
	}
	var meter levelMeter
	meter.add(levelPhrase(), levelPhrase())
	lufs, _ := meter.finish()
	if math.Abs(*preview.Target-*lufs+3) > .001 {
		t.Fatal("preview used private DI", *preview.Target, *lufs)
	}
	a.RigLevelReference += ".missing"
	if (RenderSettings{}).context(nil).matchPreview(t.Context(), &a, levelPhrase(), "synthetic") != nil {
		t.Fatal("preview ignored missing reference")
	}
	if _, err := RigLevelTrim(t.Context(), p, a, 1); err == nil {
		t.Fatal("silently ignored missing reference")
	}
}

func TestRigLevelCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "amp.nam")
	write := func(gain int) {
		t.Helper()
		model := fmt.Sprintf(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[%d]}`, gain)
		if err := os.WriteFile(path, []byte(model), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(1)
	p := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}}
	source, _ := calibrationSource("")
	measure := func(device *float64) *float64 {
		t.Helper()
		m, err := source.measure(t.Context(), p, device, 1)
		if err != nil || m.lufs == nil {
			t.Fatal(m, err)
		}
		return m.lufs
	}
	first := measure(nil)
	t.Run("concurrent recalls", func(t *testing.T) {
		for i := range 6 {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				q := p
				q.InputDB = i
				m, err := source.measure(t.Context(), q, nil, 1)
				if err != nil || m.lufs == nil || math.Abs(*m.lufs-*first-float64(i)) > .001 {
					t.Fatal(m, err)
				}
			})
		}
	})
	p.Rig.FineTrimDB, p.OutputDB = 1, -6
	if measure(nil) != first || p.Rig.FineTrimDB != 1 || p.Rig.Blocks[0].SHA256 != "" {
		t.Fatal("miss or mutated Rig")
	}
	if measure(new(3.)) == first {
		t.Fatal("stale Auto NAM")
	}
	p.InputDB = 3
	if math.Abs(*measure(nil)-*first-3) > .001 {
		t.Fatal("stale INPUT")
	}
	p.InputDB = 0
	write(2)
	if math.Abs(*measure(nil)-*first-20*math.Log10(2)) > .001 {
		t.Fatal("stale asset")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := source.measure(t.Context(), p, nil, 1); err == nil {
		t.Fatal("missing file hidden by cache")
	}
}

func TestMatchPreview(t *testing.T) {
	opts := RenderSettings{}.context(nil)
	for _, enabled := range []bool{false, true} {
		a := config.Audio{MatchRigLevels: enabled, RigLevelDI: "must-not-open.wav"}
		preview := opts.matchPreview(t.Context(), &a, evaluationRiff(), "synthetic")
		m := Measurement{Code: "ok", LUFS: new(-30.), TruePeak: .1}
		preview.apply(&m)
		row := m.RigMatch
		if row == nil || row.Enabled != enabled || m.TruePeak != .1 || *m.LUFS != -30 || row.BeforePeak != .1 || *row.Before != -30 {
			t.Fatal(m)
		}
		if enabled && (*row.After != -26 || row.Trim != 4 || math.Abs(row.AfterPeak-.1*math.Pow(10, .2)) > 1e-9) || !enabled && (*row.After != -30 || row.Trim != 0) {
			t.Fatal(row)
		}
	}
}
