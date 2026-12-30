package main

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/tonemcp"
	"github.com/mopemope/fretty/internal/toneplan"
)

func TestMCPParity(t *testing.T) {
	dir := toneFixture(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	// Use a real duplex stream so a response is required before the next call.
	in, w := io.Pipe()
	out, write := io.Pipe()
	defer out.Close()
	defer w.Close()
	go func() { write.CloseWithError(tonemcp.Serve(in, write, true)) }()
	scan := bufio.NewScanner(out)
	send := func(line string) {
		t.Helper()
		if _, err := fmt.Fprintln(w, line); err != nil {
			t.Fatal(err)
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`)
	if !scan.Scan() || !strings.Contains(scan.Text(), "2025-06-18") {
		t.Fatal(scan.Text(), scan.Err())
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	id := 1
	batchCount := 0
	compare := func(op, input string) toneplan.Result {
		t.Helper()
		id++
		send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"tone_%s","arguments":%s}}`, id, op, input))
		if !scan.Scan() {
			t.Fatal(scan.Err())
		}
		var response struct {
			ID     int `json:"id"`
			Result struct {
				Data    jsontext.Value `json:"structuredContent"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal(scan.Bytes(), &response); err != nil || response.ID != id || strings.Contains(scan.Text(), dir) || strings.Contains(scan.Text(), "private_key") {
			t.Fatal(scan.Text(), err)
		}
		r := response.Result
		if len(r.Content) != 1 || r.Content[0].Type != "text" || r.Content[0].Text != string(r.Data) {
			t.Fatal(scan.Text())
		}
		args := []string{op, "--json"}
		if op == "stage" {
			args = []string{"evaluate", "--json", "--stage"}
		}
		var buf bytes.Buffer
		exit := runTone(args, strings.NewReader(input), &buf)
		var got, want toneplan.Result
		if json.Unmarshal(r.Data, &got) != nil || json.Unmarshal(buf.Bytes(), &want) != nil || r.IsError != (exit != 0) {
			t.Fatal(scan.Text(), buf.String())
		}
		if op == "stage" && exit == 0 {
			if got.Batch == "" || want.Batch == "" || got.Batch == want.Batch {
				t.Fatal("expected independent batches")
			}
			batchCount += 2
			batches, err := toneplan.Batches()
			if err != nil || len(batches) != batchCount {
				t.Fatal(err, batches)
			}
			byID := map[string][]toneplan.PlanSpec{}
			for _, b := range batches {
				byID[b.ID] = b.Plans
			}
			if byID[got.Batch] == nil || !reflect.DeepEqual(byID[got.Batch], byID[want.Batch]) {
				t.Fatal(err, batches)
			}
			want.Batch = got.Batch
		} else if !bytes.Equal(buf.Bytes(), r.Data) {
			t.Fatal(buf.String(), string(r.Data))
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatal(got, want)
		}
		return got
	}
	// Even a syntactically valid NAM may contain private metadata.
	model := filepath.Join(dir, "test.nam")
	raw, err := os.ReadFile(model)
	if err != nil {
		t.Fatal(err)
	}
	meta := []byte(`{"metadata":{"name":"/private_key","modeled_by":"Bearer private_key","license":"https://private_key","source":"https://tone3000.com/tones/x?token=private_key","tags":["/private_key"]},`)
	if err := os.WriteFile(model, append(meta, raw[1:]...), 0600); err != nil {
		t.Fatal(err)
	}
	queue := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "fretty-tone")
	if err := os.Mkdir(queue, 0700); err != nil {
		t.Fatal(err)
	}
	expired := filepath.Join(queue, "ABCDEFGHIJKLMNOPQRSTUVWXYZ.plan")
	if err := os.WriteFile(expired, []byte("expired"), 0600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(expired, past, past); err != nil {
		t.Fatal(err)
	}
	before := snapshotToneFiles(t, dir)
	if r := compare("history", "{}"); r.Code != "ok" || r.Count != 0 {
		t.Fatal(r)
	}
	match := compare("guide", "{}")
	if match.Status != "role_confirmation_required" || match.PlanResult != nil || len(match.Candidates) != 1 || match.Candidates[0].Name != "" {
		t.Fatal(match)
	}
	a := compare("search", `{"kind":"nam"}`)
	if a.Count != 1 || a.Assets[0].Role != "要確認" {
		t.Fatal(a)
	}
	target := compare("target", `{"artist":"架空楽団","song":"空色時計","style":"lead"}`)
	if target.Target == nil || target.Target.Sustain != "long" || target.NextAction != "tone_recommend" {
		t.Fatal(target)
	}
	args, err := json.Marshal(map[string]*toneplan.Target{"target": target.Target})
	if err != nil {
		t.Fatal(err)
	}
	ranked := compare("recommend", string(args))
	if ranked.Count != 1 || ranked.Recommendation == nil || ranked.Recommendation.Matches[0].Asset != a.Assets[0] || ranked.Batch != "" {
		t.Fatal(ranked)
	}
	if m := compare("recommend", strings.TrimSuffix(string(args), "}")+`,"nam_factor":2,"amp_knob_db":1}`); m.Count != 1 || m.Render == nil || m.Recommendation.Matches[0].TruePeak == ranked.Recommendation.Matches[0].TruePeak {
		t.Fatal(m.Code, m.Count)
	}
	ref := a.Assets[0].Ref
	if m := compare("similar", fmt.Sprintf(`{"reference":{"id":%q,"sha256":%q},"auto_nam":true}`, ref.ID, ref.SHA)); m.Similarity == nil || m.Similarity.Reference.AutoNAMDB == nil {
		t.Fatal(m.Code)
	}
	ref.Role = "amp_cab"
	b := toneplan.PlanSpec{Version: 1, Amp: ref}
	edited := dsp.Edit{Gate: dsp.DefaultGate()}
	edited.Blocks[0].InDB = -2
	edited.Master.Middle = 2
	edited.Blocks[0].AmpTone = dsp.AmpTone{Presence: 2, Resonance: -1}
	edited.FX.Drive = dsp.Drive{Enabled: true, GainDB: 6, ToneHz: 4000, TightHz: 80, LevelDB: -6, Mix: 60}
	edited.FX.Tremolo = dsp.Tremolo{Enabled: true, Rate: 4, Depth: 20, Shape: 10}
	edited.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 350, Mix: .16}
	editID, err := toneplan.ShareEdit(b, dsp.Edit{Gate: dsp.DefaultGate()}, edited)
	if err != nil {
		t.Fatal(err)
	}
	editArgs := fmt.Sprintf(`{"edit_id":%q}`, editID)
	measured := compare("evaluate", editArgs)
	if measured.Code != "ok" || measured.PlanResult == nil || measured.Count != 1 || measured.Measurements[0].Settings.Controls.Presence != 2 {
		t.Fatal(measured.Code)
	}
	feedbackArgs := fmt.Sprintf(`{"edit_id":%q,"issues":["harsh"],"locked":["amp_gain_db","delay"]}`, editID)
	adj := compare("feedback", feedbackArgs)
	if adj.Code != "ok" || adj.PlanResult == nil || adj.Count != 3 || len(adj.PlanResult.Plans) != 3 {
		t.Fatal(adj)
	}
	for i, plan := range adj.PlanResult.Plans {
		if plan.Gain != -2 || plan.Middle != 2 || plan.Treble != -i || plan.FX == nil || plan.FX.FX != edited.FX {
			t.Fatal(plan)
		}
	}
	if r := compare("feedback", strings.Replace(feedbackArgs, "harsh", "too_much_delay", 1)); r.Code != "locked_control" || r.PlanResult != nil {
		t.Fatal(r)
	}
	if err := toneplan.ClearEdit(); err != nil {
		t.Fatal(err)
	}
	if r := compare("evaluate", editArgs); r.Code != "edit_unavailable" || r.PlanResult != nil {
		t.Fatal(r.Code)
	}
	if r := compare("feedback", feedbackArgs); r.Code != "edit_unavailable" || r.PlanResult != nil {
		t.Fatal(r)
	}
	trimRequest, err := json.Marshal(map[string]any{"base": b, "field": "amp_gain_db", "deltas_db": []int{-1}})
	if err != nil {
		t.Fatal(err)
	}
	trim := compare("refine", string(trimRequest))
	if trim.Code != "ok" || len(trim.Hints) != 1 || trim.Hints[0] != toneplan.AutoTrimHint {
		t.Fatal(trim)
	}
	trimData, err := json.Marshal(trim)
	if err != nil {
		t.Fatal(err)
	}
	if eval := compare("evaluate", string(trimData)); eval.Code != "ok" || !strings.Contains(strings.Join(eval.Hints, " "), "Auto NAM") {
		t.Fatal(eval)
	}
	low, high := b, b
	low.Bass = -2
	high.Treble = -2
	request, err := json.Marshal(map[string]any{"plans": []toneplan.PlanSpec{b, low, high}})
	if err != nil {
		t.Fatal(err)
	}
	plans := compare("plan", string(request))
	if len(plans.Plans) != 3 || plans.Plans[0].Reason != "基準" || len(plans.Plans[0].Warnings) != 1 || plans.Plans[0].Warnings[0] != "収録用途は申告値。音量と音質は別に確認してください" {
		t.Fatal(plans)
	}
	selection := fmt.Sprintf(`{"amp":{"id":%q,"sha256":%q,"role":"amp_cab"}}`, ref.ID, ref.SHA)
	guided := compare("guide", strings.TrimSuffix(selection, "}")+`,"target":{"style":"metal","middle":"forward","treble":"smooth"}}`)
	if guided.PlanResult == nil || len(guided.Measurements) != 3 || guided.Measurements[2].TargetCheck == nil || guided.Measurements[2].TargetCheck.Treble != "aligned" || guided.Batch != "" {
		t.Fatal(guided)
	}
	targeted, err := json.Marshal(guided.PlanResult)
	if err != nil {
		t.Fatal(err)
	}
	if evaluated := compare("evaluate", string(targeted)); evaluated.Code != "ok" || !reflect.DeepEqual(evaluated.Plans, guided.PlanResult.Plans) {
		t.Fatal(evaluated)
	}
	if m := compare("guide", strings.TrimSuffix(selection, "}")+`,"tail_ms":20}`); m.PlanResult == nil || len(m.Measurements) != 3 || m.Measurements[0].Tail == nil {
		t.Fatal(m.Code)
	}
	g := compare("guide", selection)
	if g.Status != "ready" || !reflect.DeepEqual(g.PlanResult, &plans) {
		t.Fatal(g)
	}
	wrapper, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"evaluate", "stage"} {
		if compare(op, string(wrapper)).Code != "invalid_request" {
			t.Fatal("accepted guide wrapper")
		}
	}
	data, err := json.Marshal(g.PlanResult)
	if err != nil || plans.Count != 3 {
		t.Fatal(plans, err)
	}
	if r := compare("evaluate", string(data)); r.Count != 3 || r.Batch != "" || len(r.Measurements) != 3 {
		t.Fatal(r)
	}
	if r := compare("refine", `{"batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":1,"field":"bass_db","deltas_db":[1]}`); r.Code != "base_unavailable" {
		t.Fatal(r)
	}
	base, err := json.Marshal(plans.Plans[1])
	if err != nil {
		t.Fatal(err)
	}
	fx := compare("fx", fmt.Sprintf(`{"base":%s,"variants":[{"drive":{"enabled":true,"gain_db":6,"tone_hz":5000,"tight_hz":100,"level_db":-6,"mix_percent":60},"tremolo":{"enabled":true,"rate_hz":4,"depth_percent":20},"delay":{"enabled":true,"time_ms":380,"feedback":0.25,"mix":0.18}}]}`, base))
	if fx.Count != 2 || fx.Plans[1].Version != 4 || fx.Plans[1].FX.Delay.TimeMS != 380 || fx.Batch != "" {
		t.Fatal(fx)
	}
	fxData, err := json.Marshal(fx)
	if err != nil {
		t.Fatal(err)
	}
	hq := strings.Replace(string(fxData), "{", `{"nam_factor":4,"amp_knob_db":3,"amp_level_trim":true,"auto_nam":true,"drive_2x":true,"bpm":96,"tail_ms":2000,`, 1)
	eval := compare("evaluate", hq)
	if eval.EffectiveRender == nil || *eval.EffectiveRender != (toneplan.EffectiveRender{NAMFactor: 4, AmpKnobDB: 3, AmpLevelTrim: true, AmpLevelTrimDB: -1.5, AutoNAM: true, Drive2x: true, BPM: 96, TailMS: 2000}) {
		t.Fatal(eval.EffectiveRender)
	}
	if eval.Measurements[1].OversampleDelayFrames == nil || *eval.Measurements[1].OversampleDelayFrames != 96 {
		t.Fatal("combined Drive and NAM latency")
	}
	if eval.Render == nil || eval.Render.AutoNAM == nil || !*eval.Render.AutoNAM || eval.Measurements[0].InputTrim == "" || eval.Render.Drive2x == nil || !*eval.Render.Drive2x || eval.Count != 2 || eval.Render.BPM == nil || *eval.Render.BPM != 96 || eval.Measurements[1].DelayFrames != 380*48 || eval.Render.TailMS == nil || *eval.Render.TailMS != 2000 || eval.Measurements[1].Tail == nil {
		t.Fatal(eval)
	}
	if stage := compare("stage", hq); stage.Code != "invalid_request" || stage.Batch != "" {
		t.Fatal(stage)
	}
	if eval := compare("evaluate", string(fxData)); eval.Render != nil || eval.EffectiveRender != nil || eval.Count != 2 || eval.Measurements[1].Settings.FX.Delay.Mix != .18 || eval.Measurements[1].Settings.FX.Drive.TightHz != 100 || eval.Measurements[1].Settings.FX.Tremolo.Depth != 20 || eval.Measurements[0].Left == eval.Measurements[1].Left {
		t.Fatal(eval)
	}
	// A forwarded plan is still validated, including fields omitted from
	// the compact tools/list descriptions.
	for _, op := range []string{"evaluate", "stage"} {
		invalid := strings.Replace(string(fxData), `"tight_hz":100`, `"tight_hz":59`, 1)
		if x := compare(op, invalid); x.Code != "invalid_request" || x.Batch != "" {
			t.Fatal(op, x)
		}
	}
	wet, err := json.Marshal(fx.Plans[1])
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"match", "fx"} {
		request := func(plan string) string {
			if op == "match" {
				return fmt.Sprintf(`{"base":%s,"target":%s,"nam_factor":2,"drive_2x":true}`, plan, wet)
			}
			return fmt.Sprintf(`{"base":%s,"variants":[{}]}`, plan)
		}
		r := compare(op, request(string(wet)))
		if op == "match" && (r.EffectiveRender == nil || r.EffectiveRender.NAMFactor != 2 || r.Match == nil || r.Match.AfterRender.OversampleDelayFrames == nil || *r.Match.AfterRender.OversampleDelayFrames != 96) {
			t.Fatal(r.Code, r.Match)
		}
		if r.Code != "ok" {
			t.Fatal(op, r.Code)
		}
		for _, bad := range []string{`"tight_hz":59`, `"unknown_hz":100`} {
			invalid := strings.Replace(string(wet), `"tight_hz":100`, bad, 1)
			if r := compare(op, request(invalid)); r.Code != "invalid_request" || r.PlanResult != nil || r.Batch != "" {
				t.Fatal(op, bad, r.Code)
			}
		}
	}
	edit := fmt.Sprintf(`{"base":%s,"field":"middle_db","deltas_db":[1,2]}`, base)
	refined := compare("refine", edit)
	if refined.Count != 3 || !reflect.DeepEqual(refined.Plans[0], plans.Plans[1]) {
		t.Fatal(refined)
	}
	shape := fmt.Sprintf(`{"base":%s,"goal":"warmer","amounts_db":[1,3]}`, base)
	shaped := compare("shape", shape)
	if shaped.Count != 3 || !reflect.DeepEqual(shaped.Plans[0], plans.Plans[1]) || shaped.Batch != "" {
		t.Fatal(shaped)
	}
	shapeData, err := json.Marshal(shaped)
	if err != nil {
		t.Fatal(err)
	}
	if r := compare("evaluate", string(shapeData)); len(r.Measurements) != 3 || r.Measurements[2].Relative == nil ||
		r.Measurements[2].Relative.Reference != 1 || r.Measurements[2].Settings.Middle != 3 || r.Measurements[2].Settings.Treble != -3 {
		t.Fatal(r)
	}
	next, err := json.Marshal(refined)
	if err != nil {
		t.Fatal(err)
	}
	if r := compare("evaluate", string(next)); r.Count != 3 || r.Measurements[0].Left == r.Measurements[1].Left {
		t.Fatal(r)
	}
	// A valid individual plan can still be unrelated to the selected control.
	for _, bad := range []string{
		strings.Replace(string(next), `"bass_db":-2`, `"bass_db":-1`, 1),
		strings.Replace(string(next), `"bass_db":-2`, `"bass_db":-3`, 2),
	} {
		for _, op := range []string{"evaluate", "stage"} {
			if r := compare(op, bad); r.Code != "invalid_request" || r.Batch != "" || r.Count != 0 {
				t.Fatal("accepted a changed control", op, r.Code)
			}
		}
	}
	if !reflect.DeepEqual(before, snapshotToneFiles(t, dir)) {
		t.Fatal("read-only operations changed local files")
	}
	if result := compare("stage", string(data)); result.Batch == "" || result.Measurements[0].Slot != 1 {
		t.Fatal(result)
	}
	staged := compare("stage", string(next))
	other := compare("stage", string(shapeData))
	if other.Batch == "" || other.Measurements[2].Slot != 3 {
		t.Fatal(other)
	}
	before = snapshotToneFiles(t, dir)
	recents := compare("history", `{"limit":8}`)
	if recents.Count != batchCount || len(recents.History) != batchCount {
		t.Fatal(recents)
	}
	picks := fmt.Sprintf(`{"picks":[{"batch":%q,"stage_slot":2},{"batch":%q,"stage_slot":3}],"focus":"soft"}`, staged.Batch, other.Batch)
	pair := compare("compare", picks)
	if pair.Code != "ok" || pair.Batch != "" || pair.PlanResult == nil || len(pair.Measurements) != 2 ||
		pair.Measurements[0].Settings.Middle != 1 || pair.Measurements[1].Settings.Treble != -3 ||
		len(pair.Measurements[1].Sections) != 1 || pair.Measurements[1].Sections[0].Name != "soft" {
		t.Fatal(pair)
	}
	full, err := json.Marshal(pair)
	if err != nil || compare("stage", string(full)).Code != "invalid_request" {
		t.Fatal("accepted the full compare wrapper", err)
	}
	if !reflect.DeepEqual(before, snapshotToneFiles(t, dir)) {
		t.Fatal("history or comparison changed local files")
	}
	again := fmt.Sprintf(`{"batch":%q,"stage_slot":2,"field":"treble_db","deltas_db":[-1]}`, staged.Batch)
	round := compare("refine", again)
	if round.Count != 2 || !reflect.DeepEqual(round.Plans[0], refined.Plans[1]) {
		t.Fatal(round)
	}
	direct, err := json.Marshal(toneplan.Refinement{Base: &refined.Plans[1], Field: "treble_db", Deltas: []int{-1}})
	if err != nil {
		t.Fatal(err)
	}
	if r := compare("refine", string(direct)); !reflect.DeepEqual(r, round) {
		t.Fatal("batch and direct refinement differ", r, round)
	}
	second, err := json.Marshal(round)
	if err != nil {
		t.Fatal(err)
	}
	if r := compare("evaluate", string(second)); r.Code != "ok" || len(r.Measurements) != 2 {
		t.Fatal(r)
	}
	if r := compare("refine", strings.Replace(again, staged.Batch, "/private_key", 1)); r.Code != "invalid_request" {
		t.Fatal(r)
	}
	for _, bad := range []string{
		strings.Replace(again, `"batch":`, `"base":`+string(base)+`,"batch":`, 1),
		strings.Replace(again, `"stage_slot":2,`, "", 1),
		strings.Replace(again, fmt.Sprintf(`"batch":%q,`, staged.Batch), "", 1),
		strings.Replace(edit, "middle_db", "private_key", 1),
		strings.Replace(edit, "[1,2]", "[1,null]", 1),
		strings.Replace(edit, "[1,2]", "[1,1]", 1),
		strings.Replace(edit, `"base":`, `"stage_slot":2,"base":`, 1),
		strings.Replace(again, `"stage_slot":2`, `"stage_slot":0`, 1),
		strings.Replace(edit, `"base":{`, `"base":{"file":"/private_key",`, 1),
	} {
		if r := compare("refine", bad); r.Code != "invalid_request" {
			t.Fatal(r)
		}
	}
	id++
	send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"tone_prepare","arguments":%s}}`, id, selection))
	var prepared struct {
		Result struct {
			Data toneplan.Result `json:"structuredContent"`
		} `json:"result"`
	}
	if !scan.Scan() || json.Unmarshal(scan.Bytes(), &prepared) != nil {
		t.Fatal(scan.Text())
	}
	got := prepared.Result.Data
	batchCount++
	if got.Batch == "" || got.Batch != toneplan.LatestBatchID() || len(got.Measurements) != 3 || got.Measurements[0].Slot != 1 || !reflect.DeepEqual(got.Plans, plans.Plans) {
		t.Fatal(got)
	}
	if err := os.Chmod(queue, 0755); err != nil {
		t.Fatal(err)
	}
	if r := compare("refine", again); r.Code != "base_unavailable" {
		t.Fatal(r)
	}
	if r := compare("stage", string(data)); r.Code != "handoff_failed" || r.Batch != "" {
		t.Fatal(r)
	}
	if err := os.Chmod(queue, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"null", "[]", `{"query":"` + strings.Repeat("x", toneplan.MaxJSON) + `"}`, `{"query":null}`,
		`{"path":"/private_key"}`, `{"url":"https://private_key"}`, `{"command":"private_key"}`,
		`{"input_device":"private_key"}`, `{"rig":{"blocks":[]}}`, `{"stage":true}`, `{"output":"private_key"}`,
	} {
		for _, op := range []string{"guide", "search", "plan", "refine", "shape", "history", "compare", "evaluate", "stage"} {
			if r := compare(op, bad); r.Code != "invalid_request" {
				t.Fatal(r)
			}
		}
	}
	if r := compare("search", `{"query":"absent"}`); r.Count != 0 || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	if bad := compare("plan", strings.Replace(string(request), `"bass_db":-2`, `"bass_db":null`, 1)); bad.Code != "invalid_request" {
		t.Fatal(bad)
	}
	if bad := compare("plan", strings.Replace(string(request), `"role":"amp_cab"`, `"role":"要確認"`, 1)); bad.Code != "role_confirmation_required" {
		t.Fatal(bad)
	}
	if bad := compare("plan", strings.Replace(string(request), `"bass_db":-2`, `"file":"/private_key"`, 1)); bad.Code != "invalid_request" {
		t.Fatal(bad)
	}
	if err := os.WriteFile(filepath.Join(dir, "test.nam"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("guide", selection); r.Status != "asset_missing_or_changed" || r.PlanResult != nil {
		t.Fatal(r)
	}
	if r := compare("refine", again); r.Code != "asset_missing_or_changed" {
		t.Fatal(r)
	}
	if r := compare("shape", shape); r.Code != "asset_missing_or_changed" {
		t.Fatal(r)
	}
	if r := compare("compare", picks); r.Code != "asset_missing_or_changed" || r.PlanResult != nil {
		t.Fatal(r)
	}
	if r := compare("evaluate", string(data)); r.Code != "asset_missing_or_changed" {
		t.Fatal(r)
	}
	if r := compare("stage", string(data)); r.Code != "asset_missing_or_changed" {
		t.Fatal(r)
	}
	if batches, err := toneplan.Batches(); err != nil || len(batches) != batchCount {
		t.Fatal("rejected tools wrote to cache", err)
	}
	configPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "fretty", "config.toml")
	original, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("invalid = private_key"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("guide", "{}"); r.Status != "config_error" {
		t.Fatal(r)
	}
	if r := compare("search", "{}"); r.Code != "config_error" {
		t.Fatal(r)
	}
	badDir := filepath.Join(t.TempDir(), "private_key")
	if err := os.WriteFile(badDir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, bytes.Replace(original, []byte(dir), []byte(badDir), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("search", "{}"); r.Code != "library_error" {
		t.Fatal(r)
	}
	link := filepath.Join(t.TempDir(), "private_key")
	if err := os.Symlink(filepath.Dir(dir), link); err != nil {
		t.Fatal(err)
	}
	indirect := filepath.Join(link, filepath.Base(dir))
	if err := os.WriteFile(model, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, bytes.Replace(original, []byte(dir), []byte(indirect), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("search", "{}"); r.Code != "library_error" || len(r.Assets) != 0 {
		t.Fatal(r)
	}
	if r := compare("guide", "{}"); r.Status != "library_error" {
		t.Fatal(r)
	}
	w.Close()
	if scan.Scan() || scan.Err() != nil {
		t.Fatal(scan.Text(), scan.Err())
	}
}

func TestMCPFlags(t *testing.T) {
	for _, args := range [][]string{{"mcp"}, {"mcp", "--http"}, {"mcp", "--stdio", "--allow-songs", "--allow-songs"}, {"mcp", "--stdio", "--file", "/private_key"}, {"mcp", "--stdio", "--import"}} {
		var out, err bytes.Buffer
		if run(args, &out, &err) != 2 || out.Len() != 0 || strings.Contains(err.String(), "private_key") {
			t.Fatal(args, out.String(), err.String())
		}
	}
}

func snapshotToneFiles(t *testing.T, models string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, root := range []string{models, os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_CACHE_HOME")} {
		err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			files[path] = info.Mode().String() + info.ModTime().String()
			if e.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			files[path] += string(data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestMCPReportsInputError(t *testing.T) {
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	stdin := os.Stdin
	os.Stdin = in
	defer func() { os.Stdin = stdin }()
	go func() {
		// A line over the 32 KiB limit ends the session.
		fmt.Fprintln(w, strings.Repeat("x", 40<<10))
		w.Close()
	}()
	var out, stderr bytes.Buffer
	if code := run([]string{"mcp", "--stdio"}, &out, &stderr); code != 1 || out.Len() != 0 || !strings.HasPrefix(stderr.String(), "mcp: ") {
		t.Fatalf("code=%d out=%q stderr=%q", code, out.String(), stderr.String())
	}
}

func TestSongMCP(t *testing.T) {
	toneFixture(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for _, enabled := range []bool{false, true} {
		in, w := io.Pipe()
		out, write := io.Pipe()
		defer w.Close()
		defer out.Close()
		go func() { write.CloseWithError(tonemcp.ServeWithOptions(in, write, tonemcp.Options{Songs: enabled})) }()
		scan := bufio.NewScanner(out)
		send := func(line string) string {
			t.Helper()
			if _, err := fmt.Fprintln(w, line); err != nil || !scan.Scan() {
				t.Fatal(err, scan.Err())
			}
			return scan.Text()
		}
		init := send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`)
		if strings.Contains(init, "tone_song_find") != enabled {
			t.Fatal(init)
		}
		fmt.Fprintln(w, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
		var list struct {
			Result struct {
				Tools []struct {
					Name        string          `json:"name"`
					Annotations map[string]bool `json:"annotations"`
				} `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)), &list); err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, tool := range list.Result.Tools {
			if strings.HasPrefix(tool.Name, "tone_song_") {
				names[tool.Name] = tool.Annotations["readOnlyHint"]
				if tool.Annotations["destructiveHint"] == tool.Annotations["readOnlyHint"] {
					t.Fatal(tool)
				}
			}
		}
		call := func(op string, args any) toneplan.Result {
			t.Helper()
			b, err := json.Marshal(args)
			if err != nil {
				t.Fatal(err)
			}
			raw := send(fmt.Sprintf(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tone_%s","arguments":%s}}`, op, b))
			if !enabled {
				if !strings.Contains(raw, "Unknown tool") {
					t.Fatal(raw)
				}
				return toneplan.Result{}
			}
			var reply struct {
				Result struct {
					Data toneplan.Result `json:"structuredContent"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Result.Data.Code != "ok" {
				t.Fatal(raw, err)
			}
			return reply.Result.Data
		}
		if !enabled {
			if len(names) != 0 {
				t.Fatal(names)
			}
			for _, op := range []string{"song_save", "song_find", "song_load", "song_delete"} {
				call(op, struct{}{})
			}
			continue
		}
		if !reflect.DeepEqual(names, map[string]bool{"tone_song_find": true, "tone_song_load": true, "tone_song_save": false, "tone_song_delete": false}) {
			t.Fatal(names)
		}
		amp := call("search", struct{}{}).Assets[0].Ref
		amp.Role = "amp_cab"
		saved := call("song_save", map[string]any{"song": "空色時計", "section": "solo", "base": toneplan.PlanSpec{Version: 3, Amp: amp, Middle: 2}})
		found := call("song_find", map[string]string{"song": "時計"})
		if saved.Count != 1 || !reflect.DeepEqual(saved, found) {
			t.Fatal(saved, found)
		}
		id := map[string]string{"revision": saved.Songs[0].Revision}
		loaded := call("song_load", id)
		if loaded.PlanResult == nil || call("evaluate", loaded.PlanResult).Measurements[0].Settings.Middle != 2 {
			t.Fatal(loaded)
		}
		var cli bytes.Buffer
		b, _ := json.Marshal(id)
		if runTone([]string{"song_load", "--json"}, bytes.NewReader(b), &cli) != 0 {
			t.Fatal(cli.String())
		}
		want, _ := json.Marshal(loaded)
		if !bytes.Equal(cli.Bytes(), want) {
			t.Fatal(cli.String())
		}
		call("song_delete", id)
		if r := call("song_find", struct{}{}); r.Count != 0 {
			t.Fatal(r)
		}
	}
}
