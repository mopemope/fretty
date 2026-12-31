package diagnostics

import (
	"encoding/json"
	"testing"
	"time"
)

func TestFrameLoadValidation(t *testing.T) {
	const ms = time.Millisecond
	r := report{ui: "line", source: "input", states: &states{unmuted: load{min: 48, max: 96, count: 101, over: 1, total: 55 * ms, peak: 2 * ms}}}
	if !r.validFrames() {
		t.Fatal("legacy report")
	}
	a := FrameLoad{Frames: 48, Count: 100, P99: ms / 2, Peak: 2 * ms, Over: 1}
	b := FrameLoad{Frames: 96, Count: 1, P99: ms, Peak: ms}
	r.frames = []FrameLoad{a, b}
	if !r.validFrames() {
		t.Fatal("valid report")
	}
	for _, edit := range []func(*FrameLoad){
		func(f *FrameLoad) { f.Muted = true },
		func(f *FrameLoad) { f.Frames = 96 },
		func(f *FrameLoad) { f.Frames = 0 },
		func(f *FrameLoad) { f.Frames = 49 },
		func(f *FrameLoad) { f.Count = ^uint64(0) },
		func(f *FrameLoad) { f.Over = 0 },
		func(f *FrameLoad) { f.P99 = ms + 1 },
		func(f *FrameLoad) { f.Peak = ms },
	} {
		r.frames[0] = a
		edit(&r.frames[0])
		if r.validFrames() {
			t.Fatal("accepted", r.frames)
		}
	}
	for _, raw := range []string{`{}`, `{"frames":1,"frames":48,"muted":false,"callbacks":1,"go_max_ns":1,"go_p99_ns":1,"go_over_budget":0}`, `{"frames":48,"muted":null,"callbacks":1,"go_max_ns":1,"go_p99_ns":1,"go_over_budget":0}`} {
		if json.Unmarshal([]byte(raw), new(FrameLoad)) == nil {
			t.Fatal(raw)
		}
	}
}
