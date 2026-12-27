package tui

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/tuner"
)

// Advance the measurement clock independently of redraws and repeated polls.
type tuningScreen struct {
	panel
	now    time.Time
	sample tuner.Reading
}

func newTuningScreen() *tuningScreen {
	s := &tuningScreen{panel: newPanel(&dsp.Controls{}, "Amp", config.Preset{}), now: time.Unix(100, 0)}
	s.width, s.height = 38, 10
	s.tunerNow = func() time.Time { return s.now }
	s.latest = func() tuner.Reading { return s.sample }
	sendLibrary(&s.panel, 't')
	return s
}

func (s *tuningScreen) read(cents float64) string {
	s.now = s.now.Add(100 * time.Millisecond)
	s.sample = tuner.Reading{Generation: s.generation, At: s.now, Pitch: tuner.Pitch{Hz: 440 * math.Exp2(-29.0/12+cents/1200)}}
	applyPackMessage(&s.panel, meterTick{})
	return ansi.Strip(s.View().Content)
}

func TestTunerUIGaugePosition(t *testing.T) {
	s := newTuningScreen()
	sendLibrary(&s.panel, '6')
	for _, size := range [][2]int{{38, 10}, {39, 10}, {38, 11}, {38, 12}, {38, 14}, {54, 10}, {80, 24}} {
		s.width, s.height = size[0], size[1]
		for theme := range themes {
			s.display.theme = theme
			pos := func(c float64) int {
				s.resetTunerHistory()
				view := s.read(c)
				lines := strings.Split(view, "\n")
				if len(lines) > s.height {
					t.Fatal(view)
				}
				for _, l := range lines {
					if ansi.StringWidth(l) >= s.width || strings.Contains(l, "…") {
						t.Fatal(view)
					}
				}
				for _, l := range lines {
					if prefix, _, ok := strings.Cut(l, "●"); ok && strings.Contains(l, "─") {
						return ansi.StringWidth(prefix)
					}
				}
				t.Fatal(view)
				return -1
			}
			s.clearPeaks()
			center := pos(0)
			for _, peak := range []dsp.Peaks{{}, {Output: 1}, {Input: 1}, {}} {
				s.controls.PublishPeaks(peak)
				if pos(0) != center || pos(-3) != center || pos(3) != center || pos(-3.1) >= center || pos(3.1) <= center || pos(-10) >= center || pos(10) <= center {
					t.Fatalf("%v center=%d\n%s", size, center, s.View().Content)
				}
				if s.held.Input >= 1 {
					panelView(t, s.panel, "CLIP", "interface", "r Clear")
				}
			}
			sendLibrary(&s.panel, 'r')
			if pos(0) != center || strings.Contains(s.View().Content, "CLIP") {
				t.Fatal(s.View().Content)
			}
		}
	}
}

func TestTunerUITargets(t *testing.T) {
	s := newTuningScreen()
	s.width, s.height = 80, 24
	sendLibrary(&s.panel, '6')
	view := s.read(-200)
	for _, text := range []string{"Target", "[6:E2]", "82.41 Hz", "Input D2", "73.42 Hz", "-200.0 cents", "Check string", "− <"} {
		if !strings.Contains(view, text) {
			t.Fatalf("missing %s\n%s", text, view)
		}
	}
	sendLibrary(&s.panel, 'd')
	s.read(-200)
	panelView(t, s.panel, "1–6 Standard", "S6  D2")
	sendLibrary(&s.panel, '6')
	s.read(-200)
	panelView(t, s.panel, "S6  E2")
	sendLibrary(&s.panel, tea.KeyF6)
	if v := s.read(-200); !strings.Contains(v, "Select a string") || strings.Contains(v, "cents") || strings.Contains(v, "●") {
		t.Fatal(v)
	}
	for range 2 {
		sendLibrary(&s.panel, tea.KeyF6)
	}
	s.width = 38
	for i := 1; i <= 6; i++ {
		sendLibrary(&s.panel, rune('0'+i))
		v := s.read(-100)
		if strings.Contains(v, "…") || !strings.Contains(v, "[") || !strings.Contains(v, "1:D#4") {
			t.Fatal(v)
		}
	}
}

