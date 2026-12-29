package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestTransitionBudget(t *testing.T) {
	b := fadeBudget{period: 100}
	for range 990 {
		if !b.accept(50) {
			t.Fatal("half period")
		}
	}
	for range 10 {
		if !b.accept(100) {
			t.Fatal("p99 boundary")
		}
	}
	if b.accept(51) {
		t.Fatal("p99 over budget")
	}
	b.slow = 0
	if b.accept(101) {
		t.Fatal("missed deadline")
	}
}

func TestTransitionUnevaluated(t *testing.T) {
	spec := testRig(t, 1, 1)
	p := config.Preset{Rig: &spec}
	ready, err := library.Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := newRoute(2, 0, 128, prepared(t, spec))
	r.active.Load().SetMuted(false)
	if fade, err := r.evaluate(t.Context(), p, ready); err != nil || fade != nil {
		t.Fatal("unhashed input")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if fade, err := r.evaluate(ctx, ready.Preset, ready); err != nil || fade != nil {
		t.Fatal("cancelled")
	}
	ready.Preset.Rig.Blocks[0].SHA256 = "bad"
	if fade, err := r.evaluate(t.Context(), ready.Preset, ready); err != nil || fade != nil || r.pending.Load() != nil || !ready.Mono.Muted() {
		t.Fatal("stale files")
	}
}

func TestTransitionMix(t *testing.T) {
	for _, gain := range []float32{1, -1} {
		spec := testRig(t, 1, gain)
		spec.Blocks = spec.Blocks[1:]
		r, _ := newBypassRoute(1, 0, 512)
		old := r.active.Load()
		old.SetMuted(false)
		old.ToggleTuner()
		old.ToggleTuner()
		next := prepared(t, spec)
		poll := r.startFade(t.Context(), old, next)
		if poll == nil || r.startFade(t.Context(), old, &dsp.Mono{}) != nil {
			t.Fatal("admission")
		}
		r.pending.Load().deadline = time.Second
		in, out := bytes.Repeat(pcm(.25), 512), make([]byte, 512*8)
		for block := range 2 {
			r.data(out, in, 512)
			for i := range 512 {
				pos := min(960, 512*block+i+1)
				want := float32(.25 * (1 + (float64(gain)-1)*float64(pos)/960))
				left, right := binary.NativeEndian.Uint32(out[i*8:]), binary.NativeEndian.Uint32(out[i*8+4:])
				if left != right || math.Float32frombits(left) != want {
					t.Fatalf("block %d sample %d: %v want %v", block, i, math.Float32frombits(left), want)
				}
			}
			if done, applied := poll(); done != (block == 1) || applied != done {
				t.Fatal("ack", done, applied)
			}
		}
		if peaks := next.TakePeaks(); peaks != (dsp.Peaks{Input: .25, Output: .25}) {
			t.Fatal("missing transition peaks", peaks)
		}
		if r.active.Load() != next || next.Generation() <= old.Generation() || r.pending.Load() != nil {
			t.Fatal("generation")
		}
		old.SetMuted(true)
		r.data(out, in, 512)
		if !bytes.Equal(out, bytes.Repeat(pcm(.25*gain, .25*gain), 512)) {
			t.Fatal("retired controls")
		}
	}
}

func TestTransitionFallback(t *testing.T) {
	for _, reason := range []string{"short", "overrun", "mute-old", "mute-new", "fault", "stop"} {
		t.Run(reason, func(t *testing.T) {
			r, _ := newBypassRoute(1, 0, 128)
			old := r.active.Load()
			old.SetMuted(false)
			old.SetRockDrums(137)
			next, err := dsp.NewNAM([]byte(doubleGainModel))
			if err != nil {
				t.Fatal(err)
			}
			poll := r.startFade(t.Context(), old, next)
			n, x := 128, float32(.25)
			switch reason {
			case "short":
				n--
			case "overrun":
				r.pending.Load().deadline = -1
			case "mute-old":
				old.SetMuted(true)
			case "mute-new":
				next.SetMuted(true)
			case "fault":
				x = math.MaxFloat32
			case "stop":
				r.stopped.Store(true)
			}
			out := bytes.Repeat([]byte{255}, n*8)
			r.data(out, bytes.Repeat(pcm(x), n), uint32(n))
			done, applied := poll()
			if !bytes.Equal(out, make([]byte, len(out))) || applied || r.active.Load() != old {
				t.Fatal("unsafe output")
			}
			if reason == "fault" && r.fault.Load() != faultInference {
				t.Fatal("fault not latched")
			}
			if !r.halted() && (!done || !old.Muted() || !next.Muted()) {
				t.Fatal("missing fallback")
			}
		})
	}
}

func TestTransitionAllocs(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 128)
	r.active.Load().SetMuted(false)
	r.active.Load().SetRockDrums(137)
	next := &dsp.Mono{}
	next.SetMuted(false)
	c := r.candidate(next)
	c.deadline = time.Second
	r.pending.Store(c)
	in, out := bytes.Repeat(pcm(.25), 128), make([]byte, 128*8)
	if n := testing.AllocsPerRun(100, func() { c.pos = 0; r.data(out, in, 128) }); n != 0 || c.pos != 128 {
		t.Fatal(n, c.pos)
	}
}

