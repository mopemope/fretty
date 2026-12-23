package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/riff"
)

func TestStyleGuide(t *testing.T) {
	dir, c, s := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	guide := func(op, style string) Result {
		return Execute(t.Context(), op, fmt.Appendf(nil, `{"amp":{"id":%q,"sha256":%q,"role":"amp_cab"},"style":%q}`, s.Amp.ID, s.Amp.SHA, style))
	}
	x := guide("guide", "metal")
	if x.Code != "ok" || x.PlanResult == nil {
		t.Fatal(x)
	}
	r := guide("prepare", "metal")
	if r.Code != "ok" || len(r.Measurements) != 3 || r.Batch != "" || !reflect.DeepEqual(x.PlanResult.Plans, r.Plans) {
		t.Fatal(r)
	}
	p, err := Resolve(c, r.Plans[0], config.Preset{})
	if err != nil || p.Rig.Master != (dsp.Master{Bass: -2, Middle: -1, Treble: 1}) || p.Rig.Blocks[0].InDB != 3 || !p.Rig.Gate.Enabled || p.Rig.Gate.Threshold != -48 {
		t.Fatal(p, err)
	}
	if r.Measurements[0].Left == r.Measurements[1].Left || r.Measurements[0].Left == r.Measurements[2].Left {
		t.Fatal(r.Measurements)
	}
	if r.Measurements[2].Relative != nil || r.Measurements[0].Settings.Gate != -48 || r.Measurements[2].Settings.Gate != 0 {
		t.Fatal(r.Measurements)
	}
	for _, m := range r.Measurements[:2] {
		if m.Relative == nil || m.Relative.Reference != 3 {
			t.Fatal(m)
		}
	}
	for _, m := range r.Measurements {
		t.Logf("left %+v", m.Left)
	}
	r.Stage()
	if r.Batch == "" {
		t.Fatal(r)
	}
	refined := Refine(c, Refinement{Batch: &r.Batch, Slot: new(1), Field: "gate_threshold_db", Deltas: []int{-2, 2}})
	if refined.Code != "ok" || len(refined.Plans) != 3 {
		t.Fatal(refined)
	}
	for i, threshold := range []int{-48, -50, -46} {
		q, err := Resolve(c, refined.Plans[i], config.Preset{})
		if err != nil || q.Rig.Gate.Threshold != threshold || q.Rig.Master != p.Rig.Master || q.Rig.Blocks[0].InDB != 3 {
			t.Fatal(q, err)
		}
	}
	data, err := json.Marshal(refined)
	if err != nil {
		t.Fatal(err)
	}
	if x := Execute(t.Context(), "evaluate", data); x.Code != "ok" {
		t.Fatal(x)
	}
	if x := guide("guide", "jazz"); x.PlanResult == nil || reflect.DeepEqual(x.PlanResult.Plans, r.Plans) {
		t.Fatal(x)
	}
	if x := guide("prepare", "unknown"); x.Code != Invalid.Error() {
		t.Fatal(x)
	}
}

func TestVoicings(t *testing.T) {
	_, _, base := fixture(t)
	for _, style := range Styles() {
		plans := comparison(base, style)
		if !reflect.DeepEqual(plans[2], base) || plans[0].Variant == plans[1].Variant {
			t.Fatal(style)
		}
		for _, s := range plans[:2] {
			if _, _, _, _, err := s.Settings(); err != nil || s.Style != style {
				t.Fatal(s, err)
			}
			s.Gain++
			if _, _, _, _, err := s.Settings(); err == nil {
				t.Fatal("accepted modified preset", s)
			}
		}
	}
}

func TestCustomTone(t *testing.T) {
	dir, _, s := fixture(t)
	guideModelDir(t, dir)
	data := fmt.Appendf(nil, `{"plans":[{"version":3,"amp":{"id":%q,"sha256":%q,"role":"amp_cab"},"amp_gain_db":1,"middle_db":2,"bass_db":-1,"treble_db":-2,"gate_threshold_db":-60}]}`, s.Amp.ID, s.Amp.SHA)
	r := Execute(t.Context(), "plan", data)
	if r.Code != "ok" {
		t.Fatal(r)
	}
	base := r.Plans[0]
	m, g, gate, _, err := base.Settings()
	if err != nil || m != (dsp.Master{Bass: -1, Middle: 2, Treble: -2}) || g != 1 || !gate.Enabled || gate.Threshold != -60 {
		t.Fatal(base, err)
	}
	next := base
	next.Steps = []Adjustment{{"middle_db", 1}}
	if !validComparison([]PlanSpec{base, next}) {
		t.Fatal(next)
	}
	for _, edit := range []func(*PlanSpec){
		func(s *PlanSpec) { s.GateDB++ }, func(s *PlanSpec) { s.Middle++ }, func(s *PlanSpec) { s.Version = 2 },
	} {
		changed := next
		edit(&changed)
		if validComparison([]PlanSpec{base, changed}) {
			t.Fatal(changed)
		}
	}
	for _, bad := range []PlanSpec{
		{Version: 1, Middle: 1}, {Version: 1, GateDB: -48}, {Version: 3, Variant: "Tight"},
		{Version: 3, GateDB: 1}, {Version: 3, GateDB: -101}, {Version: 3, Middle: 16},
		{Version: 3, Steps: []Adjustment{{"gate_threshold_db", -1}}},
		{Version: 3, GateDB: -1, Steps: []Adjustment{{"gate_threshold_db", 1}}},
		{Version: 3, GateDB: -100, Steps: []Adjustment{{"gate_threshold_db", -1}}},
	} {
		if _, _, _, _, err := bad.Settings(); err == nil {
			t.Fatal(bad)
		}
	}
}

// The same resolved voice must process the same samples regardless of callback boundaries.
func TestMetalBlockSplits(t *testing.T) {
	_, c, base := fixture(t)
	p, err := Resolve(c, comparison(base, "metal")[0], config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	dry := riff.Extended()
	renderBlocks := func(sizes ...int) []float32 {
		ready, err := library.Prepare(library.Clone(p))
		if err != nil {
			t.Fatal(err)
		}
		ready.Mono.SetMuted(false)
		left, right := make([]float32, len(dry)), make([]float32, len(dry))
		for i, k := 0, 0; i < len(dry); k++ {
			end := min(i+sizes[k%len(sizes)], len(dry))
			if ok, muted := ready.Mono.ProcessStereoGeneration(left[i:end], right[i:end], dry[i:end], 0); !ok || muted {
				t.Fatal(i)
			}
			i = end
		}
		return append(left, right...)
	}
	fixed, variable := renderBlocks(128), renderBlocks(17, 63, 256)
	for i, v := range fixed {
		if v != variable[i] {
			t.Fatalf("sample %d: %g != %g", i, v, variable[i])
		}
	}
}