func TestTunerUIStable(t *testing.T) {
	s := newTuningScreen()
	sendLibrary(&s.panel, '6')
	for _, c := range []float64{2.9, 3.1, 2.9, 3.1, 2.9, 3.1} {
		v := s.read(c)
		if strings.Contains(v, "OK") || strings.Contains(v, "Tune down") {
			t.Fatal(v)
		}
	}
	s.resetTunerHistory()
	s.read(0)
	panelView(t, s.panel, "In range")
	s.now = s.now.Add(170 * time.Millisecond)
	applyPackMessage(&s.panel, meterTick{})
	if strings.Contains(s.View().Content, "OK") {
		t.Fatal("redraw confirmed one reading")
	}
	s.resetTunerHistory()
	s.read(0)
	s.read(0)
	if strings.Contains(s.View().Content, "OK") {
		t.Fatal("early confirmation")
	}
	s.read(0)
	panelView(t, s.panel, "OK", "◆")
	if v := s.read(5); strings.Contains(v, "OK") || strings.Contains(v, "◆") {
		t.Fatal(v)
	}
	for range 3 {
		s.read(0)
	}
	panelView(t, s.panel, "OK")
	sendLibrary(&s.panel, tea.KeyF8)
	if strings.Contains(s.View().Content, "OK") {
		t.Fatal("stale reference")
	}
	sendLibrary(&s.panel, tea.KeyF9)
	sendLibrary(&s.panel, '0')
	for _, c := range []float64{49, 51, 49, 51} {
		v := s.read(c)
		if !strings.Contains(v, "Between notes") || strings.Contains(v, "Tune up") || strings.Contains(v, "Tune down") {
			t.Fatal(v)
		}
	}
}

func TestTunerUIInput(t *testing.T) {
	s := newTuningScreen()
	for _, tc := range []struct {
		level tuner.InputLevel
		want  string
	}{{tuner.Silent, "No signal"}, {tuner.Weak, "Signal too low"}, {tuner.Present, "No clear pitch"}} {
		for range 3 {
			s.read(0)
		}
		panelView(t, s.panel, "OK")
		s.now = s.now.Add(100 * time.Millisecond)
		s.sample = tuner.Reading{Level: tc.level, Generation: s.generation, At: s.now}
		applyPackMessage(&s.panel, meterTick{})
		view := panelView(t, s.panel, tc.want, "Muted", "Listening")
		if strings.Contains(view, "OK") || strings.Contains(view, "◆") || strings.Contains(view, "cents") || !s.controls.Muted() {
			t.Fatal(view)
		}
		s.read(0)
		panelView(t, s.panel, "In range")
	}
	sendLibrary(&s.panel, 'u')
	applyPackMessage(&s.panel, tea.BlurMsg{})
	applyPackMessage(&s.panel, tea.FocusMsg{})
	s.read(0)
	panelView(t, s.panel, "Muted", "Focus lost", "82.41 Hz")
}

func TestTunerUIClipIntervals(t *testing.T) {
	for _, tc := range []struct {
		peak  dsp.Peaks
		label string
	}{{dsp.Peaks{Input: 1}, "PRE"}, {dsp.Peaks{Output: 1}, "POST"}} {
		s := newTuningScreen()
		s.controls.PublishPeaks(tc.peak)
		s.read(10)
		panelView(t, s.panel, tc.label+" now", "r Clear", "Tune down")
		s.read(10)
		panelView(t, s.panel, tc.label+" held", "r Clear", "Tune down")
		sendLibrary(&s.panel, 'r')
		if v := s.read(10); strings.Contains(v, "held") || strings.Contains(v, "CLIP") {
			t.Fatal(v)
		}
	}
}

