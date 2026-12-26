package tui

import (
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/tuner"
)

func TestPanelTuner(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, strings.Repeat("音", 80), config.Preset{ModelFile: "a"})
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	send(size)
	key('t')
	if strings.Contains(p.View().Content, "[t]") || m.Generation() != 0 {
		t.Fatal("unavailable")
	}
	var result tuner.Reading
	p.latest = func() tuner.Reading { return result }
	for _, manual := range []bool{false, true} {
		if manual {
			key('b')
		}
		key('t')
		key('b')
		send(tea.KeyPressMsg{Code: 't', IsRepeat: true})
		check := func(want string) {
			t.Helper()
			view := p.View().Content
			lines := strings.Split(view, "\n")
			if len(lines) != 10 || !strings.Contains(view, want) || !strings.Contains(view, "TUNER / DRY") || !strings.Contains(view, "Muted") || m.Bypassed() != manual {
				t.Fatal(view)
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > 38 {
					t.Fatal(l)
				}
			}
		}
		check("Play one string at a time")
		m.PublishPeaks(dsp.Peaks{Input: 1, Output: 1})
		result = tuner.Reading{Generation: m.Generation(), At: time.Now(), Pitch: tuner.Pitch{Note: "F6", Hz: 1399.99, Cents: 3.8}}
		send(meterTick{})
		check("1399.99 Hz")
		check("CLIP")
		result.At = time.Now().Add(-250 * time.Millisecond)
		send(meterTick{})
		check("one string")
		result.At = time.Now()
		send(meterTick{})
		check("1399.99 Hz")
		key('t')
		key('t')
		send(meterTick{})
		check("one string")
		result.Generation = m.Generation()
		send(meterTick{})
		check("1399.99 Hz")
		result.Pitch = tuner.Pitch{}
		send(meterTick{})
		check("one string")
		for _, msg := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}} {
			key('u')
			send(msg)
			key('t')
			key('u')
			send(tea.FocusMsg{})
			send(size)
			check("Muted")
		}
		key('u')
		key('m')
		key('t')
		if m.Generation()%2 != 0 || m.Bypassed() != manual || !p.muted {
			t.Fatal(p)
		}
	}
}

func tunerWithinRange(view string) bool {
	return strings.Contains(view, "In range") || strings.Contains(view, "OK")
}

func TestTunerRows(t *testing.T) {
	for c, want := range map[float64]string{-10: "Flat", -3.1: "Fine tune", -3: "In range", 3: "In range", 3.1: "Fine tune", 10: "Sharp"} {
		value := tunerHint(c)
		if !strings.Contains(value, want) {
			t.Error(value)
		}
	}
	p := newDemo()
	p.width, p.height = 38, 10
	next, _ := p.Update(tea.KeyPressMsg{Code: 't'})
	if strings.Contains(next.View().Content, "[t]") || p.controls.Generation() != 0 {
		t.Fatal("demo")
	}
}

func TestTunerExpiryBetweenTicks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m dsp.Mono
		p := newPanel(&m.Controls, "BYPASS", config.Preset{})
		p.width, p.height = 38, 10
		send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
		var result tuner.Reading
		p.latest = func() tuner.Reading { return result }
		send(tea.KeyPressMsg{Code: 't'})
		result = tuner.Reading{Generation: m.Generation(), At: time.Now(), Pitch: tuner.Pitch{Note: "A4", Hz: 440}}
		time.Sleep(240 * time.Millisecond)
		send(meterTick{})
		if !strings.Contains(ansi.Strip(p.View().Content), "Input A4") {
			t.Fatal("missing pitch")
		}
		time.Sleep(10 * time.Millisecond)
		// A key can trigger a redraw before another meter tick arrives.
		send(tea.KeyPressMsg{Code: 'u'})
		view := p.View().Content
		if strings.Contains(ansi.Strip(view), "Input A4") || !strings.Contains(view, "one string") || !strings.Contains(view, "Live") {
			t.Fatal(view)
		}
	})
}