// Admission is host-dependent. Report actual decisions without making
// CI success depend on the load of the machine running the tests.
func BenchmarkTransitionAdmission(b *testing.B) {
	for _, tc := range overlapCases {
		b.Run(tc.name, func(b *testing.B) {
			spec := tc.rig(b)
			preset, err := library.Pin(config.Preset{Rig: &spec})
			if err != nil {
				b.Fatal(err)
			}
			r, err := newRoute(2, 0, 128, prepared(b, spec))
			if err != nil {
				b.Fatal(err)
			}
			count := 0
			for b.Loop() {
				pass, err := r.withinBudget(b.Context(), preset, preset, 0, new(dsp.RigBuilder))
				if err != nil {
					b.Fatal(err)
				}
				if pass == admitted {
					count++
				}
			}
			b.ReportMetric(float64(count), "admitted")
		})
	}
}

func TestTransitionRejectsNonFiniteProbe(t *testing.T) {
	// Each isolated impulse is finite. Adjacent sine samples overflow
	// when summed by this synthetic linear model.
	spec := testRig(t, 1, 1)
	from, err := library.Prepare(config.Preset{Rig: &spec})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := newRoute(1, 0, 128, from.Mono)
	from.Mono.SetMuted(false)
	path := t.TempDir() + "/overflow.nam"
	model := `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":8,"bias":false},"weights":[3e38,3e38,3e38,3e38,3e38,3e38,3e38,3e38]}`
	if err := os.WriteFile(path, []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	spec.Blocks = spec.Blocks[:1]
	spec.Blocks[0].File = path
	next, err := library.Prepare(config.Preset{Rig: &spec})
	if err != nil {
		t.Fatal(err)
	}
	fade, err := r.evaluate(t.Context(), from.Preset, next)
	if err == nil || fade != nil || r.halted() || from.Mono.Muted() || !next.Mono.Muted() {
		t.Fatal("fault allowed restart or disturbed live route")
	}
}

func TestTransitionMixerDelay(t *testing.T) {
	b := testRig(t, 1, 1).Blocks[1]
	l, r := b, b
	l.ID, l.Branch = "l", "left"
	r.ID, r.Branch = "r", "right"
	const delay = 4799
	spec := dsp.Rig{Blocks: []dsp.Block{l, r}, Mixer: &dsp.Mixer{Left: dsp.Lane{Pan: -100, DelaySamples: 7}, Right: dsp.Lane{Pan: 100, DelaySamples: delay}}}
	route, err := newBypassRoute(1, 0, 128)
	if err != nil {
		t.Fatal(err)
	}
	old := route.active.Load()
	old.SetMuted(false)
	poll := route.startFade(t.Context(), old, prepared(t, spec))
	if poll == nil {
		t.Fatal("admission")
	}
	route.pending.Load().deadline = time.Second
	in := bytes.Repeat(pcm(.25), 128)
	want := bytes.Repeat(pcm(.25, .25), 128)
	out := make([]byte, len(want))
	for i := 0; i < delay+overlapSamples; i += 128 {
		route.data(out, in, 128)
		if !bytes.Equal(out, want) {
			t.Fatal("gap at block", i)
		}
		if done, applied := poll(); done != (i+128 >= delay+overlapSamples) || applied != done {
			t.Fatal("ack", i, done, applied)
		}
	}
}

// Compare both output channels to an uninterrupted stream, including the
// crossfade, fractional beat boundaries and voices still ringing at handoff.
func TestTransitionRhythm(t *testing.T) {
	for _, mode := range []string{"click", "drums", "count-in", "deep-train"} {
		t.Run(mode, func(t *testing.T) {
			const n = 128
			// Equal one-tap stereo Rigs isolate any change in the accompaniment
			// while still processing a nonzero guitar signal on both paths.
			spec := stereoRig(t, 1, -1)
			newStream := func() *route {
				r, err := newRoute(1, 0, n, prepared(t, spec))
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			r, ref := newStream(), newStream()
			for _, m := range []*dsp.Mono{r.active.Load(), ref.active.Load()} {
				m.SetMuted(false)
				m.SetRhythmGains(-11, -19)
				if mode == "click" {
					m.SetMetronome(173)
				} else if mode == "deep-train" {
					m.SetDrumKit(173, dsp.Train, dsp.KitDeep, false)
				} else {
					m.SetDrums(173, dsp.Rock16, mode == "count-in")
				}
			}
			in, out, want := bytes.Repeat(pcm(.125), n), make([]byte, n*8), make([]byte, n*8)
			switches := 0
			for block := range 720 {
				if block == 1 || block == 126 || block == 517 {
					next := prepared(t, spec)
					if r.startFade(t.Context(), r.active.Load(), next) == nil {
						t.Fatal("start")
					}
					r.pending.Load().deadline = time.Second
					switches++
				}
				r.data(out, in, n)
				ref.data(want, in, n)
				a, b := r.active.Load(), ref.active.Load()
				if !bytes.Equal(out, want) || a.RhythmPosition() != b.RhythmPosition() {
					t.Fatalf("block %d beat %d/%d count-in %t/%t", block, a.ClickBeat(), b.ClickBeat(), a.CountingIn(), b.CountingIn())
				}
			}
			if r.completed.Load() != uint64(switches) || r.active.Load().ClickBeat() == 0 {
				t.Fatal("missing handoff")
			}
		})
	}
}

func TestOversampleBurstBudget(t *testing.T) {
	for _, tc := range []struct {
		name   string
		guard  bool
		blocks []time.Duration
		want   bool
	}{
		{"1x unchanged", false, []time.Duration{81, 99}, true},
		{"exact threshold", true, []time.Duration{80, 80, 80}, true},
		{"isolated spikes", true, []time.Duration{81, 80, 100}, true},
		{"adjacent spikes", true, []time.Duration{79, 81, 99}, false},
		{"deadline", true, []time.Duration{101}, false},
		{"p99", true, []time.Duration{51, 51, 51, 51, 51, 51, 51, 51, 51, 51, 51}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limit := fadeBudget{period: 100, guard2x: tc.guard}
			for i, n := range tc.blocks {
				if got := limit.accept(n); got != (tc.want || i+1 < len(tc.blocks)) {
					t.Fatalf("block %d accepted=%v", i, got)
				}
			}
		})
	}
}

func TestTransitionYieldCancellation(t *testing.T) {
	a, b := &dsp.Mono{}, &dsp.Mono{}
	r, err := newRoute(2, 0, 128, a)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	yields := 0
	pass, err := r.runBudget(ctx, b, r.halted, func() {
		yields++
		cancel()
	})
	if err != nil || pass || yields != 1 {
		t.Fatalf("pass=%t err=%v yields=%d", pass, err, yields)
	}
}

func TestTransitionQuickSwitch(t *testing.T) {
	spec := stereoRig(t, 1, 1)
	spec.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 350, Sync: "1/8.", Mix: 1, KeepDry: true, QuickSwitch: true}
	r, _ := newBypassRoute(1, 0, 128)
	old := r.active.Load()
	old.SetMuted(false)
	old.SetDelayTempo(100)
	next := prepared(t, spec)
	poll := r.startFade(t.Context(), old, next)
	const delay = 21600
	if poll == nil || next.WarmupSamples() != delay || next.SwitchWarmupSamples() != 0 {
		t.Fatal("wrong preflight or fade warmup")
	}
	r.pending.Load().deadline = time.Second
	in := bytes.Repeat(pcm(.25), 128)
	out := make([]byte, 128*8)
	for i := 0; i < delay+128; i += 128 {
		r.data(out, in, 128)
		for j := range 128 {
			want := float32(.25)
			if i+j >= delay {
				want = .5
			}
			if !bytes.Equal(out[j*8:(j+1)*8], pcm(want, want)) {
				t.Fatal("gap or misplaced repeat", i+j)
			}
		}
		if done, applied := poll(); done != (i+128 >= overlapSamples) || applied != done {
			t.Fatal("ack", i)
		}
	}
	spec.FX.Chorus = dsp.Chorus{Enabled: true, Rate: 1, Depth: 50, Mix: .5}
	for _, flags := range [][3]bool{{true, true, true}, {false, false, true}, {false, true, false}, {false, true, true}} {
		d := &spec.FX.Delay
		d.Pre, d.KeepDry, d.QuickSwitch = flags[0], flags[1], flags[2]
		m := prepared(t, spec)
		diff := 0
		if !d.Pre && d.KeepDry && d.QuickSwitch {
			diff = d.Frames(120)
		}
		if m.WarmupSamples()-m.SwitchWarmupSamples() != diff || m.SwitchWarmupSamples() <= 0 {
			t.Fatal(flags)
		}
	}
}

