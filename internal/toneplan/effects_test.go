package toneplan

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

const exampleFX = `{"delay":{"enabled":true,"time_ms":380,"sync":"1/8.","mix":0.18,"feedback":0.25,"keep_dry":true,"trails":true},"chorus":{"enabled":true,"rate_hz":0.8,"depth_percent":40,"width_percent":70,"mix":0.3},"compressor":{"enabled":true,"threshold_db":-24,"ratio":4,"attack_ms":10,"release_ms":120,"smooth":true}}`

func TestFXRoundTrip(t *testing.T) {
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	call := func(op string, v any) Result {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return Execute(t.Context(), op, data)
	}
	base.Version, base.Middle = 3, 1
	b, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	r := Execute(t.Context(), "fx", fmt.Appendf(nil, `{"base":%s,"variants":[%s]}`, b, exampleFX))
	if r.Code != "ok" || len(r.Plans) != 2 || r.Plans[0].FX != nil || r.Plans[1].Version != 4 || r.Plans[1].Middle != 1 {
		t.Fatal(r)
	}
	wet := r.Plans[1]
	f := wet.effects()
	if !f.Compressor.Smooth || f.Chorus.Width != 70 || f.Delay.Sync != "1/8." || !f.Delay.KeepDry || !f.Delay.Trails {
		t.Fatal(f)
	}
	manual := call("plan", map[string]any{"plans": []PlanSpec{wet}})
	if !reflect.DeepEqual(manual.Plans, []PlanSpec{wet}) {
		t.Fatal(manual)
	}
	for _, variants := range []string{`[{"delay":{}}]`, `[{"delay":{"enabled":false}}]`, `[{"room":{}}]`, `[{"chorus":{"enabled":true,"rate_hz":1,"mix":0.1}}]`, `[{"delay":{"enabled":true,"time_ms":310,"mix":0.2,"extra":true}}]`, `[{},{}]`} {
		if x := Execute(t.Context(), "fx", fmt.Appendf(nil, `{"base":%s,"variants":%s}`, b, variants)); x.Code != Invalid.Error() {
			t.Fatal(variants, x)
		}
	}
	ev := call("evaluate", r)
	if ev.Code != "ok" || ev.Batch != "" || ev.Measurements[0].Left == ev.Measurements[1].Left || ev.Measurements[1].Settings.FX != f {
		t.Fatal(ev)
	}
	ev.Stage()
	if ev.Batch == "" {
		t.Fatal(ev)
	}
	h := call("history", map[string]int{"limit": 1})
	if h.Count != 1 || h.History[0].Slots[1].Settings.FX != f {
		t.Fatal(h)
	}
	off := call("fx", map[string]any{"batch": ev.Batch, "stage_slot": 2, "variants": []Effects{{}}})
	if off.Count != 2 || off.Plans[0].effects() != f || off.Plans[1].FX != nil || off.Plans[1].Middle != 1 || off.Plans[1].Version != 3 {
		t.Fatal(off)
	}
	picks := call("compare", map[string]any{"picks": []map[string]any{{"base": base}, {"base": wet}}})
	if picks.PlanResult == nil || picks.PlanResult.Plans[1].effects() != f || picks.Measurements[1].Settings.FX != f {
		t.Fatal(picks)
	}
	fit := call("match", map[string]PlanSpec{"base": wet, "target": wet})
	if fit.PlanResult == nil || fit.PlanResult.Plans[0].effects() != f {
		t.Fatal(fit)
	}
	di := (diRequest{Mode: "settings", Plans: r.Plans}).compare(t.Context(), c, evaluationRiff(), diWindows{}, Result{Version: 1, Code: "ok"})
	if di.Count != 2 || di.Measurements[1].Settings.FX != f || di.Measurements[0].Left == di.Measurements[1].Left {
		t.Fatal(di)
	}
	refined := Refine(c, Refinement{Base: &wet, Field: "bass_db", Deltas: []int{-1}})
	if refined.Count != 2 || refined.Plans[1].Version != 4 || refined.Plans[1].effects() != f || !validComparison(refined.Plans) {
		t.Fatal(refined)
	}
	refined.Plans[1].FX.Delay.Mix = .7
	if wet.effects() != f || refined.Plans[0].effects() != f || call("evaluate", refined).Code != Invalid.Error() {
		t.Fatal("swapped FX in refinement")
	}
}