func TestTunerTargets(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{InputDB: -12, OutputDB: -6})
	p.width, p.height = 38, 10
	var pitch tuner.Pitch
	p.latest = func() tuner.Reading { return tuner.Reading{Generation: m.Generation(), At: time.Now(), Pitch: pitch} }
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	check := func(want ...string) {
		t.Helper()
		send(meterTick{})
		view := ansi.Strip(p.View().Content)
		for _, word := range want {
			if !strings.Contains(view, word) {
				t.Fatalf("missing %q\n%s", word, view)
			}
		}
		if strings.Contains(view, "MODEL") || strings.Count(view, "\n") >= p.height {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > p.width-1 {
				t.Fatal(line)
			}
		}
	}
	key('t')
	for i, hz := range []float64{329.628, 246.942, 195.998, 146.832, 110, 82.407, 73.416} {
		key([]rune("123456d")[i])
		pitch = tuner.Pitch{Note: []string{"E4", "B3", "G3", "D3", "A2", "E2", "D2"}[i], Hz: hz}
		check("In range", "─●─")
	}
	key('6')
	check("S6  E2", "D2", "-200.0", "Check string", "− <")
	pitch = tuner.Pitch{Note: "E2", Hz: 82.407}
	key('d')
	check("S6  D2", "+200.0", "Check string", "> +")
	pitch = tuner.Pitch{Note: "F6", Hz: 1399.99}
	for _, size := range []tea.WindowSizeMsg{{Width: 38, Height: 10}, {Width: 39, Height: 12}, {Width: 38, Height: 14}, {Width: 80, Height: 24}} {
		send(size)
		check("Check string and target", "Input F6", "Drop D")
		if p.height >= 14 {
			check("6:D2")
		}
	}
	pitch = tuner.Pitch{Note: "A2", Hz: 110}
	key('0')
	check("Auto", "In range", "6:E2")
	key(tea.KeyDown)
	key(tea.KeyRight)
	key('6')
	key('0')
	key('t')
	send(tea.KeyPressMsg{Code: '0', IsRepeat: true})
	if p.input != -12 || p.output != -6 || p.outputSelected || !p.muted || !strings.Contains(p.View().Content, "MODEL") {
		t.Fatal(p.View().Content)
	}
	key('t')
	check("Auto")
	pitch.Hz = 110 * math.Exp2(3.04/1200)
	check("+3.0 cents", "In range", "─●─")
	pitch.Hz = 110 * math.Exp2(-3.06/1200)
	send(meterTick{}) // Two new readings move the three-point median.
	check("-3.1 cents", "Fine tune")
	key('6')
	key('t')
	key('t')
	check("Fixed  S6")
}

