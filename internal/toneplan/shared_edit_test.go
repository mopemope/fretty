package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestFeedbackEdit(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	e := dsp.Edit{Gate: dsp.DefaultGate()}
	current := e
	current.Master.Middle = 3
	current.Blocks[0].AmpTone = dsp.AmpTone{Presence: 2, Resonance: -1}
	current.Blocks[0].InDB = -4
	current.Blocks[0].AmpGain = dsp.AmpGain{DB: 2, Compensate: true, OtherDB: 5}
	current.FX.Drive = dsp.Drive{Enabled: true, GainDB: 8, LevelDB: -9, Mix: 60, ToneHz: 4600, TightHz: 100}
	current.FX.Tremolo = dsp.Tremolo{Enabled: true, Rate: 4, Depth: 30, Shape: 20}
	current.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 240, Mix: .18}
	id, err := ShareEdit(base, e, current)
	if err != nil {
		t.Fatal(err)
	}
	req := fmt.Appendf(nil, `{"edit_id":%q,"issues":["harsh"]}`, id)
	r := Execute(t.Context(), "feedback", req)
	if r.Code != "ok" || r.PlanResult == nil || r.Count != 3 || LatestBatchID() != "" {
		t.Fatal(r)
	}
	for i, p := range r.PlanResult.Plans {
		if p.Middle != 3 || p.Treble != -i || p.Gain != -4 || p.ampControls() != (AmpControls{GainDB: 2, LevelTrim: true, Presence: 2, Resonance: -1}) || p.FX == nil || p.FX.FX != current.FX {
			t.Fatal(p)
		}
	}
	data, _ := json.Marshal(r)
	if strings.Contains(string(data), id) || strings.Contains(string(data), dir) {
		t.Fatal("leaked edit metadata")
	}
	raw, _ := json.Marshal(base)
	for _, extra := range []string{`"base":` + string(raw), `"stage_slot":1`, `"batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"`} {
		if x := Execute(t.Context(), "feedback", fmt.Appendf(nil, `{"edit_id":%q,"issues":["harsh"],%s}`, id, extra)); x.Code != "invalid_request" {
			t.Fatal(x)
		}
	}
	replaced, err := ShareEdit(base, e, e)
	if err != nil || replaced == id || r.CheckEdit().Code != "edit_unavailable" || Execute(t.Context(), "feedback", req).Code != "edit_unavailable" {
		t.Fatal(err)
	}
	v, ok := selectedEdit(replaced)
	if !ok {
		t.Fatal("missing edit")
	}
	v.Until = time.Now().Unix() - 1
	root, err := editRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if writeSelection(root, v) != nil {
		t.Fatal("expiry setup")
	}
	if _, ok := selectedEdit(replaced); ok {
		t.Fatal("accepted expired edit")
	}
	if ClearEdit() != nil || ClearEdit() != nil {
		t.Fatal("clear")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_DATA_HOME"), "fretty", "feedback", selectedFile)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestShareEditUnsupported(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	_, _, base := fixture(t)
	e := dsp.Edit{}
	for _, change := range []func(*dsp.Edit){
		func(c *dsp.Edit) { c.FX.Drive.Enabled = true },
		func(c *dsp.Edit) { c.Blocks[0].Bypass = true },
		func(c *dsp.Edit) { c.Gate.Hold = 45 },
		func(c *dsp.Edit) { c.Gate.Enabled = true; c.Gate.Threshold = 0 },
		func(c *dsp.Edit) { c.Blocks[0].AmpGain = dsp.AmpGain{DB: 13, Compensate: true} },
	} {
		current := e
		change(&current)
		if id, err := ShareEdit(base, e, current); id != "" || err == nil {
			t.Fatal("unsupported edit accepted")
		}
	}
}

func TestEvaluateSharedEdit(t *testing.T) {
	_, base := songFixture(t)
	e := dsp.Edit{Gate: dsp.DefaultGate()}
	current := e
	current.Blocks[0].AmpGain = dsp.AmpGain{DB: 3, Compensate: true, OtherDB: -5}
	current.Blocks[0].AmpTone = dsp.AmpTone{Presence: -2, Resonance: 1}
	current.Master.Bass = -2
	id, err := ShareEdit(base, e, current)
	if err != nil {
		t.Fatal(err)
	}
	input := fmt.Appendf(nil, `{"edit_id":%q,"nam_factor":2,"bpm":96}`, id)
	r := Execute(t.Context(), "evaluate", input)
	if r.Code != "ok" || r.Count != 1 || r.PlanResult == nil || len(r.PlanResult.Plans) != 1 || len(r.Plans) != 0 || r.Batch != "" || LatestBatchID() != "" {
		t.Fatal(r.Code, r.Count)
	}
	p := r.PlanResult.Plans[0]
	want := AmpControls{GainDB: 3, LevelTrim: true, Presence: -2, Resonance: 1}
	if p.Version != 5 || p.Gain != 0 || p.ampControls() != want || p.Bass != -2 || r.Measurements[0].Settings.Controls != want || !r.EffectiveRender.PerPlanAmp {
		t.Fatal(p)
	}
	replay := measurePlans(t, []PlanSpec{p}, map[string]any{"nam_factor": 2, "bpm": 96})
	if replay.Code != "ok" || !reflect.DeepEqual(r.Measurements, replay.Measurements) {
		t.Fatal("snapshot differs from plan")
	}
	raw, err := json.Marshal(r)
	if err != nil || strings.Contains(string(raw), id) {
		t.Fatal("exposed edit_id", err)
	}
	for _, extra := range []string{`"version":0`, `"hints":[]`, `"count":0`, `"plans":[]`, `"code":""`, `"amp_knob_db":0`, `"amp_level_trim":false`, `"bpm":0`, `"stage_slot":1`} {
		if x := Execute(t.Context(), "evaluate", fmt.Appendf(nil, `{"edit_id":%q,%s}`, id, extra)); x.Code != "invalid_request" || x.PlanResult != nil {
			t.Fatal(extra, x.Code)
		}
	}
	if x := Execute(t.Context(), "stage", fmt.Appendf(nil, `{"edit_id":%q}`, id)); x.Code != "invalid_request" {
		t.Fatal(x.Code)
	}
	data, err := json.Marshal(r.PlanResult)
	if err != nil {
		t.Fatal(err)
	}
	stage := Execute(t.Context(), "stage", data)
	stage.Stage()
	if stage.Batch == "" || stage.Render != nil {
		t.Fatal(stage.Code)
	}
	history := Execute(t.Context(), "history", []byte("{}"))
	if history.Count != 1 || history.History[0].Slots[0].Settings.Controls != want {
		t.Fatal(history.Code)
	}
	saved := songCall(t, "save", map[string]any{"base": p, "song": "Edit", "section": "Solo"})
	if saved.Count != 1 {
		t.Fatal(saved.Code)
	}
	if err := ClearEdit(); err != nil {
		t.Fatal(err)
	}
	for _, x := range []Result{r.CheckEdit(), Execute(t.Context(), "evaluate", input)} {
		if x.Code != "edit_unavailable" || x.PlanResult != nil || len(x.Measurements) != 0 {
			t.Fatal(x.Code)
		}
	}
	loaded := songCall(t, "load", map[string]string{"revision": saved.Songs[0].Revision})
	if loaded.PlanResult == nil || loaded.PlanResult.Plans[0].ampControls() != want {
		t.Fatal(loaded.Code)
	}
}
