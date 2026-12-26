package practice

import (
	"math"
	"slices"
	"testing"
)

func testTrack() *Track {
	left, right := make([]float32, Rate), make([]float32, Rate)
	for i := range left {
		left[i] = .2 * float32(math.Sin(2*math.Pi*440*float64(i)/Rate))
		right[i] = -left[i]
	}
	return &Track{left: left, right: right}
}

func TestPitchAndDuration(t *testing.T) {
	track := testTrack()
	for _, speed := range []int{50, 75, 100, 125} {
		s := Default(track.Len(), 120)
		s.Speed = speed
		s.Volume = 0
		n := Rate * 100 / speed
		render := func(block int) []float32 {
			var p Player
			plan, err := track.Prepare(t.Context(), s, 0)
			if err != nil {
				t.Fatal(err)
			}
			p.Start(plan)
			l, r := make([]float32, n+1), make([]float32, n+1)
			for i := 0; i < len(l); i += block {
				end := min(i+block, len(l))
				p.Mix(l[i:end], r[i:end])
			}
			if p.Status().Playing || p.Status().Frame != Rate || l[n] != 0 || l[n-2] == 0 {
				t.Fatal("duration", speed, p.Status())
			}
			for i := range l {
				if l[i] != -r[i] {
					t.Fatal("stereo", i)
				}
			}
			return l
		}
		a, b := render(127), render(512)
		if !slices.Equal(a, b) {
			t.Fatal("block dependent")
		}
		cycles := 0
		for i := 1; i < n; i++ {
			if a[i-1] <= 0 && a[i] > 0 {
				cycles++
			}
		}
		// Allow up to 2% for the fractional final grain and boundary fades.
		hz := float64(cycles*Rate) / float64(n)
		t.Log(speed, hz)
		if math.Abs(hz-440) > 8.8 {
			t.Fatal("pitch", speed, hz)
		}
	}
}

func TestLoopSpeedSteps(t *testing.T) {
	track := testTrack()
	s := Default(track.Len(), 120)
	s.A, s.B, s.Loop, s.Speed, s.Step, s.CountIn = 12000, 24001, true, 90, 5, true
	// Nonzero samples outside A–B must never leak into a stretched grain.
	clear(track.left[s.A:s.B])
	clear(track.right[s.A:s.B])
	var p Player
	plan, err := track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(plan)
	n := int(math.Round(4 * 60 * Rate / 108.0))
	if !p.Status().Counting || len(plan.lead) != n {
		t.Fatal("lead-in length")
	}
	l, r := make([]float32, n), make([]float32, n)
	p.Mix(l, r)
	if !slices.Equal(l, r) || l[0] == 0 || p.Status().Counting || p.Status().Frame != s.A {
		t.Fatal("lead-in", p.Status())
	}
	for i, speed := range []int{90, 95, 100, 100} {
		if st := p.Status(); st.Lap != i+1 || st.Speed != speed || st.Frame != s.A {
			t.Fatal(st)
		}
		n := ((s.B-s.A)*100 + speed/2) / speed
		clear(l[:n])
		clear(r[:n])
		p.Mix(l[:n], r[:n])
		for j := range n {
			if l[j] != 0 || r[j] != 0 {
				t.Fatal("outside loop", speed, j)
			}
		}
	}
}

func TestPracticeConcurrent(t *testing.T) {
	var p Player
	track := testTrack()
	s := Default(track.Len(), 120)
	s.Loop = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		var l, r [128]float32
		for range 4000 {
			clear(l[:])
			clear(r[:])
			p.Mix(l[:], r[:])
		}
	}()
	for i := range 500 {
		plan, err := track.Prepare(t.Context(), s, 0)
		if err != nil {
			t.Fatal(err)
		}
		p.Start(plan)
		p.SetVolume(-i % 60)
		p.Status()
		p.Stop()
	}
	<-done
}