func TestTransitionProbeTempos(t *testing.T) {
	spec := stereoRig(t, 1, 1)
	spec.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 350, Sync: "1/8", Mix: 1}
	var active dsp.Mono
	active.SetDelayTempo(240)
	for _, tc := range []struct{ bpm, frames int }{{0, 6000}, {40, 36000}, {120, 12000}} {
		var next dsp.Mono
		next.SetDelayTempo(tc.bpm)
		a, b := prepared(t, spec), prepared(t, spec)
		probe, err := newRoute(1, 0, 128, a)
		if err != nil {
			t.Fatal(err)
		}
		setProbeTempos(&active, a, b, next.DelayTempoOr(active.DelayTempo()))
		probe.candidate(b)
		if a.WarmupSamples() != 6000 || b.WarmupSamples() != tc.frames {
			t.Fatal(tc.bpm, a.WarmupSamples(), b.WarmupSamples())
		}
	}
}

func TestTransitionSyncedDelay(t *testing.T) {
	t.Run("inherit", func(t *testing.T) { checkTransitionTempo(t, 100, 0) })
	t.Run("song", func(t *testing.T) { checkTransitionTempo(t, 150, 100) })
}

func checkTransitionTempo(t *testing.T, oldBPM, songBPM int) {
	spec := stereoRig(t, 1, 1)
	spec.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 350, Sync: "1/8.", Mix: 1}
	route, err := newBypassRoute(1, 0, 128)
	if err != nil {
		t.Fatal(err)
	}
	old := route.active.Load()
	old.SetDelayTempo(oldBPM)
	old.SetMuted(false)
	next := prepared(t, spec)
	if songBPM > 0 {
		next.SetDelayTempo(songBPM)
	}
	poll := route.startFade(t.Context(), old, next)
	if poll == nil {
		t.Fatal("admission")
	}
	route.pending.Load().deadline = time.Second
	in := bytes.Repeat(pcm(.25), 128)
	want := bytes.Repeat(pcm(.25, .25), 128)
	out := make([]byte, len(want))
	const delay = 21600 // 450 ms at 100 BPM, with the click stopped
	for i := 0; i < delay+overlapSamples; i += 128 {
		route.data(out, in, 128)
		if !bytes.Equal(out, want) {
			t.Fatal("gap", i)
		}
		if done, applied := poll(); done != (i+128 >= delay+overlapSamples) || applied != done {
			t.Fatal("ack", i, done, applied)
		}
	}
}

