package toneplan

import (
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

func referenceFile(t *testing.T, x []float32) string {
	t.Helper()
	f, err := recording.NewDI()
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 0, len(x)*4)
	for _, v := range x {
		buf = binary.NativeEndian.AppendUint32(buf, math.Float32bits(v))
	}
	if err := f.WriteBlock(buf); err != nil {
		t.Fatal(err)
	}
	path, err := f.Finish(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReferenceMatch(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	_, c, base := fixture(t)
	target := base
	target.Bass = 3
	_, p := (&Resolver{Catalog: c}).resolvePlans(t.Context(), []PlanSpec{target})
	ready, err := library.Prepare(p[0])
	if err != nil {
		t.Fatal(err)
	}
	ready.Mono.SetMuted(false)
	dry := evaluationRiff()
	wet, err := alignedRender(t.Context(), ready.Mono, dry)
	if err != nil {
		t.Fatal(err)
	}
	path := referenceFile(t, wet[0])
	invalid := make([]float32, len(dry))
	for _, v := range []float32{0, .1, 1} {
		for i := range invalid {
			invalid[i] = v
		}
		if v == 1 {
			invalid[0] = 0
		}
		if _, err := LoadReference(referenceFile(t, invalid), ""); err == nil {
			t.Fatal("accepted silence, DC or clipping", v)
		}
	}
	// A shorter paired take makes a fallback to the synthetic phrase detectable.
	paired := dry[:len(dry)/2]
	for _, pair := range []struct{ target, input, mode string }{
		{path, "", "synthetic"},
		{referenceFile(t, wet[0][:len(paired)]), referenceFile(t, paired), "paired_di"},
	} {
		ref, err := LoadReference(pair.target, pair.input)
		if err != nil {
			t.Fatal(err)
		}
		r := ref.search(t.Context(), &Resolver{Catalog: c}, matchRequest{Base: base})
		// Float32 round-trip and deterministic preparation must recover the exact target.
		if r.Count != 2 || r.Match == nil || r.Match.Reference.Input != pair.mode || r.Match.After.Distance != 0 || r.Match.Renders > 17 || r.PlanResult.Plans[1].Bass != 3 {
			t.Fatal(r, r.Match)
		}
	}
	// Sample peaks of .8 hide an intersample peak above full scale.
	for i := range invalid {
		invalid[i] = .8
		if i%4 >= 2 {
			invalid[i] = -.8
		}
	}
	for _, x := range [][]float32{invalid, make([]float32, len(dry)), dry[:len(dry)-1]} {
		if _, err := LoadReference(path, referenceFile(t, x)); err == nil {
			t.Fatal("accepted overloaded, silent or mismatched DI")
		}
	}
}

func TestReferenceDuration(t *testing.T) {
	// Repeating a block padded with silence must not change the score.
	// Float64 accumulation over two passes permits tiny rounding error.
	x := make([]float32, 48000)
	copy(x, evaluationRiff()[:24000])
	y := append(append([]float32{}, x...), x...)
	a, b := matchSignal{}, matchSignal{}
	a.m, a.bands = measureTake(stereo{x, x}, diWindows{})
	b.m, b.bands = measureTake(stereo{y, y}, diWindows{})
	b.scaleDuration(len(x), len(y))
	d, ok := a.delta(b)
	if !ok || d.Distance > 1e-9 {
		t.Fatal(d)
	}
}

func TestReferenceSections(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	// Integer milliseconds at 48 kHz select exact frames. Identical samples
	// and a fresh renderer must agree bit for bit with a pre-cut file.
	x := evaluationRiff()[:48000]
	path := referenceFile(t, x)
	dry := referenceFile(t, x)
	for _, paired := range []bool{false, true} {
		var fullDry, cutDry string
		if paired {
			fullDry = dry
			cutDry = referenceFile(t, x[12000:36000])
		}
		full, err := LoadReference(path, fullDry)
		if err != nil {
			t.Fatal(err)
		}
		cut, err := LoadReference(referenceFile(t, x[12000:36000]), cutDry)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(base)
		r := full.Match(t.Context(), fmt.Appendf(nil, `{"base":%s,"start_ms":250,"end_ms":750}`, b))
		want := cut.Match(t.Context(), fmt.Appendf(nil, `{"base":%s}`, b))
		if r.Match == nil || want.Match == nil || r.Match.Before != want.Match.Before || r.Match.After != want.Match.After || r.Match.Reference.Seconds != .5 {
			t.Fatal(r, want)
		}
		for _, fields := range []string{`"start_ms":-1`, `"end_ms":249`, `"end_ms":1001`, `"start_ms":99999999999999999`, `"start_ms":300,"end_ms":200`, `"path":"secret"`, `"selection_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"`, `"source":"bad"`} {
			r := full.Match(t.Context(), fmt.Appendf(nil, `{"base":%s,%s}`, b, fields))
			if r.Code != "invalid_request" || r.PlanResult != nil {
				t.Fatal(fields, r)
			}
		}
	}
}

func TestReferenceSelection(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	x := evaluationRiff()[:48000]
	path := referenceFile(t, x)
	dry := referenceFile(t, x[12000:36000])
	current := func() Result { return ReferenceStatus([]byte("{}")) }
	if current().Code != "reference_not_selected" {
		t.Fatal(current())
	}
	if err := SelectReference(path); err != nil {
		t.Fatal(err)
	}
	a := current()
	if a.Reference == nil || a.Reference.Seconds != 1 || a.Reference.Channels != 1 {
		t.Fatal(a)
	}
	if raw, err := json.Marshal(a); err != nil || strings.Contains(string(raw), filepath.Base(path)) || strings.Contains(string(raw), "Digest") {
		t.Fatal(string(raw), err)
	}
	if err := SelectReference(path + ".missing"); err == nil || current().Reference.ID != a.Reference.ID {
		t.Fatal("lost previous choice")
	}
	link := filepath.Join(filepath.Dir(path), "indirect")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if err := SelectReference(link + "/../" + filepath.Base(path)); err == nil || current().Reference.ID != a.Reference.ID {
		t.Fatal("selected a different file after cleaning an indirect path")
	}
	if err := recording.SelectDI(dry); err != nil {
		t.Fatal(err)
	}
	id, _, err := recording.SelectedDI("")
	if err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"base": base, "start_ms": 250, "end_ms": 750, "selection_id": id, "reference_id": a.Reference.ID, "source": "full_mix", "amp_knob_db": 1}
	b, _ := json.Marshal(args)
	var ref *Reference
	if r := ref.MatchWAV(t.Context(), b, false); r.Code != "invalid_request" {
		t.Fatal(r)
	}
	r := ref.MatchWAV(t.Context(), b, true)
	if r.Code != "ok" || r.DI == nil || r.Match == nil || r.EffectiveRender == nil || r.EffectiveRender.AmpKnobDB != 1 || r.Match.Reference.ID != a.Reference.ID || r.Match.Reference.Input != "selected_di" || r.Match.Reference.Seconds != .5 || !strings.Contains(strings.Join(r.Hints, " "), "Low confidence") {
		t.Fatal(r)
	}
	if err := recording.ClearDI(); err != nil {
		t.Fatal(err)
	}
	if result := r.CheckReference().CheckDI(); result.Code != "di_not_selected" || result.Match != nil || result.PlanResult != nil {
		t.Fatal(result)
	}
	if err := SelectReference(dry); err != nil {
		t.Fatal(err)
	}
	if v := current(); v.Reference == nil || v.Reference.Seconds != .5 || v.Reference.ID == a.Reference.ID {
		t.Fatal(v)
	}
	if v := r.CheckReference(); v.Code != "reference_changed" || v.Match != nil || v.DI != nil {
		t.Fatal(v)
	}
	if v := ref.MatchWAV(t.Context(), b, true); v.Code != "reference_changed" {
		t.Fatal(v)
	}
	p := current()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dry, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if p.CheckReference().Code != "reference_changed" {
		t.Fatal("accepted replaced bytes")
	}
	if err := SelectReference(path); err != nil {
		t.Fatal(err)
	}
	p = current()
	file := filepath.Join(os.Getenv("XDG_DATA_HOME"), "fretty", "reference", selectedFile)
	expired := *p.selection
	expired.Until = 1
	data, _ := json.Marshal(expired)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if current().Code != "reference_expired" {
		t.Fatal("accepted expired reference")
	}
	if err := ClearReference(); err != nil || p.CheckReference().Code != "reference_not_selected" {
		t.Fatal(err)
	}
}

func TestReferenceRank(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	raw, err := os.ReadFile(c.Entries[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	other := strings.Replace(string(raw), "-0.5, 1, 3", "-0.5, 1, 0.5", 1)
	if err := os.WriteFile(filepath.Join(dir, "other.nam"), []byte(other), 0600); err != nil {
		t.Fatal(err)
	}
	c, err = c.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	alt := base
	alt.Amp = Search(c, Query{Query: "other", Kind: "nam"}).Assets[0].Ref
	alt.Amp.Role = "amp_cab"
	stale := base
	stale.Amp.SHA = strings.Repeat("0", 64)
	// One input plan already produces the target. Its best possible distance
	// is exactly zero, regardless of how close the other model can get.
	_, presets := (&Resolver{Catalog: c}).resolvePlans(t.Context(), []PlanSpec{base})
	ready, err := library.Prepare(presets[0])
	if err != nil {
		t.Fatal(err)
	}
	ready.Mono.SetMuted(false)
	dry := evaluationRiff()[:24000]
	wet, err := alignedRender(t.Context(), ready.Mono, dry)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := LoadReference(referenceFile(t, wet[0]), referenceFile(t, dry))
	if err != nil {
		t.Fatal(err)
	}
	run := func(plans ...PlanSpec) Result {
		data, _ := json.Marshal(map[string]any{"bases": plans, "source": "isolated_guitar"})
		return ref.Match(t.Context(), data)
	}
	// The second (1 dB) default pass can reach the exact recording.
	// A competing amp adjustment must not preempt it or change its rank.
	closeBase := base
	closeBase.Version, closeBase.Bass = 3, -1
	data, _ := json.Marshal(map[string]any{"bases": []PlanSpec{alt, closeBase}, "fit_amp": true, "locked": []string{"middle_db", "treble_db", "amp_gain_db"}})
	exact := ref.Match(t.Context(), data)
	if exact.Count != 2 || len(exact.WAVMatches) != 2 {
		t.Fatal(exact.Code)
	}
	top := exact.WAVMatches[0]
	if top.Candidate != 2 || top.Match.After.Distance != 0 || top.Match.Renders != 5 || top.PlanResult.Plans[1].Controls != nil {
		t.Fatal("lost the exact bass adjustment", top.Candidate, top.Match)
	}
	// An initially flat base may acquire saved controls during fitting.
	flat := base
	flat.Version = 3
	flat.Bass = -3
	for _, multi := range []bool{false, true} {
		fields := map[string]any{"fit_amp": true, "nam_factor": 1, "locked": []string{"amp_gain_db", "bass_db", "middle_db", "treble_db", "gain_db", "presence_db"}}
		if multi {
			fields["bases"] = []PlanSpec{flat, alt}
		} else {
			fields["base"] = flat
		}
		data, _ := json.Marshal(fields)
		fit := ref.Match(t.Context(), data)
		if fit.Code != "ok" || fit.EffectiveRender == nil || !fit.EffectiveRender.PerPlanAmp || !fit.StageCheck.Defaults.PerPlanAmp || fit.AuditionCheck[1].Setting != "amp_controls" {
			t.Fatal("missing amp report", multi, fit.Code, fit.Match, fit.WAVMatches)
		}
		m, plan := fit.Match, fit.PlanResult
		if multi {
			if len(fit.WAVMatches) != 2 {
				t.Fatal(fit.Count)
			}
			for _, v := range fit.WAVMatches {
				if v.Candidate == 1 {
					m, plan = v.Match, v.PlanResult
				}
			}
		}
		if m == nil || !m.FitAmp || m.Renders > 5 || m.After.Distance >= m.Before.Distance || plan.Plans[1].ampControls().Resonance <= 0 {
			t.Fatal("WAV fit", m, plan)
		}
		fields["amp_level_trim"] = false
		bad, _ := json.Marshal(fields)
		if r := ref.Match(t.Context(), bad); r.Code != "invalid_request" {
			t.Fatal(r.Code)
		}
	}
	manual := alt
	manual.Gain = -1
	locked, _ := json.Marshal(map[string]any{"bases": []PlanSpec{manual, base}, "nam_factor": 2, "locked": Locks{"bass_db", "middle_db", "treble_db", "amp_gain_db"}})
	frozen := ref.Match(t.Context(), locked)
	if strings.Count(strings.Join(frozen.Hints, " "), "Auto NAM") != 1 {
		t.Fatal("missing trim warning across ranked NAMs", frozen.Hints)
	}
	if frozen.EffectiveRender == nil || frozen.EffectiveRender.NAMFactor != 2 || frozen.Count != 2 || len(frozen.WAVMatches) != 2 {
		t.Fatal(frozen)
	}
	for _, m := range frozen.WAVMatches {
		if m.Match == nil || m.Match.AfterRender.OversampleDelayFrames == nil || *m.Match.AfterRender.OversampleDelayFrames != 48 || m.Match.Renders != 1 || m.PlanResult == nil || m.PlanResult.Count != 1 {
			t.Fatal(m)
		}
	}
	r := run(alt, stale, base)
	if r.Count != 2 || r.Code != "ok" || r.Match != nil || r.PlanResult != nil || len(r.WAVMatches) != 3 {
		t.Fatal(r)
	}
	a, b, bad := r.WAVMatches[0], r.WAVMatches[1], r.WAVMatches[2]
	if a.Candidate != 3 || a.Match.After.Distance != 0 || b.Candidate != 1 || b.Match.After.Distance <= 0 || b.Match.Renders > 17 || bad.Code != Changed.Error() || bad.PlanResult != nil {
		t.Fatal(r.WAVMatches)
	}
	// Compare by input identity, independent of the fitted order.
	unlocked, _ := json.Marshal(map[string]any{"bases": []PlanSpec{alt, stale, base}, "source": "isolated_guitar", "fit_amp": true})
	extended := ref.Match(t.Context(), unlocked)
	if extended.Count != 2 || len(extended.WAVMatches) != 3 {
		t.Fatal(extended.Code)
	}
	byID := make(map[int]*MatchReport)
	for _, v := range extended.WAVMatches {
		byID[v.Candidate] = v.Match
	}
	for _, v := range []WAVMatch{a, b} {
		m := byID[v.Candidate]
		if m == nil || !m.FitAmp || m.After.Distance > v.Match.After.Distance || m.Renders > 29 || m.Renders > v.Match.Renders+12 {
			t.Fatal("unlocked WAV fit", v.Candidate, v.Match, m)
		}
		payload, _ := json.Marshal(v.PlanResult)
		if x := Execute(t.Context(), "evaluate", payload); x.Code != "ok" {
			t.Fatal(x)
		}
	}
	for _, plans := range [][]PlanSpec{{base}, {base, base}, {alt, base, stale, base}} {
		if x := run(plans...); x.Code != "invalid_request" {
			t.Fatal(x)
		}
	}
}