func TestTunerUIConfirmationLifetime(t *testing.T) {
	s := newTuningScreen()
	s.read(0)
	start := s.now
	for _, ms := range []int{80, 159, 160} {
		s.now = start.Add(time.Duration(ms) * time.Millisecond)
		s.sample.At = s.now
		applyPackMessage(&s.panel, meterTick{})
		v := s.View().Content
		if strings.Contains(v, "OK") != (ms == 160) {
			t.Fatalf("after %d ms\n%s", ms, v)
		}
	}
	s.now = s.now.Add(tuner.MaxAge)
	panelView(t, s.panel, "Waiting for input")
	s.read(0)
	panelView(t, s.panel, "In range")
	s.read(0)
	s.read(0)
	panelView(t, s.panel, "OK")
	sendLibrary(&s.panel, '6')
	s.read(0)
	panelView(t, s.panel, "In range")
	s.read(0)
	s.read(0)
	panelView(t, s.panel, "OK")
	sendLibrary(&s.panel, 't')
	sendLibrary(&s.panel, 't')
	applyPackMessage(&s.panel, meterTick{})
	panelView(t, s.panel, "Waiting for input")
	s.read(0)
	panelView(t, s.panel, "In range")
}

func TestTunerUIGuideLimits(t *testing.T) {
	s := newTuningScreen()
	sendLibrary(&s.panel, tea.KeyF6)
	for _, c := range []float64{-50, -50.1, -100, -101, 50, 50.1, 100, 101} {
		s.resetTunerHistory()
		v := s.read(c)
		offScale := strings.Contains(v, "− <") || strings.Contains(v, "> +")
		if offScale != (math.Abs(c) > 50 && math.Abs(c) <= 100) || strings.Contains(v, "Check string") != (math.Abs(c) == 100) || strings.Contains(v, "Select a string") != (math.Abs(c) > 100) {
			t.Fatal(c, v)
		}
	}
}

func TestTunerUIInputExpiry(t *testing.T) {
	s := newTuningScreen()
	s.sample = tuner.Reading{At: s.now, Generation: s.generation, Level: tuner.Weak}
	applyPackMessage(&s.panel, meterTick{})
	panelView(t, s.panel, "Signal too low", "Pluck one string")
	s.now = s.now.Add(tuner.MaxAge)
	panelView(t, s.panel, "Waiting for input")
	s.sample.At = s.now
	s.sample.Generation--
	applyPackMessage(&s.panel, meterTick{})
	panelView(t, s.panel, "Waiting for input")
}

func TestTunerBetweenPolls(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ratio  float64
		wantOK bool
	}{
		{"continuous", 1, true},
		{"lost pitch", 0, false},
		{"excursion", math.Exp2(10.0 / 1200), false},
		{"worker reset", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTuningScreen()
			for range 3 {
				s.read(0)
			}
			panelView(t, s.panel, "OK")
			h := new(tuner.History)
			if tc.name != "worker reset" {
				h[1].At, h[1].Hz = s.now, s.sample.Hz
				h[0].At, h[0].Hz = s.now.Add(40*time.Millisecond), s.sample.Hz*tc.ratio
			}
			s.now = s.now.Add(80 * time.Millisecond)
			s.sample.At, s.sample.Previous = s.now, h
			for range 2 {
				applyPackMessage(&s.panel, meterTick{})
				if strings.Contains(s.View().Content, "OK") != tc.wantOK {
					t.Fatal(s.View().Content)
				}
			}
			if !tc.wantOK && !s.inRangeSince.Equal(s.now) {
				t.Fatal("confirmation did not restart")
			}
			s.read(0)
			s.read(0)
			panelView(t, s.panel, "OK")
		})
	}
}

func TestTunerHistoryAfterTargetChange(t *testing.T) {
	s := newTuningScreen()
	s.read(0)
	sendLibrary(&s.panel, '6')
	cutoff := s.now
	h := new(tuner.History)
	for i := range h {
		h[i].At = cutoff.Add(time.Duration(2-i) * 40 * time.Millisecond)
		h[i].Hz = s.sample.Hz
	}
	s.now = cutoff.Add(120 * time.Millisecond)
	s.sample.At, s.sample.Previous = s.now, h
	applyPackMessage(&s.panel, meterTick{})
	if !s.inRangeSince.Equal(h[1].At) || strings.Contains(s.View().Content, "OK") {
		t.Fatalf("expected confirmation to start at first post-change reading, got %v", s.inRangeSince)
	}
}