func TestTunerGuide(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 38, Height: 10}, {Width: 38, Height: 14}, {Width: 100, Height: 30}} {
		var m dsp.Mono
		p := newPanel(&m.Controls, "Amp", config.Preset{ModelFile: "amp", InputDB: -12, OutputDB: -6})
		now := time.Unix(100, 0)
		p.tunerNow = func() time.Time { return now }
		pitch := tuner.Pitch{Note: "D2", Hz: 440 * math.Exp2(-31.0/12)}
		p.latest = func() tuner.Reading { return tuner.Reading{Generation: m.Generation(), At: now, Pitch: pitch} }
		send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
		key := func(code rune) { send(tea.KeyPressMsg{Code: code}) }
		send(size)
		key('b')
		key('t')
		check := func(inRange bool, want ...string) {
			t.Helper()
			now = now.Add(100 * time.Millisecond)
			send(meterTick{})
			view := ansi.Strip(p.View().Content)
			if tunerWithinRange(view) != inRange || !m.Muted() || !m.Bypassed() || p.input != -12 || p.output != -6 || p.clicking || p.click.BPM != 120 {
				t.Fatal(view)
			}
			if size.Height == 10 && p.clipHint() != "" {
				want = append(want, "0 Auto", "r Clear")
			} else {
				want = append(want, "0 Chromatic", "d S6 D2")
			}
			for _, s := range append(want, "Muted", "Input "+pitch.Note, "Target", "F6", "1–6", "m Mute", "u Unmute", "t Back", "q Quit") {
				if !strings.Contains(view, s) {
					t.Fatalf("missing %q\n%s", s, view)
				}
			}
			if strings.Count(view, "\n") >= size.Height {
				t.Fatal(view)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) >= size.Width {
					t.Fatal(line)
				}
			}
		}
		check(true, "Chromatic Auto  D2", "+0.0 cents")
		key('6')
		check(false, "Standard Fixed  S6  E2", "-200.0 cents", "Check string", "− <")
		key(tea.KeyF6)
		send(tea.KeyPressMsg{Code: tea.KeyF6, IsRepeat: true})
		check(false, "Standard Guide", "Select a string")
		pitch = tuner.Pitch{Note: "D#2", Hz: 440 * math.Exp2(-30.0/12)}
		check(false, "Standard Guide  S6  E2", "-100.0 cents")
		pitch.Hz *= math.Exp2(-0.1 / 1200)
		check(false, "Select a string")
		pitch = tuner.Pitch{Note: "A3", Hz: 220} // midway between G3 and B3
		check(false, "Select a string")
		if strings.Contains(p.View().Content, "●") || strings.Contains(p.View().Content, "cents") {
			t.Fatal(p.View().Content)
		}
		pitch = tuner.Pitch{Note: "D2", Hz: 440 * math.Exp2(-31.0/12)}
		key(tea.KeyF6)
		check(true, "Drop D Guide  S6  D2", "+0.0 cents")
		key('6')
		check(true, "Drop D Fixed  S6  D2")
		key(tea.KeyF6)
		key(tea.KeyF6)
		pitch = tuner.Pitch{Note: "D#2", Hz: 440 * math.Exp2(-30.0/12)}
		check(true, "Half down Guide  S6  D#2")
		for i, note := range []string{"D#4", "A#3", "F#3", "C#3", "G#2", "D#2"} {
			key('1' + rune(i))
			pitch = tuner.Pitch{Note: note, Hz: 440 * math.Exp2(float64([]int{63, 58, 54, 49, 44, 39}[i]-69)/12)}
			check(true, "Half down Fixed", "S"+string('1'+rune(i))+"  "+note)
		}
		key('d')
		check(false, "S6  D2", "+100.0 cents")
		key('6')
		check(true, "Half down Fixed  S6  D#2")
		key(tea.KeyF6)
		for _, set := range []string{"Full down", "Drop C", "Open G", "DADGAD"} {
			key(tea.KeyF6)
			check(false, set+" Guide")
		}
		key(tea.KeyF6)
		key('k')
		key('b')
		key(tea.KeyRight)
		pitch = tuner.Pitch{Note: "E2", Hz: 440 * math.Exp2(-29.0/12)}
		check(true, "Standard Guide  S6  E2")
		check(true, "Standard Guide  S6  E2")
		pitch = tuner.Pitch{Note: "A3", Hz: 220}
		check(false, "Select a string")
		pitch = tuner.Pitch{Note: "E2", Hz: 440 * math.Exp2((-29.0+.12)/12)}
		check(false, "Standard Guide  S6  E2", "+12.0 cents", "Tune down")
		key('0')
		pitch = tuner.Pitch{Note: "E2", Hz: 440 * math.Exp2(-29.0/12)}
		check(true, "Chromatic")

		// Exercise the widest valid numeric fields with both clip flags.
		m.PublishPeaks(dsp.Peaks{Input: 1, Output: 1})
		key('d')
		pitch = tuner.Pitch{Note: "C#6", Hz: 440 * math.Exp2(16.0/12)}
		check(false, "S6  D2", "+4700.0 cents", "> +", "CLIP")
		key('1')
		pitch = tuner.Pitch{Note: "C2", Hz: 440 * math.Exp2(-33.0/12)}
		check(false, "S1  E4", "-2800.0 cents", "− <")
	}
}