func TestPracticeGainAndBounds(t *testing.T) {
	var p Player
	tr := testTrack()
	s := Default(tr.Len(), 120)
	s.Volume = 0
	plan, err := tr.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(plan)
	var l, r [512]float32
	for i := range l {
		l[i] = .99
		r[i] = 1.1
	}
	p.Mix(l[:], r[:])
	if !p.Status().Limited {
		t.Fatal("missing limit")
	}
	for i := range l {
		if l[i] >= 1 || r[i] != 1.1 {
			t.Fatal("ceiling", i)
		}
	}
	for _, modify := range []func(*Settings){
		func(v *Settings) { v.A = -1 }, func(v *Settings) { v.B++ }, func(v *Settings) { v.Speed = 0 }, func(v *Settings) { v.Step = -5 }, func(v *Settings) { v.Volume = 1 }, func(v *Settings) { v.A = v.B - 10 },
	} {
		v := s
		modify(&v)
		if _, err := tr.Prepare(t.Context(), v, 0); err == nil {
			t.Fatal("invalid", v)
		}
	}
}

func TestPracticeLongTrackMath(t *testing.T) {
	if scale(44100*600, 160, 147) != Rate*600 || scale(Rate*600, 100, 50) != Rate*1200 || scale(Rate*1200, 50, 100) != Rate*600 {
		t.Fatal("frame conversion overflow")
	}
}

func TestPracticeLoopEdges(t *testing.T) {
	tr := testTrack()
	for speed := 50; speed <= 125; speed += 5 {
		for _, length := range []int{MinLoop, MinLoop + 1, MinLoop + 959, Rate - 1} {
			s := Default(tr.Len(), 120)
			s.Loop, s.Speed, s.A = true, speed, Rate-length
			plan, err := tr.Prepare(t.Context(), s, s.B-1)
			if err != nil {
				t.Fatal(err)
			}
			var p Player
			p.Start(plan)
			n := plan.passes[0].length + 1
			p.Mix(make([]float32, n), make([]float32, n))
			if p.Status().Lap < 2 {
				t.Fatal(speed, length)
			}
		}
	}
}

func TestPracticeTransportFade(t *testing.T) {
	tr := testTrack()
	for i := range tr.left {
		tr.left[i], tr.right[i] = .5, -.25
	}
	s := Default(tr.Len(), 120)
	s.Volume = 0
	plan, err := tr.Prepare(t.Context(), s, 240)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	mix := func(n, start, step int) {
		t.Helper()
		l, r := make([]float32, n), make([]float32, n)
		for i := range l {
			l[i] = .125
		}
		p.Mix(l, r)
		for i := range l {
			w := float32(max(0, min(fadeFrames, start+i*step))) / fadeFrames
			if l[i] != .125+.5*w || r[i] != -.25*w {
				t.Fatal("gain", i, l[i], r[i], w)
			}
		}
	}
	mix(128, 0, 1)
	p.TogglePause()
	before := p.Status()
	mix(37, 95, -1)
	if before != p.Status() {
		t.Fatal("cursor moved")
	}
	p.TogglePause()
	mix(64, 60, 1)
	p.TogglePause()
	mix(128, 95, -1)
	p.TogglePause()
	mix(128, 1, 1)
	if pos := p.Stop(); pos.Frame != 240+128+64+128 || p.Status().Playing {
		t.Fatal(pos)
	}
	mix(37, 95, -1)
	mix(128, 58, -1)
	mix(37, 0, 0)
}

// An edit after the delay reads the tempo takes effect in the next
// block, never halfway through the current backing mix.
func TestPracticePauseSnapshot(t *testing.T) {
	tr := testTrack()
	s := Default(tr.Len(), 120)
	s.FollowDelay = true
	plan, err := tr.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	var l, r [128]float32
	b := p.Block()
	p.TogglePause()
	b.Mix(l[:], r[:])
	if b.Tempo().BPM100 == 0 || p.Status().Frame != len(l) {
		t.Fatal("pause interrupted the active block")
	}
	paused := p.Block()
	p.TogglePause()
	clear(l[:])
	clear(r[:])
	paused.Mix(l[:], r[:])
	if paused.Tempo().BPM100 != 0 || p.Status().Frame != len(l) || l[0] == 0 || l[fadeFrames-1] != 0 {
		t.Fatal("resume interrupted the paused block")
	}
}

