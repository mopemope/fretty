package tonemcp

import (
	"bufio"
	"bytes"
	"encoding/json/v2"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/toneplan"
)

func BenchmarkToolsList(b *testing.B) {
	for _, stage := range []bool{false, true} {
		name := "read"
		if stage {
			name = "stage"
		}
		b.Run(name, func(b *testing.B) {
			s := session{ready: true, out: io.Discard, list: tools(stage)}
			line := []byte(listLine)
			b.ReportAllocs()
			for b.Loop() {
				if err := s.handle(b.Context(), line); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestRepeatedToolsList(t *testing.T) {
	for _, stage := range []bool{true, false} {
		var out bytes.Buffer
		s := session{ready: true, out: &out, list: tools(stage)}
		for _, id := range []string{"7", `"new\\id\n\""`, `"long-request-id-that-will-exceed-spare-capacity"`, "-1"} {
			out.Reset()
			line := []byte(`{"jsonrpc":"2.0","method":"tools/list","id":` + id + "}")
			if err := s.handle(t.Context(), line); err != nil {
				t.Fatal(err)
			}
			var actual, expected object
			want := object{"jsonrpc": "2.0", "id": requestID([]byte(id)), "result": object{"tools": tools(stage)}}
			data, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(out.Bytes(), []byte{'\n'}) != 1 || json.Unmarshal(data, &expected) != nil || json.Unmarshal(out.Bytes(), &actual) != nil || !reflect.DeepEqual(expected, actual) {
				t.Fatalf("unexpected list for stage=%t id=%s", stage, id)
			}
		}
	}
}

func TestToolListLineBudget(t *testing.T) {
	for _, dynamic := range []bool{false, true} {
		opts := Options{Stage: true, Songs: true, Profile: true, Guitar: true, DI: true, SelectedReference: dynamic}
		if !dynamic {
			opts.Reference = new(toneplan.Reference)
		}
		var out bytes.Buffer
		s := session{out: &out, list: sessionTools(opts)}
		if err := s.replyList(strings.Repeat("x", 256)); err != nil {
			t.Fatal(err)
		}
		t.Logf("dynamic=%t full tools/list line %d bytes", dynamic, out.Len())
		// Reserve room for additional controls without forcing clients to paginate.
		if out.Len() > bufio.MaxScanTokenSize-12*1024 {
			t.Errorf("less than 12 KiB of tools/list headroom")
		}
		if out.Len() >= bufio.MaxScanTokenSize {
			t.Fatal("stdio tool list exceeds scanner capacity")
		}
	}
}

func TestToolDiscoveryVersions(t *testing.T) {
	opts := Options{Stage: true, Songs: true, Profile: true, Guitar: true, DI: true, SelectedReference: true}
	var first string
	for _, version := range []string{"2025-06-18", "2025-11-25"} {
		var out bytes.Buffer
		s := session{out: &out, options: opts, list: sessionTools(opts)}
		for _, line := range []string{strings.Replace(initLine, "2025-11-25", version, 1), readyLine, listLine} {
			if err := s.handle(t.Context(), []byte(line)); err != nil {
				t.Fatal(err)
			}
		}
		scan := bufio.NewScanner(&out)
		if !scan.Scan() || !strings.Contains(scan.Text(), `"protocolVersion":"`+version+`"`) || !scan.Scan() {
			t.Fatal(version, scan.Err())
		}
		line := scan.Text()
		var response struct {
			Result struct {
				Tools []tool `json:"tools"`
				Next  string `json:"nextCursor"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatal(err)
		}
		if response.Result.Next != "" || len(response.Result.Tools) != len(s.list) || scan.Scan() || scan.Err() != nil {
			t.Fatal("incomplete discovery", version)
		}
		if first != "" && first != line {
			t.Fatal("different tool lists across versions")
		}
		first = line
	}
}

func TestForwardedUnknownFields(t *testing.T) {
	// Use a valid plan as the control. Discovery omits individual FX knobs
	// here, but the server must reject unknown keys before resolving files.
	digest := strings.Repeat("a", 64)
	plan := `{"version":4,"amp":{"id":"` + digest + `","sha256":"` + digest + `","role":"amp_cab"},"fx":{"drive":{"enabled":true,"gain_db":6,"level_db":-6,"tone_hz":5500,"mix_percent":75}}}`
	var control toneplan.PlanSpec
	if err := toneplan.Decode([]byte(plan), &control); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := control.Settings(); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"version"`, `"drive"`, `"gain_db"`} {
		bad := strings.Replace(plan, key, `"unknown":true,`+key, 1)
		if toneplan.Decode([]byte(bad), new(toneplan.PlanSpec)) == nil {
			t.Fatal("accepted unknown field next to", key)
		}
		raw := []byte(`{"version":1,"code":"ok","count":1,"plans":[` + bad + `]}`)
		for _, op := range []string{"evaluate", "stage"} {
			if r := toneplan.Execute(t.Context(), op, raw); r.Code != "invalid_request" || r.Batch != "" {
				t.Fatal(op, key, r.Code)
			}
		}
	}
}

func TestPlanAmpControls(t *testing.T) {
	for _, tool := range sessionTools(Options{Stage: true, DI: true}) {
		switch tool.Name {
		case "tone_plan", "tone_stage", "tone_di_evaluate", "tone_evaluate":
			item := tool.Input["properties"].(object)["plans"].(object)["items"].(object)
			controls := item["properties"].(object)["amp_controls"].(object)
			if controls["type"] != "object" || controls["minProperties"] != 1 {
				t.Fatal(tool.Name)
			}
			if tool.Name == "tone_plan" {
				props := controls["properties"].(object)
				neutral := controls["not"].(object)["properties"].(object)
				for name := range props {
					var want any = 0
					if name == "level_trim" {
						want = false
					}
					if !reflect.DeepEqual(neutral[name], object{"const": want}) {
						t.Fatal(name)
					}
				}
				for _, name := range []string{"presence_db", "resonance_db"} {
					if !reflect.DeepEqual(props[name], object{"type": "integer", "minimum": -dsp.MaxAmpToneDB, "maximum": dsp.MaxAmpToneDB}) {
						t.Fatal(name)
					}
				}
				if controls["additionalProperties"] != false || props["level_trim"].(object)["type"] != "boolean" || props["gain_db"].(object)["maximum"] != dsp.MaxAmpGainDB {
					t.Fatal(controls)
				}
			}
			found := false
			for _, rule := range item["oneOf"].([]object) {
				props := rule["properties"].(object)
				if props["version"].(object)["const"] == 5 {
					found = reflect.DeepEqual(rule["required"], []string{"amp_controls"})
				} else if props["amp_controls"] != false {
					t.Fatal("legacy controls", tool.Name)
				}
			}
			if !found {
				t.Fatal("missing v5", tool.Name)
			}
		}
	}
}

func TestLockedTools(t *testing.T) {
	want := map[string]bool{"tone_feedback": true, "tone_refine": true, "tone_shape": true, "tone_fx": true, "tone_match": true, "tone_match_wav": true, "tone_di_match": true}
	for _, tool := range sessionTools(Options{DI: true, SelectedReference: true, Stage: true, Songs: true}) {
		prop, ok := tool.Input["properties"].(object)["locked"].(object)
		if ok != want[tool.Name] {
			t.Fatal(tool.Name, prop)
		}
		if ok {
			choices := toneplan.LockChoices()
			match := tool.Name == "tone_match" || tool.Name == "tone_di_match" || tool.Name == "tone_match_wav"
			if (tool.Input["properties"].(object)["fit_amp"] != nil) != match || prop["uniqueItems"] != true || !reflect.DeepEqual(prop["items"].(object)["enum"], choices) {
				t.Fatal(prop)
			}
			delete(want, tool.Name)
		}
	}
	if len(want) > 0 {
		t.Fatal(want)
	}
}

// Catch new Rig pedals or controls missing from the authoring tools.
// The serial room IR lives in the plan rather than dsp.FX.
func TestFXSchemaTracksRig(t *testing.T) {
	inputs := map[string]object{}
	for _, tool := range sessionTools(Options{DI: true, Stage: true}) {
		inputs[tool.Name] = tool.Input
	}
	planFX := func(name string) object {
		item := inputs[name]["properties"].(object)["plans"].(object)["items"].(object)
		return item["properties"].(object)["fx"].(object)["properties"].(object)
	}
	groups := planFX("tone_plan")
	if !reflect.DeepEqual(groups, inputs["tone_fx"]["$defs"].(object)["fx"].(object)["properties"]) {
		t.Fatal("different FX controls")
	}
	rig := reflect.TypeFor[dsp.FX]()
	for i := range rig.NumField() {
		pedal := rig.Field(i)
		name, _, _ := strings.Cut(pedal.Tag.Get("json"), ",")
		group, ok := groups[name].(object)
		if !ok || !slices.Contains(toneplan.LockChoices(), name) {
			t.Fatal("missing pedal or lock", name)
		}
		fields := group["properties"].(object)
		for j := range pedal.Type.NumField() {
			key, _, _ := strings.Cut(pedal.Type.Field(j).Tag.Get("json"), ",")
			if fields[key] == nil {
				t.Fatal("missing FX control", name, key)
			}
		}
	}
	for _, tool := range []string{"tone_evaluate", "tone_stage", "tone_di_evaluate"} {
		item := inputs[tool]["properties"].(object)["plans"].(object)["items"].(object)
		fx := item["properties"].(object)["fx"].(object)
		if !reflect.DeepEqual(fx["propertyNames"], object{"enum": slices.Sorted(maps.Keys(groups))}) ||
			!reflect.DeepEqual(fx["additionalProperties"], object{"type": "object", "minProperties": 1}) || fx["properties"] != nil {
			t.Fatal(tool, fx)
		}
	}
}

func TestMatchPlanSchemas(t *testing.T) {
	for _, dynamic := range []bool{false, true} {
		opts := Options{DI: true, SelectedReference: dynamic, Guitar: true, Profile: true}
		if !dynamic {
			opts.Reference = new(toneplan.Reference)
		}
		inputs := map[string]object{}
		for _, tool := range sessionTools(opts) {
			inputs[tool.Name] = tool.Input
		}
		props := func(name string) object { return inputs[name]["properties"].(object) }
		if !reflect.DeepEqual(props("tone_fx")["base"], props("tone_refine")["base"]) {
			t.Fatal("FX base should be an unchanged previous plan")
		}
		suggestionTarget := func(name string) any { return props(name)["suggest"].(object)["properties"].(object)["target"] }
		if !reflect.DeepEqual(suggestionTarget("tone_profile"), suggestionTarget("tone_guitar")) {
			t.Fatal("suggestions should copy the same target")
		}
		forwarded := inputs["tone_evaluate"]["properties"].(object)["plans"].(object)["items"]
		for _, name := range []string{"tone_match", "tone_match_wav", "tone_di_match"} {
			s := inputs[name]
			if !reflect.DeepEqual(s["$defs"].(object)["plan"], forwarded) {
				t.Errorf("%s should take the same forwarded plans as tone_evaluate", name)
			}
			fields := s["properties"].(object)
			other := fields["target"]
			if name == "tone_match_wav" {
				other = fields["bases"].(object)["items"]
			}
			for _, field := range []any{fields["base"], other} {
				if !reflect.DeepEqual(field, object{"$ref": "#/$defs/plan"}) {
					t.Fatal(name, field)
				}
			}
		}
	}
}

func TestEvaluateEditSchema(t *testing.T) {
	for _, tool := range sessionTools(Options{Stage: true}) {
		s := tool.Input
		props := s["properties"].(object)
		required := []string{"version", "count", "code", "plans"}
		switch tool.Name {
		case "tone_stage":
			if props["edit_id"] != nil || !reflect.DeepEqual(s["required"], required) {
				t.Fatal("staging accepts edits")
			}
		case "tone_evaluate":
			if !reflect.DeepEqual(props["edit_id"], object{"type": "string", "pattern": toneplan.EditIDPattern}) ||
				s["required"] != nil || !reflect.DeepEqual(s["if"], object{"required": []string{"edit_id"}}) ||
				!reflect.DeepEqual(s["else"], object{"required": required}) {
				t.Fatal("missing edit selector")
			}
			for _, key := range append(required, "hints") {
				if s["then"].(object)["properties"].(object)[key] != false {
					t.Fatal(key)
				}
			}
		}
	}
}

func TestAutoTrimHintSchema(t *testing.T) {
	for _, tool := range sessionTools(Options{Stage: true}) {
		if tool.Name == "tone_evaluate" || tool.Name == "tone_stage" {
			h := tool.Input["properties"].(object)["hints"]
			if !reflect.DeepEqual(h, object{"const": []string{toneplan.AutoTrimHint}}) {
				t.Fatal(tool.Name, h)
			}
		}
	}
}

func TestMeasurementOptions(t *testing.T) {
	for _, tool := range sessionTools(Options{DI: true, Guitar: true, Profile: true, Stage: true, Songs: true, SelectedReference: true}) {
		props := tool.Input["properties"].(object)
		want := false
		switch tool.Name {
		case "tone_recommend":
			want = true
			if !reflect.DeepEqual(props["require_mono"], object{"type": "boolean"}) || !reflect.DeepEqual(tool.Input["dependentRequired"].(object)["require_mono"], []string{"heads", "cabs"}) {
				t.Fatal("require_mono needs a pair search")
			}
		case "tone_guide", "tone_similar", "tone_evaluate", "tone_compare", "tone_feedback", "tone_di_evaluate", "tone_match", "tone_di_match", "tone_match_wav":
			want = true
		case "tone_guitar", "tone_profile":
			props = props["suggest"].(object)["properties"].(object)
			want = true
		}
		for name, schema := range map[string]object{
			"tail_ms":        {"type": "integer", "minimum": 0, "maximum": toneplan.MaxTailMS},
			"bpm":            {"type": "integer", "minimum": dsp.MinBPM, "maximum": dsp.MaxBPM},
			"drive_2x":       {"type": "boolean"},
			"auto_nam":       {"type": "boolean"},
			"nam_factor":     {"enum": []int{1, 2, 4}},
			"amp_knob_db":    {"type": "integer", "minimum": -dsp.MaxAmpGainDB, "maximum": dsp.MaxAmpGainDB},
			"amp_level_trim": {"type": "boolean"},
		} {
			if tool.Name == "tone_guide" && !reflect.DeepEqual(tool.Input["dependentRequired"].(object)[name], []string{"amp"}) {
				t.Fatal("missing amp dependency", name)
			}
			got, has := props[name]
			if has != (want || tool.Name == "tone_shape" && name == "auto_nam") || has && !reflect.DeepEqual(got, schema) {
				t.Fatal(tool.Name, name, got)
			}
		}
	}
}

func TestPlayerRankingSchema(t *testing.T) {
	for _, opts := range []Options{{}, {DI: true}, {Guitar: true}, {Profile: true}, {Profile: true, Guitar: true, DI: true}} {
		found := false
		for _, tool := range sessionTools(opts) {
			if tool.Name != "tone_recommend" {
				continue
			}
			found = true
			p := tool.Input["properties"].(object)
			if (p["selection_id"] != nil) != opts.DI || (p["guitar_id"] != nil) != opts.Guitar || (p["use_profile"] != nil) != opts.Profile {
				t.Fatal(opts, p)
			}
		}
		if !found {
			t.Fatal("missing recommendation tool")
		}
	}
}

func TestForwardedStepValidation(t *testing.T) {
	// Summarizing history in discovery must not relax validation.
	for _, step := range []string{
		`{"field":"unknown","delta_db":1}`,
		`{"field":"cleaner","delta_db":-1}`,
		`{"field":"middle_db","delta_db":0}`,
		`{"field":"middle_db","delta_db":1,"extra":1}`,
	} {
		var plan toneplan.PlanSpec
		if toneplan.Decode([]byte(`{"version":2,"steps":[`+step+`]}`), &plan) == nil {
			if _, _, _, _, err := plan.Settings(); err == nil {
				t.Fatal(step)
			}
		}
	}
}

func TestAmpAdjustmentDiscovery(t *testing.T) {
	for _, tool := range sessionTools(Options{DI: true, Guitar: true, Profile: true, SelectedReference: true}) {
		props := tool.Input["properties"].(object)
		if tool.Name == "tone_profile" || tool.Name == "tone_guitar" {
			props = props["suggest"].(object)["properties"].(object)
		}
		check := func(items object, names ...string) {
			t.Helper()
			for _, name := range names {
				if !slices.Contains(items["enum"].([]string), name) {
					t.Fatal(tool.Name, name)
				}
			}
		}
		if lock, ok := props["locked"].(object); ok {
			check(lock["items"].(object), "amp_gain_db", "gain_db", "presence_db", "resonance_db", "drive")
		}
		switch tool.Name {
		case "tone_refine":
			check(props["field"].(object), "amp_gain_db", "gain_db", "presence_db", "resonance_db")
		case "tone_feedback":
			check(props["issues"].(object)["items"].(object), "too_much_amp_gain", "too_little_amp_gain", "too_much_presence", "too_little_presence", "too_much_resonance", "too_little_resonance")
		}
	}
}