func TestTunerLockedHarmonics(t *testing.T) {
	for _, tc := range []struct {
		name             string
		target, multiple int
		strength, cents  float64
		recover          bool
	}{
		{"second", 5, 2, .05, 0, true},
		{"third flat", 5, 3, .15, -4, true},
		{"drop D", dropD, 3, .15, 4, true},
		{"pure octave", 5, 2, 0, 0, false},
		{"pure third harmonic", 5, 3, 0, 0, false},
		{"chromatic", chromatic, 2, .05, 0, false},
		{"guide", guide, 3, .15, 0, false},
		{"wrong string", 6, 2, .05, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTuningScreen()
			s.selectTarget(tc.target)
			f := 110.0
			if tc.target == dropD {
				f = 440 * math.Exp2(-31.0/12)
			}
			f *= math.Exp2(tc.cents / 1200)
			for step := range 5 {
				var x [tuner.Window]float32
				for i := range x {
					a := 2 * math.Pi * f * float64(i+step*tuner.Hop) / 48000
					x[i] = float32(.1 * (tc.strength*math.Sin(a) + math.Sin(float64(tc.multiple)*a)))
				}
				s.sample = tuner.Analyze(&x)
				s.now = s.now.Add(40 * time.Millisecond)
				s.sample.At, s.sample.Generation = s.now, s.generation
				applyPackMessage(&s.panel, meterTick{})
				if !(math.Abs(s.sample.Hz/f-float64(tc.multiple)) < .02) {
					t.Fatalf("original estimate changed: %+v", s.sample)
				}
				want := s.sample.Hz
				if tc.recover {
					want = f
				}
				if got := s.displayedPitch(); !(math.Abs(1200*math.Log2(got.Hz/want)) < 3) {
					t.Fatalf("got %+v want %.3f Hz", got, want)
				}
			}
			if tc.target > 0 && strings.Contains(s.View().Content, "OK") != (tc.recover && tc.cents == 0) {
				t.Fatal(s.View().Content)
			}
		})
	}
}

func TestTunerLockedHistory(t *testing.T) {
	s := newTuningScreen()
	s.selectTarget(5)
	h := new(tuner.History)
	s.now = s.now.Add(200 * time.Millisecond)
	for i := range 4 {
		h[i].At = s.now.Add(-time.Duration(i+1) * 40 * time.Millisecond)
		h[i].Hz, h[i].Candidate = 220, 110
	}
	s.sample = tuner.Reading{Generation: s.generation, At: s.now, Pitch: tuner.Pitch{Hz: 220}, Candidate: 110, Previous: h}
	applyPackMessage(&s.panel, meterTick{})
	panelView(t, s.panel, "110.00 Hz", "OK")
}

func TestTunerLowStringDecay(t *testing.T) {
	// Decay time 50 ms: just five usable windows before the RMS gate.
	// Test all start phases at the target and either side of confirmation.
	for _, offset := range []float64{0, -4, 4} {
		hz := 440 * math.Exp2(-31.0/12+offset/1200)
		for j := range 12 {
			s := newTuningScreen()
			s.selectTarget(dropD)
			for k := range 5 {
				var x [tuner.Window]float32
				for i := range x {
					sec := float64(k*tuner.Hop+i) / 48000
					a := float64(j)*math.Pi/6 + 2*math.Pi*hz*sec
					x[i] = float32(.075 * (math.Sin(a) + .45*math.Sin(2*a) + .23*math.Sin(3*a) + .15*math.Sin(5*a)) * math.Exp(-20*sec))
				}
				r := tuner.Analyze(&x)
				s.now = s.now.Add(time.Second * tuner.Hop / 48000)
				r.At, r.Generation = s.now, s.generation
				s.updatePitch(r)
				if r.Hz == 0 || math.Abs(s.history[0].Cents-offset) > .5 {
					t.Fatalf("phase %d window %d: got %.3f want %.1f ±0.5 cents", j, k, s.history[0].Cents, offset)
				}
			}
			if strings.Contains(s.View().Content, "OK  In tune") != (offset == 0) {
				t.Fatalf("offset %g phase %d\n%s", offset, j, s.View().Content)
			}
		}
	}
}