func TestPracticeInterruptCountIn(t *testing.T) {
	tr := testTrack()
	s := Default(tr.Len(), 120)
	s.CountIn = true
	plan, err := tr.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	var l, r [128]float32
	p.Mix(l[:1], r[:1])
	p.TogglePause()
	p.Mix(l[1:32], r[1:32])
	if plan.count != 1 || l[1] == 0 || !p.Status().Counting {
		t.Fatal("count-in advanced or cut")
	}
	p.Silence()
	p.Mix(l[32:], r[32:])
	if plan.count != 1 || slices.ContainsFunc(l[32:], func(v float32) bool { return v != 0 }) {
		t.Fatal("release after mute")
	}
}

// A fast seek can replace the plan before the callback has completed
// the stop ramp, including before it has seen an empty block at all.
func TestPracticeFastRestart(t *testing.T) {
	tr := testTrack()
	for i := range tr.left {
		tr.left[i], tr.right[i] = .5, -.25
	}
	s := Default(tr.Len(), 120)
	s.Volume = 0
	for _, gap := range []int{0, 37, fadeFrames} {
		var p Player
		start := func(frame int) {
			plan, err := tr.Prepare(t.Context(), s, frame)
			if err != nil {
				t.Fatal(err)
			}
			p.Start(plan)
		}
		start(0)
		p.Mix(make([]float32, 128), make([]float32, 128))
		p.Stop()
		p.Mix(make([]float32, gap), make([]float32, gap))
		start(1200)
		var l, r [128]float32
		p.Mix(l[:31], r[:31])
		p.Mix(l[31:], r[31:])
		for i := range l {
			old := float32(max(0, fadeFrames-gap-i-1)) / fadeFrames
			fresh := float32(min(i, fadeFrames)) / fadeFrames
			if l[i] != .5*(old+fresh) || r[i] != -.25*(old+fresh) {
				t.Fatalf("gap=%d i=%d got %g %g", gap, i, l[i], r[i])
			}
		}
		if p.Status().Frame != 1200+len(l) {
			t.Fatal("seek changed timing")
		}
	}
}

func TestPracticeSeekOverlap(t *testing.T) {
	tr := testTrack()
	for i := range tr.left {
		tr.left[i], tr.right[i] = .5, -.25
	}
	s := Default(tr.Len(), 120)
	s.Volume = 0
	var p Player
	start := func(frame int) *Plan {
		plan, err := tr.Prepare(t.Context(), s, frame)
		if err != nil {
			t.Fatal(err)
		}
		p.Start(plan)
		return plan
	}
	mix := func(n int) []float32 {
		l := make([]float32, n)
		p.Mix(l, make([]float32, n))
		return l
	}
	start(0)
	mix(128)
	start(400)
	before := mix(31)[30]
	start(tr.Len() - 1)
	last := append(mix(17), mix(96)...)
	for i, x := range last {
		if x != before*(float32(max(0, fadeFrames-1-i))/fadeFrames) {
			t.Fatalf("seek at EOF sample %d=%g", i, x)
		}
	}
	if p.Status().Playing {
		t.Fatal("still playing")
	}
	start(0)
	mix(128)
	s.CountIn = true
	plan := start(0)
	if len(plan.lead) == 0 {
		t.Fatal("missing count-in")
	}
	if x := mix(1)[0]; x != .5*(float32(fadeFrames-1)/fadeFrames)+plan.lead[0]/fadeFrames {
		t.Fatal("count-in did not crossfade", x)
	}
	p.Stop()
	p.Silence()
	for _, x := range mix(128) {
		if x != 0 {
			t.Fatal("release after mute")
		}
	}
}
