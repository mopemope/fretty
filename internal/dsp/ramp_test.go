package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestGainRamp(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	m.SetGainTarget(-60, 0)
	var x [240]float32
	for i := range x {
		x[i] = 1
	}
	m.Process(x[:17], x[:17])
	m.SetGainTarget(-60, 0)
	m.Process(x[17:120], x[17:120])
	for i, v := range x[:120] {
		if math.Abs(float64(v)-math.Pow(10, -3*float64(i+1)/240)) > 1e-6 {
			t.Fatal(i, v)
		}
	}
	m.SetGainTarget(0, 0)
	m.Process(x[120:], x[120:])
	if math.Abs(float64(x[239])-math.Pow(10, -.75)) > 1e-6 {
		t.Fatal(x[239])
	}
	m.SetGains(-60, 0)
	m.Process(x[:1], []float32{1})
	if x[0] != .001 {
		t.Fatal(x[0])
	}
	m.SetGainTarget(0, -60)
	for i := range x {
		x[i] = 1
	}
	m.Process(x[:], x[:])
	for i, v := range x {
		if math.Abs(float64(v)-.001) > 1e-9 {
			t.Fatal(i, v)
		}
	}
	if m.outputGain.remaining != 0 || x[239] != .001 {
		t.Fatal(m.outputGain)
	}
	m.SetGainTarget(0, 0)
	m.Process(x[:1], x[:1])
	m.SetMuted(true)
	m.Process(x[:], x[:])
	if m.outputGain.remaining != 0 || slices.Max(x[:]) != 0 {
		t.Fatal(m.outputGain)
	}
	m.SetMuted(false)
	in := tone(240)
	m.Process(x[:], in)
	if !slices.Equal(x[:], in) {
		t.Fatal("unity changed")
	}
}
func rampLoop() func() {
	var m Mono
	m.SetMuted(false)
	in := tone(256)
	var out [256]float32
	db := -60
	return func() { m.SetGainTarget(db, -60-db); db = -60 - db; m.Process(out[:], in) }
}
func TestRampAllocation(t *testing.T) {
	if n := testing.AllocsPerRun(100, rampLoop()); n != 0 {
		t.Fatal(n)
	}
}
func BenchmarkRamp(b *testing.B) {
	run := rampLoop()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}

// Halfway from (-60,0) to (0,0), the current pair is (-30,0).
// Retarget only OUT. Both endpoints sum to -30 dB, so the dry level
// must stay constant even though IN was already moving toward 0.
func TestRetargetOneGainDuringRamp(t *testing.T) {
	var m Mono
	var in, out [240]float32
	for i := range in {
		in[i] = 1
	}
	m.SetGains(-60, 0)
	m.SetMuted(false)
	m.Process(out[:1], in[:1])
	m.SetGainTarget(0, 0)
	m.Process(out[:120], in[:120])
	start := out[119]
	m.SetGainTarget(0, -30)
	for _, block := range [][]float32{out[:17], out[17:120], out[120:]} {
		m.SetGainTarget(0, -30)
		m.Process(block, in[:len(block)])
	}
	for i, x := range out {
		if math.Abs(float64(x-start)) > 1e-7 {
			t.Fatalf("sample %d: %g, expected %g", i, x, start)
		}
	}
	if out[239] != float32(math.Pow(10, -1.5)) || m.inputGain.remaining != 0 || m.outputGain.remaining != 0 {
		t.Fatal(m.inputGain, m.outputGain)
	}
}

func TestConcurrentGainPairs(t *testing.T) {
	var m Mono
	m.SetGains(-60, 0)
	m.SetMuted(false)
	var in, out [17]float32
	for i := range in {
		in[i] = 1
	}
	m.Process(out[:], in[:])
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 10000 {
			m.SetGainTarget(0, -60)
			m.SetGainTarget(-60, 0)
		}
	}()
	for range 1000 {
		m.Process(out[:], in[:])
		for _, x := range out {
			if math.Abs(float64(x)-.001) > 1e-9 {
				t.Errorf("torn pair: %g", x)
				<-done
				return
			}
		}
	}
	<-done
}