func TestBudgetStrum(t *testing.T) {
	spec := testRig(t, 1, 1)
	for _, tc := range []struct {
		pitch dsp.Pitch
		want  bool
	}{
		{dsp.Pitch{Semitones: -1, Mix: 1}, true},
		{dsp.Pitch{Semitones: -2, Mix: .5}, true},
		{dsp.Pitch{Semitones: -2}, false},
		{dsp.Pitch{Semitones: 1, Mix: 1}, false},
	} {
		spec.Pitch = tc.pitch
		if probeToneDown(prepared(t, spec)) != tc.want || probeToneDown(nil) {
			t.Fatal(tc.pitch)
		}
	}
	r := route{channels: 3, channel: 1}
	signal := budgetStrum()
	if len(signal) != 24000 || signal[1] == 0 || signal[12000] == 0 {
		t.Fatal("missing strum")
	}
	for _, n := range []int{64, 128, 256, 512} {
		in := make([]byte, n*12)
		pos := 0
		for start := 0; start < 2*len(signal); start += n {
			pos = r.fillStrum(in, signal, pos)
			for i := range n {
				at := (start + i) % len(signal)
				block := in[12*i:]
				x := binary.NativeEndian.Uint32(block[4:])
				if binary.NativeEndian.Uint32(block) != 0 || binary.NativeEndian.Uint32(block[8:]) != 0 || x != signal[at] || at >= 21600 && x != 0 {
					t.Fatal("strum position or channel", n, at)
				}
			}
		}
	}
}