func TestFXRoom(t *testing.T) {
	dir, c, s := fixture(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	irPath := filepath.Join(dir, "room.wav")
	if err := os.WriteFile(irPath, testCab, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := c.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	ir := Search(c, Query{Kind: "ir"}).Assets[0]
	s.Version = 4
	s.FX = &Effects{Room: RoomIR{ID: ir.ID, SHA: ir.SHA, Role: "room", Mix: .25}}
	p, receipts, err := (&Resolver{Catalog: c}).ResolveWithReceipts(t.Context(), s)
	if err != nil || len(receipts) != 2 || len(p.Rig.Blocks) != 2 || p.Rig.Blocks[1].Role != "room" || p.Rig.Blocks[1].Mix != .25 || !p.Rig.Blocks[1].ToneAsset {
		t.Fatal(err, p)
	}
	r := Evaluate(c, []PlanSpec{s}, true)
	if r.Batch == "" {
		t.Fatal(r)
	}
	h := Execute(t.Context(), "history", []byte("{}"))
	wire, err := json.Marshal(h)
	if err != nil || h.Count != 1 || strings.Contains(string(wire), ir.ID) || strings.Contains(string(wire), ir.SHA) || h.History[0].Slots[0].Settings.FX.Room.Mix != .25 {
		t.Fatal(string(wire), err)
	}
	s.Amp.Role = "amp_head"
	s.Cab = &Ref{ID: ir.ID, SHA: ir.SHA, Role: "cab"}
	if _, err := Resolve(c, s, config.Preset{}); err != Invalid {
		t.Fatal("same IR reused", err)
	}
	cab := bytes.Clone(testCab)
	cab[len(cab)-1] = 0x60
	if err := os.WriteFile(filepath.Join(dir, "cab.wav"), cab, 0600); err != nil {
		t.Fatal(err)
	}
	c, err = c.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	separate := Search(c, Query{Kind: "ir", Query: "cab"}).Assets[0]
	s.Cab = &Ref{ID: separate.ID, SHA: separate.SHA, Role: "cab"}
	s.FX.Room.Role = "reverb"
	p, receipts, err = (&Resolver{Catalog: c}).ResolveWithReceipts(t.Context(), s)
	if err != nil || len(receipts) != 3 || len(p.Rig.Blocks) != 3 || p.Rig.Blocks[1].Role != "cab" || p.Rig.Blocks[2].Role != "reverb" || p.Rig.Blocks[2].SHA256 != ir.SHA {
		t.Fatal(err, p)
	}
	if err := os.WriteFile(irPath, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := Evaluate(c, []PlanSpec{s}, true); r.Code == "ok" || r.Batch != "" {
		t.Fatal(r)
	}
}

func TestFXValidation(t *testing.T) {
	dir, c, s := fixture(t)
	guideModelDir(t, dir)
	amp, err := json.Marshal(s.Amp)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{}`, `{"delay":{"time_ms":300,"mix":0.2}}`, `{"delay":{"enabled":true,"time_ms":1501,"mix":0.2}}`,
		`{"delay":{"enabled":true,"time_ms":300,"mix":0.2,"feedback":0.96}}`,
		`{"delay":{"enabled":true,"time_ms":300,"mix":0.2,"sync":"bad"}}`,
		`{"delay":{"enabled":true,"time_ms":300,"mix":0.2,"sync":""}}`,
		`{"chorus":{"enabled":true,"rate_hz":7,"depth_percent":30,"mix":0.5}}`,
		`{"compressor":{"enabled":true,"attack_ms":5,"ratio":3,"threshold_db":-24,"release_ms":20,"makeup_db":13}}`,
		`{"room":{"role":"cab","mix":0.2}}`, `{"room":{"file":"/private"}}`, `{"delay":null}`, `{"play":true}`,
	} {
		req := fmt.Appendf(nil, `{"plans":[{"version":4,"amp":%s,"fx":%s}]}`, amp, raw)
		if r := Execute(t.Context(), "plan", req); r.Code != Invalid.Error() {
			t.Fatal(raw, r)
		}
	}
	s.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 1, Mix: .1}}}
	for _, version := range []int{1, 2, 3} {
		s.Version = version
		if r := Plan(c, []PlanSpec{s}); r.Code == "ok" {
			t.Fatal(s.Version)
		}
	}
}
