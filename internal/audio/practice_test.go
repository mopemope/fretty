package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/practice"
)

func TestPracticeRoute(t *testing.T) {
	path := testIRRig(t, 24000, []float32{0, 0}).Blocks[1].File
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 44; i < len(data); i += 8 {
		binary.LittleEndian.PutUint32(data[i:], math.Float32bits(.25))
		binary.LittleEndian.PutUint32(data[i+4:], math.Float32bits(-.125))
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	track, err := practice.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newBypassRoute(1, 0, 128)
	if err != nil {
		t.Fatal(err)
	}
	mono := r.active.Load()
	in, out := bytes.Repeat(pcm(.125), 128), make([]byte, 128*8)
	s := practice.Default(track.Len(), 120)
	s.Volume, s.Loop, s.Speed = 0, true, 75
	plan, err := track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	r.data(out, in, 128)
	if !bytes.Equal(out, make([]byte, len(out))) || r.backing.Status().Frame != 0 {
		t.Fatal("muted transport")
	}
	mono.SetMuted(false)
	r.data(out, in, 128)
	if !bytes.Equal(out[96*8:], bytes.Repeat(pcm(.375, 0), 32)) {
		t.Fatal("stereo sum")
	}
	if v := mono.TakePeaks(); v.Input != .125 || v.Output != .375 {
		t.Fatal(v)
	}
	if n := testing.AllocsPerRun(1000, func() { r.data(out, in, 128) }); n != 0 {
		t.Fatal("allocations", n)
	}
	before := r.backing.Status()
	mono.ToggleTuner()
	r.data(out, in, 128)
	if r.backing.Status() != before {
		t.Fatal("backing in tuner")
	}
	mono.SetMuted(true)
	r.data(out, in, 128)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("mute")
	}
	mono.ToggleTuner()
	r.backing.Stop()
	mono.SetMuted(false)
	r.data(out, in, 128)
	if !bytes.Equal(out, bytes.Repeat(pcm(.125, .125), 128)) {
		t.Fatal("release leaked into unmute")
	}

	// A fast mute/unmute can stop the backing between callbacks.
	plan, err = track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	r.data(out, in, 128)
	if !bytes.Equal(out[96*8:], bytes.Repeat(pcm(.375, 0), 32)) {
		t.Fatal("backing did not restart")
	}
	r.backing.Stop()
	mono.SetMuted(true)
	mono.SetMuted(false)
	r.data(out, in, 128)
	if !bytes.Equal(out, bytes.Repeat(pcm(.125, .125), 128)) {
		t.Fatal("backing survived a mute between callbacks")
	}
}

func TestPracticeRouteDelay(t *testing.T) {
	track, err := practice.Open(t.Context(), testIRRig(t, 48000, []float32{0}).Blocks[1].File)
	if err != nil {
		t.Fatal(err)
	}
	rig := testIRRig(t, 1, []float32{1})
	rig.Blocks = rig.Blocks[1:]
	rig.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 10, Sync: "1/4", Mix: 1}
	m := prepared(t, rig)
	m.SetDelayTempo(120)
	r, err := newRoute(1, 0, 128, m)
	if err != nil {
		t.Fatal(err)
	}
	s := practice.Default(track.Len(), 120)
	m.SetMuted(false)
	s.Volume, s.Speed, s.Loop, s.FollowDelay = 0, 75, true, true
	plan, err := track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	in, out := make([]byte, 128*4), make([]byte, 128*8)
	copy(in, pcm(.25))
	for i := 0; i <= 32000; i += 128 {
		r.data(out, in, 128)
		clear(in)
		if i == 32000 {
			if !bytes.Equal(out[:8], pcm(.25, .25)) {
				t.Fatal("missing practice echo", out[:8])
			}
		} else if !bytes.Equal(out, make([]byte, len(out))) {
			t.Fatal("early echo", i)
		}
	}
	if n := testing.AllocsPerRun(1000, func() { r.data(out, in, 128) }); n != 0 {
		t.Fatal("allocs", n)
	}
	sessionEcho := func() {
		t.Helper()
		copy(in, pcm(.125))
		for i := 0; i < 24000; i += 128 {
			r.data(out, in, 128)
			clear(in)
			if i+128 > 24000 && !bytes.Equal(out[(24000-i)*8:][:8], pcm(.125, .125)) {
				t.Fatal("missing session echo")
			}
		}
	}
	r.backing.Stop()
	r.data(out, in, 128)
	r.data(out, in, 128)
	sessionEcho()

	plan, err = track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	r.data(out, in, 128)
	// Stop and mute after the backing tempo was captured, before the
	// guitar reads its plan. Discard the interrupted block and its tempo.
	play := m.BeginPlayback()
	tempo := r.backing.Block().Tempo()
	if tempo.BPM100 != 9000 {
		t.Fatal("missing practice tempo", tempo)
	}
	r.backing.Stop()
	m.SetMuted(true)
	m.SetMuted(false)
	var left, right [128]float32
	left[0] = .25
	if ok, muted, _ := play.ProcessPracticeGuitar(left[:], right[:], m.Generation(), tempo); !ok || !muted || left != [128]float32{} || right != [128]float32{} {
		t.Fatal("stopped practice tempo survived mute")
	}
	sessionEcho()
}