func TestRehearse(t *testing.T) {
	a := config.Audio{BlockFrames: 128, SampleRateHz: 48000}
	spec := testRig(t, 1, 1)
	ref := library.RigRef{File: "intro", Hash: "v1"}
	s := library.SongCheck{Song: library.Song{Rig: ref, BPM: 90}, Preset: config.Preset{Rig: &spec}}
	next := s
	next.Rig.Hash = "v2"
	next.Scene = 1
	rows := Rehearse(t.Context(), []library.SongCheck{s, next}, a, nil, "1", false, true)
	// This is an isolated timing probe. A busy runner may reject the fade.
	if len(rows) != 1 || rows[0].Err != nil || rows[0].Factor != 1 || rows[0].NextFactor != 1 || rows[0].Reason != "admitted" && rows[0].Reason != "over_budget" {
		t.Fatal(rows)
	}
	a.BlockFrames = 96
	rows = Rehearse(t.Context(), []library.SongCheck{s, next}, a, nil, "auto", true, true)
	if len(rows) != 2 || rows[0].Reason != "unassessed" || rows[1].Factor != 1 || rows[1].Delay != 0 || spec.Blocks[0].SHA256 != "" {
		t.Fatal(rows)
	}
}

func TestRehearseDriveGain(t *testing.T) {
	spec := testRig(t, 1, 1)
	a := library.SongCheck{Song: library.Song{Rig: library.RigRef{File: "amp", Hash: "v1"}, BPM: 120, Scene: 1}, Preset: config.Preset{Rig: &spec}}
	b := a
	b.Scene = 2
	b.Preset = library.Clone(a.Preset)
	b.Preset.Rig.FX.Drive = dsp.Drive{Enabled: true, GainDB: 24, ToneHz: 8000, Mix: 100}
	b.Preset.OutputDB = -18
	rows := Rehearse(t.Context(), []library.SongCheck{a, b, b}, config.Audio{}, nil, "1", true, false)
	if len(rows) != 3 || rows[0].Reason != "mute_drive" || rows[1].Reason != "scene" || rows[2].Reason != "mute_drive" {
		t.Fatal(rows)
	}
	for _, row := range rows {
		if row.Err != nil {
			t.Fatal(row.Err)
		}
	}
}