func TestTunerHistory(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{})
	p.width, p.height = 38, 10
	now := time.Unix(100, 0)
	p.tunerNow = func() time.Time { return now }
	var r tuner.Reading
	p.latest = func() tuner.Reading { return r }
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(code rune) { send(tea.KeyPressMsg{Code: code}) }
	read := func(note string, cents float64) {
		now = now.Add(40 * time.Millisecond)
		base := 110.0
		if note == "B2" {
			base *= math.Exp2(2.0 / 12)
		}
		r = tuner.Reading{At: now, Generation: p.generation, Pitch: tuner.Pitch{Note: note, Hz: base * math.Exp2(cents/1200), Cents: cents}}
		send(meterTick{})
	}
	check := func(inRange bool, want ...string) {
		t.Helper()
		view := ansi.Strip(p.View().Content)
		if tunerWithinRange(view) != inRange {
			t.Fatal(view)
		}
		for _, s := range want {
			if !strings.Contains(view, s) {
				t.Fatalf("missing %q\n%s", s, view)
			}
		}
	}
	key('t')
	read("A2", 0)
	read("A2", 2)
	read("A2", 20)
	check(true, "+2.0 cents", "110.13 Hz", "─●─")
	for range 3 {
		send(meterTick{})
		check(true, "+2.0 cents")
	}
	read("A2", 16)
	check(false, "+16.0 cents", "Tune down")
	read("A2", 0)
	read("A2", 0)
	key('5')
	send(meterTick{})
	check(false, "one string")
	read("A2", -12)
	check(false, "-12.0 cents", "Tune up")
	read("A2", 0)
	read("A2", 0)
	r.Pitch = tuner.Pitch{}
	send(meterTick{})
	check(false, "one string")
	read("A2", 15)
	check(false, "+15.0 cents")
	read("A2", 0)
	read("A2", 0)
	now = r.At.Add(tuner.MaxAge - time.Nanosecond)
	check(true)
	now = now.Add(time.Nanosecond)
	check(false, "one string")
	read("A2", 16)
	check(false, "+16.0 cents")
	key('0')
	read("A2", 0)
	read("A2", 0)
	read("B2", 12)
	check(false, "B2", "+12.0 cents")
	key('t')
	key('t')
	send(meterTick{})
	check(false, "one string")
	read("B2", 0)
	check(true, "B2")
}

func TestTunerTargetRejectsPendingReading(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{})
	p.width, p.height = 38, 10
	now := time.Unix(100, 0)
	p.tunerNow = func() time.Time { return now }
	var r tuner.Reading
	p.latest = func() tuner.Reading { return r }
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	send(tea.KeyPressMsg{Code: 't'})
	send(tea.KeyPressMsg{Code: tea.KeyF6})
	r = tuner.Reading{At: now.Add(40 * time.Millisecond), Generation: p.generation,
		Pitch: tuner.Pitch{Note: "D2", Hz: 440 * math.Exp2(-31.0/12)}}
	// A result arrived after the last tick, but before switching to Drop D.
	now = now.Add(70 * time.Millisecond)
	send(tea.KeyPressMsg{Code: tea.KeyF6})
	now = now.Add(30 * time.Millisecond)
	send(meterTick{})
	if view := ansi.Strip(p.View().Content); tunerWithinRange(view) || strings.Contains(view, "Input D2") {
		t.Fatalf("pre-selection reading used for the new target\n%s", view)
	}
	r.At = now
	send(meterTick{})
	if view := ansi.Strip(p.View().Content); !tunerWithinRange(view) || !strings.Contains(view, "S6  D2") {
		t.Fatal(view)
	}
}

func TestTunerGuideCandidates(t *testing.T) {
	for set, notes := range [][6]int{{64, 59, 55, 50, 45, 40}, {64, 59, 55, 50, 45, 38}, {63, 58, 54, 49, 44, 39}} {
		d := tunerDisplay{set: set, target: guide}
		for i, midi := range notes {
			for _, offset := range []float64{-100.01, -100, 0, 100, 100.01} {
				hz := 440 * math.Exp2((float64(midi-69)+offset/100)/12)
				want := i + 1
				if math.Abs(offset) > 100 {
					want = 0
				}
				if got := d.stringFor(hz, 440); got != want {
					t.Errorf("set=%d MIDI=%d offset=%g got string %d want %d", set, midi, offset, got, want)
				}
			}
			if i > 0 {
				mid := float64(notes[i-1]+midi) / 2
				if got := d.stringFor(440*math.Exp2((mid-69)/12), 440); got != 0 {
					t.Errorf("set=%d midpoint=%g got string %d", set, mid, got)
				}
			}
		}
	}
}