func TestPracticeTakeIgnoresMutedPicks(t *testing.T) {
	track, err := practice.Open(t.Context(), testIRRig(t, 24011, []float32{0}).Blocks[1].File)
	if err != nil {
		t.Fatal(err)
	}
	s := practice.Default(track.Len(), 120)
	s.Loop, s.CountIn = true, false
	plan, takes, err := track.PrepareTakes(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newBypassRoute(1, 0, 512)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	// The plan is published before unmute. The next, shorter callback
	// must not inherit any of the muted block's peaks.
	in, out := bytes.Repeat(pcm(.8), 512), make([]byte, 512*8)
	r.data(out, in, 512)
	clear(in)
	r.active.Load().SetMuted(false)
	for i := 0; i < track.Len(); i += 17 {
		r.data(out[:17*8], in[:17*4], 17)
	}
	if hits := takes.Timing(0, 1)[0].Hits; takes.Count() != 1 || len(hits) != 0 {
		t.Fatal(takes.Count(), hits)
	}
}

func TestPracticeTakeRoute(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	path := testIRRig(t, 24011, []float32{.2, .2}).Blocks[1].File
	track, err := practice.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	s := practice.Default(track.Len(), 120)
	s.Loop, s.Volume = true, 0
	plan, takes, err := track.PrepareTakes(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	m := prepared(t, stereoRig(t, .5, -1))
	r, err := newRoute(2, 1, 512, m)
	if err != nil {
		t.Fatal(err)
	}
	r.configureRoom(20)
	r.backing.Start(plan)
	in := bytes.Repeat(pcm(.75, .25), 512)
	out := make([]byte, 8*512)
	r.data(out, in, 512)
	if r.backing.Status().Frame != 0 {
		t.Fatal("muted capture")
	}
	m.SetMuted(false)
	m.SetMetronome(120)
	if n := testing.AllocsPerRun(50, func() { r.data(out, in, 512) }); n != 0 {
		t.Fatal(n)
	}
	for i := 0; i < 120; i++ {
		r.data(out, in, 512)
	}
	if takes.Count() != 3 || !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("did not end silently", takes.Count())
	}
	// The selected input is constant. Room, backing and click attacks
	// must never register as additional picks.
	timing := takes.Timing(0, 1)
	if len(timing[0].Hits) != 1 || timing[0].Hits[0].Offset != 0 || len(timing[1].Hits)+len(timing[2].Hits) != 0 {
		t.Fatal(timing)
	}
	for j := range 3 {
		a := takes.Audio(j)
		for i, x := range a[0] {
			if x != .125 || a[1][i] != -.25 {
				t.Fatal("unexpected guitar tap", j, i, x, a[1][i])
			}
		}
	}
	m.SetMuted(true)
	r.backing.Start(takes.Listen(1))
	m.SetMuted(false)
	in = bytes.Repeat(pcm(.5, -.8), 512)
	r.data(out, in, 512)
	for ch, want := range []float64{.125, -.25} {
		got := math.Float32frombits(binary.NativeEndian.Uint32(out[128*8+ch*4:]))
		if math.Abs(float64(got)-want*math.Pow(10, -18./20)) > 1e-7 {
			t.Fatal("live, room or backing leaked", got)
		}
	}
	if n := testing.AllocsPerRun(20, func() { r.data(out, in, 512) }); n != 0 {
		t.Fatal(n)
	}
	m.SetMuted(true)
	r.data(out, in, 512)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("audition ignored mute")
	}
	r.backing.Stop()
	rec := newRecorder(512)
	defer rec.shutdown()
	saved, err := rec.SavePractice(t.Context(), takes.Audio(1))
	if err != nil {
		t.Fatal(err)
	}
	wav, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(wav) != 44+4*track.Len() || binary.LittleEndian.Uint16(wav[44:]) != 4096 || int16(binary.LittleEndian.Uint16(wav[46:])) != -8192 {
		t.Fatal(len(wav), wav[44:48])
	}
	if _, err := rec.SavePractice(t.Context(), takes.Audio(3)); err == nil {
		t.Fatal("missing take")
	}
}