func TestTunerProgress(t *testing.T) {
	s := newTuningScreen()
	s.width, s.height = 80, 24
	// Chromatic never marks a string.
	for range 3 {
		s.read(0)
	}
	s.selectTarget(guide)
	panelView(t, s.panel, "0/6")
	for i := 6; i >= 1; i-- {
		c := float64(tunings[0].strings[i-1]-40) * 100
		for range 4 {
			s.read(c)
		}
		view := ansi.Strip(s.View().Content)
		if strings.Count(view, "✓") != 7-i {
			t.Fatal(view)
		}
	}
	panelView(t, s.panel, "6/6")
	s.selectTarget(6)
	s.width, s.height = 38, 10
	panelView(t, s.panel, "6/6")
	s.selectTarget(dropD)
	for range 3 {
		s.read(-200)
	}
	s.selectTarget(6)
	panelView(t, s.panel, "5/6")
	s.adjustReference("f8")
	panelView(t, s.panel, "0/6")
	s.adjustReference("f9")
	for range 3 {
		s.read(0)
	}
	panelView(t, s.panel, "1/6")
	s.selectTarget(guide)
	s.selectTarget(guide)
	panelView(t, s.panel, "0/6")
	for range 3 {
		s.read(-200)
	}
	panelView(t, s.panel, "1/6")
	s.toggleTuner()
	s.toggleTuner()
	panelView(t, s.panel, "0/6")
}

func TestTunerFineDirection(t *testing.T) {
	for _, c := range []float64{3.1, 3.5, 4} {
		if !strings.Contains(tunerHint(c), "↓") || !strings.Contains(tunerHint(-c), "↑") || tunerDirection(c) != "↓" || tunerDirection(-c) != "↑" {
			t.Fatal(c, tunerHint(c), tunerHint(-c))
		}
	}
}

func TestTunerNextUncheckedString(t *testing.T) {
	s := newTuningScreen()
	panelView(t, s.panel, "F6 Guide", "Tab S6")
	sendLibrary(&s.panel, tea.KeyTab)
	panelView(t, s.panel, "Fixed  S6  E2", "Tab S5")
	applyPackMessage(&s.panel, tea.KeyPressMsg{Code: tea.KeyTab, IsRepeat: true})
	for range 3 {
		s.read(0)
	}
	panelView(t, s.panel, "OK  In tune", "1/6", "Tab S5")
	showKeys(&s.panel, '1', tea.KeyTab)
	panelView(t, s.panel, "Fixed  S5  A2", "1/6", "Waiting for input")
	for range 3 {
		s.read(500)
	}
	showKeys(&s.panel, tea.KeyF6, tea.KeyTab)
	panelView(t, s.panel, "Fixed  S4  D3", "2/6")
	for _, cents := range []float64{1000, 1500, 1900, 2400} {
		for range 3 {
			s.read(cents)
		}
		sendLibrary(&s.panel, tea.KeyTab)
	}
	panelView(t, s.panel, "Fixed  S1  E4", "6/6", "Backspace")
	sendLibrary(&s.panel, tea.KeyBackspace)
	applyPackMessage(&s.panel, meterTick{})
	panelView(t, s.panel, "Fixed  S1  E4", "0/6", "Waiting for input", "Tab S6")
	if s.stablePitch() || !s.muted {
		t.Fatal("reset reused pitch or unmuted")
	}
}

func TestTunerTabUsesSelectedSet(t *testing.T) {
	s := newTuningScreen()
	showKeys(&s.panel, tea.KeyF6, tea.KeyF6, tea.KeyF6, 'd', tea.KeyTab)
	panelView(t, s.panel, "Half down Fixed  S6  D#2")
	s.confirmed = 0b011111
	sendLibrary(&s.panel, tea.KeyTab)
	panelView(t, s.panel, "Last S6", "5/6")
	if s.target != 6 || s.confirmed != 0b011111 {
		t.Fatal("last unchecked string was skipped")
	}
}