func TestRehearseSceneTrim(t *testing.T) {
	spec := dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", Mix: 1, File: t.TempDir() + "/trim.nam"}}}
	data := []byte(`{"metadata":{"input_level_dbu":15},"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`)
	if err := os.WriteFile(spec.Blocks[0].File, data, 0600); err != nil {
		t.Fatal(err)
	}
	a := library.SongCheck{Song: library.Song{Rig: library.RigRef{File: "test", Hash: "v1"}, BPM: 120, Scene: 1}, Preset: config.Preset{Rig: &spec}}
	b := a
	b.Scene = 2
	b.Preset = library.Clone(a.Preset)
	b.Preset.Rig.Blocks[0].InDB = 1
	for _, tc := range []struct {
		ref    *float64
		reason string
	}{{new(11.), "mute_scene"}, {nil, "scene"}} {
		rows := Rehearse(t.Context(), []library.SongCheck{a, b, b}, config.Audio{AutoNAMDBu: tc.ref}, nil, "1", true, false)
		if len(rows) != 3 || rows[0].Reason != tc.reason || rows[1].Reason != "scene" || rows[2].Reason != tc.reason {
			t.Fatal(rows)
		}
	}
}

func TestRehearseSceneHints(t *testing.T) {
	spec := testRig(t, 1, 1)
	a := library.SongCheck{Song: library.Song{BPM: 120}, Preset: config.Preset{Rig: &spec}}
	for _, tc := range []struct{ kind, want string }{
		{"tremolo", "Scene candidate · store target controls on current Rig"},
		{"memory", "Gain memory differs"}, {"drive", "Scene would require mute"}, {"chain", "Different chain or mixer"},
	} {
		b := a
		b.Preset = library.Clone(a.Preset)
		switch tc.kind {
		case "tremolo":
			b.Preset.Rig.FX.Tremolo = dsp.Tremolo{Enabled: true, Rate: 4, Depth: 50}
		case "memory":
			b.Preset.GainMemory = config.GainMemory{Active: "B"}
		case "drive":
			b.Preset.Rig.FX.Drive = dsp.Drive{Enabled: true, GainDB: 12, ToneHz: 5000, Mix: 100}
			b.Preset.Rig.Blocks[0].OutDB = -6
		case "chain":
			b.Preset.Rig.Blocks[0].ID = "other"
		}
		rows := Rehearse(t.Context(), []library.SongCheck{a, b}, config.Audio{}, nil, "1", true, false)
		for _, r := range rows {
			if r.Err != nil || r.SceneHint != tc.want || r.Reason != "candidate" || r.FromLoad != "" || r.ToLoad != "" {
				t.Fatal(tc.kind, r)
			}
		}
	}
}

func TestRehearseSteadyWrap(t *testing.T) {
	spec := testRig(t, 1, 1)
	a := library.SongCheck{Song: library.Song{BPM: 120, Scene: 1}, Preset: config.Preset{Rig: &spec}}
	b := a
	b.Scene = 2
	b.BPM = 90
	rows := Rehearse(t.Context(), []library.SongCheck{a, b}, config.Audio{SampleRateHz: 48000, BlockFrames: 128}, nil, "1", true, true)
	for _, r := range rows {
		if r.Err != nil || r.Reason != "scene" || r.SceneHint != "" || r.NextFactor != r.Factor || r.FromLoad == "" || r.ToLoad == "" || r.ToLoad == "unassessed" {
			t.Fatal(r)
		}
	}
	if rows[0].ToLoad != rows[1].FromLoad {
		t.Fatal(rows)
	}
}