func TestGainRetargetBeforeCallback(t *testing.T) {
	// The muted edit and the first live adjustment can both arrive between
	// callbacks. Each schedule must start from the same muted settings.
	for _, mode := range []string{"dry", "output", "amp", "stage", "scene"} {
		t.Run(mode, func(t *testing.T) {
			rig := identityRig(t, "")
			render := func(mutedFrames, step int, interrupted bool) [fadeSamples]float32 {
				t.Helper()
				proc := new(Mono)
				if mode != "dry" {
					var err error
					proc, err = rig.Prepare()
					if err != nil {
						t.Fatal(err)
					}
				}
				var src, l, r [fadeSamples]float32
				for i := range src {
					src[i] = .25
				}
				proc.SetMuted(false)
				if !proc.Process(l[:1], src[:1]) || l[0] != .25 {
					t.Fatal("prime")
				}
				proc.SetMuted(true)
				e := proc.Settings()
				b := &e.Blocks[0]
				switch mode {
				case "dry":
					proc.SetGainTarget(0, -24)
				case "stage":
					b.InDB, b.OutDB = -12, -12
					if err := proc.UpdateEffects(e); err != nil {
						t.Fatal(err)
					}
				default:
					b.AmpGain.DB = -12
					if err := proc.UpdateEffectsAndGains(e, 0, -12); err != nil {
						t.Fatal(err)
					}
				}
				if mutedFrames > 0 && !proc.Process(l[:mutedFrames], nil) {
					t.Fatal("mute")
				}
				play := proc.BeginPlayback()
				proc.SetMuted(false)
				var err error
				switch mode {
				case "dry":
					proc.SetGainTarget(0, -23)
				case "output":
					proc.SetGainTarget(0, -11)
				case "amp":
					b.AmpGain.DB++
					err = proc.UpdateEffects(e)
				case "stage":
					b.InDB++
					err = proc.UpdateEffects(e)
				case "scene":
					b.AmpGain.DB = -6
					err = proc.UpdateEffectsAndGains(e, 0, -17)
				}
				if err != nil {
					t.Fatal(err)
				}
				if interrupted {
					if ok, muted := play.ProcessStereoGeneration(l[:], r[:], src[:], 0); !ok || !muted || l != [fadeSamples]float32{} || r != l {
						t.Fatal("interrupted block")
					}
				}
				for i := 0; i < len(src); i += step {
					end := min(i+step, len(src))
					if ok, muted := proc.ProcessStereoGeneration(l[i:end], r[i:end], src[i:end], 0); !ok || muted {
						t.Fatal("resume")
					}
				}
				if l != r {
					t.Fatal("stereo mismatch")
				}
				return l
			}
			ref := render(64, fadeSamples, false)
			rapid := render(0, 17, false)
			interrupted := render(0, 17, true)
			for i := range ref {
				// Net gain ramps from -24 to -23 dB. Allow float32 rounding
				// in each multiply, and require bit-identical block splits.
				want := .25 * linear(-24+float64(i+1)/fadeSamples)
				if math.Abs(float64(ref[i])-want) > 1e-7 || rapid[i] != ref[i] || interrupted[i] != ref[i] {
					t.Fatalf("frame %d: regular %g, rapid %g, interrupted %g, want %g", i, ref[i], rapid[i], interrupted[i], want)
				}
			}
		})
	}
}

func TestPlaybackGainResume(t *testing.T) {
	// Pre-rendered comparisons skip DSP while muted. A live adjustment
	// before the first block must start at the selected restart level.
	var m Mono
	var left, right [fadeSamples]float32
	m.SetMuted(false)
	m.ApplyPlaybackGain(left[:1], right[:1])
	m.SetMuted(true)
	m.SetGains(0, -24)
	m.SetMuted(false)
	m.SetGainTarget(0, -23)
	for i := range left {
		left[i], right[i] = .25, -.25
	}
	m.ApplyPlaybackGain(left[:], right[:])
	for i, v := range left {
		want := .25 * linear(-24+float64(i+1)/fadeSamples)
		if math.Abs(float64(v)-want) > 1e-7 || v != -right[i] {
			t.Fatalf("frame %d: left %g right %g want +/-%g", i, v, right[i], want)
		}
	}
}