func TestTunerAutoStep(t *testing.T) {
	s := newTuningScreen()
	quiet := func(level tuner.InputLevel) {
		s.now = s.now.Add(80 * time.Millisecond)
		s.sample = tuner.Reading{Level: level, Generation: s.generation, At: s.now}
		applyPackMessage(&s.panel, meterTick{})
	}
	sendLibrary(&s.panel, 'a')
	panelView(t, s.panel, "Step  S6")
	for range 6 {
		s.read(0)
	}
	quiet(tuner.Weak)
	for range 4 {
		applyPackMessage(&s.panel, meterTick{})
	}
	panelView(t, s.panel, "Step  S6", "1/6")
	quiet(tuner.Present)
	for range 4 {
		quiet(tuner.Silent)
	}
	panelView(t, s.panel, "Step  S6")
	for range 3 {
		s.read(0)
	}
	for range 3 {
		quiet(tuner.Weak)
	}
	panelView(t, s.panel, "Step  S5", "1/6")
	sendLibrary(&s.panel, 'a')
	for range 3 {
		s.read(500)
	}
	for range 4 {
		quiet(tuner.Silent)
	}
	panelView(t, s.panel, "Fixed  S5", "2/6")
	if !s.muted || !s.controls.Muted() {
		t.Fatal("automatic step changed mute")
	}
}

func TestTunerRecheckAndZoom(t *testing.T) {
	s := newTuningScreen()
	showKeys(&s.panel, '6')
	for range 3 {
		s.read(0)
	}
	s.read(6)
	panelView(t, s.panel, "1/6")
	for range 3 {
		s.read(6)
	}
	panelView(t, s.panel, "Recheck", "±10", "0/6")
	s.width, s.height = 80, 24
	panelView(t, s.panel, "-10", "+10")
	for range 3 {
		s.read(30)
	}
	panelView(t, s.panel, "-50", "+50")
	for range 3 {
		s.read(0)
	}
	panelView(t, s.panel, "1/6", "OK")
	for range 4 {
		s.read(500)
	}
	panelView(t, s.panel, "1/6")
}

func TestTunerStepHistory(t *testing.T) {
	for _, level := range []tuner.InputLevel{tuner.Weak, tuner.Present} {
		s := newTuningScreen()
		sendLibrary(&s.panel, 'a')
		for range 3 {
			s.read(0)
		}
		var h tuner.History
		h[2].At, h[2].Hz = s.now, s.sample.Hz
		h[1].At, h[1].Level = s.now.Add(40*time.Millisecond), tuner.Weak
		h[0].At, h[0].Level = s.now.Add(120*time.Millisecond), level
		s.now = s.now.Add(200 * time.Millisecond)
		s.updatePitch(tuner.Reading{Generation: s.generation, At: s.now, Previous: &h, Level: tuner.Silent})
		if (s.target == 5) != (level == tuner.Weak) {
			t.Fatal("missed input between redraws", level, s.target)
		}
	}
}

func TestTunerStepDampedString(t *testing.T) {
	for offset := 0; offset < tuner.Hop; offset += tuner.Hop / 8 {
		t.Run(strconv.Itoa(offset), func(t *testing.T) {
			s := newTuningScreen()
			sendLibrary(&s.panel, 'a')
			for k := range 14 {
				var x [tuner.Window]float32
				for i := range x {
					n := i + k*tuner.Hop
					if n < 5*tuner.Hop+tuner.Window+offset {
						x[i] = float32(.1 * math.Sin(2*math.Pi*82.407*float64(n)/48000))
					}
				}
				r := tuner.Analyze(&x)
				s.now = s.now.Add(40 * time.Millisecond)
				r.At, r.Generation = s.now, s.generation
				s.updatePitch(r)
			}
			panelView(t, s.panel, "Step  S5", "1/6")
		})
	}
}

func TestTunerStepBetweenPolls(t *testing.T) {
	s := newTuningScreen()
	sendLibrary(&s.panel, 'a')
	for range 3 {
		s.read(0)
	}
	var h tuner.History
	h[5].At = s.now
	for i := range 5 {
		h[i].At, h[i].Level = s.now.Add(time.Duration(5-i)*40*time.Millisecond), tuner.Silent
	}
	s.now = s.now.Add(240 * time.Millisecond)
	s.updatePitch(tuner.Reading{Generation: s.generation, At: s.now, Previous: &h, Pitch: tuner.Pitch{Hz: 110}})
	panelView(t, s.panel, "Step  S5", "Waiting for input")
}

func TestTunerDriftAcrossSemitone(t *testing.T) {
	s := newTuningScreen()
	sendLibrary(&s.panel, '6')
	for _, c := range []float64{0, 0, 0, 49, 51, 49} {
		s.read(c)
	}
	panelView(t, s.panel, "Recheck", "0/6")
}