func TestTunerReference(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{})
	p.width, p.height = 38, 10
	now := time.Unix(100, 0)
	p.tunerNow = func() time.Time { return now }
	var r tuner.Reading
	p.latest = func() tuner.Reading { return r }
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	read := func(hz float64) {
		now = now.Add(50 * time.Millisecond)
		r = tuner.Reading{Generation: p.generation, At: now, Pitch: tuner.PitchAt(hz, 440)}
		send(meterTick{})
	}
	check := func(inRange bool, want ...string) {
		t.Helper()
		view := ansi.Strip(p.View().Content)
		if !m.Muted() || strings.Count(view, "\n") != 9 || tunerWithinRange(view) != inRange {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 37 {
				t.Fatal(line)
			}
		}
		for _, s := range append(want, "Muted", "F7−", "F8+", "F9=440 Hz", "F6", "1–6", "d S6 D2", "m Mute", "u Unmute", "t Back", "q Quit") {
			if !strings.Contains(view, s) {
				t.Fatalf("missing %q\n%s", s, view)
			}
		}
	}
	key(tea.KeyF8) // unavailable outside the tuner
	key('t')
	check(false, "A4=440 Hz")
	read(440)
	read(440)
	read(440)
	check(true, "440.00 Hz")
	key(tea.KeyF8)
	key(tea.KeyF8)
	send(tea.KeyPressMsg{Code: tea.KeyF8, IsRepeat: true})
	send(meterTick{})
	check(false, "A4=442 Hz", "one string")
	read(440)
	check(false, "Input A4", "440.00 Hz", "-7.9 cents", "Tune up")
	read(442)
	check(true, "A4=442 Hz", "442.00 Hz", "+0.0 cents")
	key('5')
	read(110)
	check(false, "S5  A2", "110.00 Hz", "-7.9 cents")
	read(110.5)
	check(true, "S5  A2", "+0.0 cents")
	key('t')
	key('t')
	check(false, "A4=442 Hz")
	for range 10 {
		key(tea.KeyF7)
	}
	read(108)
	check(true, "A4=432 Hz", "Input A2", "108.00 Hz", "+0.0 cents")
	key(tea.KeyF6)
	read(108)
	check(true, "S5  A2", "+0.0 cents")
	read(102) // within a semitone of 108 Hz, outside one from 110 Hz
	check(false, "S5  A2", "Tune up")
	key('5')
	read(108)
	check(true, "S5  A2", "+0.0 cents")
	key(tea.KeyF9)
	check(false, "A4=440 Hz", "S5  A2")
	read(108)
	check(false, "S5  A2", "-31.8 cents")
	for range 12 {
		key(tea.KeyF7)
	}
	key('0')
	read(450)
	check(false, "A4=430 Hz", "Input A#4", "450.00 Hz")
	for range 22 {
		key(tea.KeyF8)
	}
	read(450)
	check(true, "A4=450 Hz", "Input A4")
	key(tea.KeyF8)
	check(true, "A4=450 Hz")
	key(tea.KeyF9)
	check(false, "A4=440 Hz")
}

func TestTunerReferenceSession(t *testing.T) {
	p, session := testLibrary(t)
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	for _, key := range []rune{'t', tea.KeyF8, 'z', 'l', tea.KeyF6, '5', 't'} {
		next, _ := p.Update(tea.KeyPressMsg{Code: key})
		p = next.(panel)
	}
	var m dsp.Mono
	next := newPanel(&m.Controls, "Amp", config.Preset{})
	next.attachLibrary(session, p.browser.original)
	if next.tunerA4 != 441 || !next.silentTuner || !next.compactTuner || next.target != 5 {
		t.Fatal("lost tuning reference on panel replacement")
	}
	fresh, _ := testLibrary(t)
	if fresh.tunerA4 != 440 {
		t.Fatal("tuning reference leaked into a new session")
	}
}

func TestTunerWorkerSwitch(t *testing.T) {
	p := newDemo()
	var states []bool
	p.setTuning = func(on bool) { states = append(states, on) }
	p.toggleTuner()
	p.toggleTuner()
	if len(states) != 2 || !states[0] || states[1] {
		t.Fatal(states)
	}
}
