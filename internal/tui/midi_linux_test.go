package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/tuner"
)

func TestMIDIStream(t *testing.T) {
	if !ValidMIDIPath("/dev/snd/midiC12D0") || ValidMIDIPath("/dev/snd/midiC0D0/../pcm") || ValidMIDIPath("") {
		t.Fatal("path")
	}
	for _, idle := range []bool{false, true} {
		var pipe [2]int
		if err := syscall.Pipe2(pipe[:], syscall.O_NONBLOCK); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		var events []midiEvent
		lost := false
		go func() {
			defer close(done)
			defer syscall.Close(pipe[0])
			readMIDI(ctx, pipe[0], func(m tea.Msg) {
				if _, ok := m.(midiLost); ok {
					lost = true
					return
				}
				events = append(events, m.(midiEvent))
			})
		}()
		if idle {
			cancel()
		} else {
			// Running status, interleaved clock, other channels and SysEx.
			if _, err := syscall.Write(pipe[1], []byte{0xb0, 20, 0xf8, 127, 21, 0, 0xb1, 7, 30, 0xc0, 2, 3, 0xf0, 1, 2, 0xf7, 0xb0, 11, 0x90, 1, 2}); err != nil {
				t.Fatal(err)
			}
		}
		syscall.Close(pipe[1])
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("reader did not exit")
		}
		cancel()
		if !idle && !slices.Equal(events, []midiEvent{{false, 20, 127, 0}, {false, 21, 0, 0}, {false, 7, 30, 1}, {true, 2, 0, 0}, {true, 3, 0, 0}}) {
			t.Fatal(events)
		}
		// The closed writer ends input like an unplugged device. Shutdown does not.
		if lost == idle {
			t.Fatal("loss reported", lost, "idle", idle)
		}
	}
}

func TestMIDIUnavailableNotice(t *testing.T) {
	// An invalid path never reaches open, so no device is touched.
	got := make(chan tea.Msg, 1)
	stop := startMIDI(t.Context(), "/dev/snd/pcmC0D0p", func(m tea.Msg) { got <- m })
	defer stop()
	select {
	case m := <-got:
		if _, ok := m.(midiLost); !ok {
			t.Fatal(m)
		}
	case <-time.After(time.Second):
		t.Fatal("no loss report")
	}
	p, _ := testLibrary(t)
	m, _ := p.Update(midiLost{})
	p = m.(panel)
	if !strings.Contains(p.View().Content, "MIDI unavailable") {
		t.Fatal(p.View().Content)
	}
}

func TestMIDIAmpAndDepth(t *testing.T) {
	p, s := midiPresets(t)
	s.Show.Bindings = []library.Binding{{Action: "Amp Gain", CC: 32, Low: -12, High: 6}, {Action: "Chorus Depth", CC: 33, High: 100}}
	before := p.controls.Settings()
	before.FX = before.FX.WithDefaults()
	before.FX.Chorus.Enabled = true
	if err := p.controls.UpdateLiveEffects(before); err != nil {
		t.Fatal(err)
	}
	in, out := p.input, p.output
	for _, v := range []byte{127, 64, 0} {
		applyPackMessage(&p, midiEvent{number: 32, value: v})
		applyPackMessage(&p, midiEvent{number: 33, value: v})
		want := before
		want.Blocks[0].AmpGain.DB = -12 + (int(v)*18+63)/127
		want.FX.Chorus.Depth = (100*int(v) + 63) / 127
		if got := p.controls.Settings(); got != want || p.input != in || p.output != out || !p.muted {
			t.Fatal(v, got.Blocks[0].AmpGain, got.FX.Chorus)
		}
	}
}

func TestMIDIMixPedals(t *testing.T) {
	p, s := midiPresets(t)
	for _, action := range []string{"Delay Mix", "Chorus Mix"} {
		b, _ := s.Show.Binding(action)
		if b.Low != 0 || b.High != 50 {
			t.Fatal(b)
		}
		b.Low, b.High, b.CC = 10, 80, 31
		s.Show.Bindings = []library.Binding{b}
		send := func(value byte) { applyPackMessage(&p, midiEvent{number: 31, value: value}) }
		send(127)
		before := p.controls.Settings()
		if before.FX != (dsp.FX{}) {
			t.Fatal("enabled bypassed effect")
		}
		edit := before
		edit.FX = edit.FX.WithDefaults()
		edit.FX.Delay.Enabled, edit.FX.Chorus.Enabled = true, true
		if err := p.controls.UpdateLiveEffects(edit); err != nil {
			t.Fatal(err)
		}
		for _, v := range []byte{0, 1, 63, 64, 126, 127, 0} {
			send(v)
			want := edit.FX
			mix := float32(1270+70*int(v)) / 12700
			if action == "Delay Mix" {
				want.Delay.Mix = mix
			} else {
				want.Chorus.Mix = mix
			}
			if got := p.controls.Settings().FX; got != want || !p.muted {
				t.Fatal(action, v, got, want)
			}
		}
		if err := p.controls.UpdateLiveEffects(before); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMIDIHelpSearch(t *testing.T) {
	p, s := midiPresets(t)
	s.Show.Bindings = []library.Binding{{Action: "Delay", CC: 30}}
	applyPackMessage(&p, midiEvent{number: 30, value: 127})
	if !p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("expected held delay")
	}
	output := p.output
	showKeys(&p, '?', '/', 'g')
	applyPackMessage(&p, midiEvent{number: 30})
	if p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("lost pedal release during search")
	}
	applyPackMessage(&p, midiEvent{number: 7, value: 127})
	cmd := applyPackMessage(&p, midiEvent{program: true})
	showKeys(&p, 'u', 'q')
	if cmd != nil || !p.help || p.helpSearch == nil || p.helpSearch.query != "guq" ||
		p.browser.switching || p.quitting || !p.muted || p.output != output {
		t.Fatal("MIDI interrupted Help search", p.View().Content)
	}
	showKeys(&p, tea.KeyEsc, tea.KeyEsc)
	applyPackMessage(&p, midiEvent{number: 7, value: 127})
	if p.output != dsp.MaxGainDB {
		t.Fatal("MIDI still blocked after closing Help")
	}
}

func TestMIDIControls(t *testing.T) {
	p, _ := testLibrary(t)
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	cc := func(n, v byte) {
		m, _ := p.Update(midiEvent{number: n, value: v})
		p = m.(panel)
		if !p.muted || !p.controls.Muted() {
			t.Fatal("unmuted")
		}
	}
	cc(7, 0)
	cc(11, 127)
	cc(20, 0)
	if p.output != dsp.MinGainDB || p.input != dsp.MaxGainDB || !p.controls.Settings().Blocks[0].Bypass {
		t.Fatal("gain/bypass")
	}
	cc(20, 64)
	cc(64, 127)
	next, _ := p.Update(tea.KeyPressMsg{Code: 'd'})
	p = next.(panel)
	cc(64, 127)
	if !p.tuning() || p.target != dropD || p.controls.Settings().Blocks[0].Bypass {
		t.Fatal("tuner or block")
	}
	cc(64, 0)
	if p.tuning() {
		t.Fatal("still tuning")
	}
	cc(64, 127)
	if !p.tuning() || p.target != dropD {
		t.Fatal("MIDI should remember Drop D")
	}
	cc(64, 0)
	p.blurred = true
	cc(7, 127)
	if p.output != dsp.MinGainDB {
		t.Fatal("blur")
	}
}
func midiPresets(t *testing.T) (panel, *library.Session) {
	t.Helper()
	p, s := testLibrary(t)
	q := p.currentPreset()
	for _, name := range []string{"a", "b", "c"} {
		q.Name = name
		if err := library.SaveAs(s.Dir, name+".json", q); err != nil {
			t.Fatal(err)
		}
		if err := s.IncludeSaved(name + ".json"); err != nil {
			t.Fatal(err)
		}
	}
	return p, s
}

func TestMIDIPreset(t *testing.T) {
	p, s := midiPresets(t)
	for _, step := range []struct {
		event midiEvent
		want  string
	}{
		{midiEvent{program: true, number: 1}, "b"},
		{midiEvent{number: 80, value: 127}, "c"},
		{midiEvent{number: 80, value: 127}, "a"},
		{midiEvent{number: 81, value: 127}, "c"},
	} {
		s.Next = nil
		m, cmd := p.Update(step.event)
		if cmd == nil {
			t.Fatal("missing switch")
		}
		if _, again := m.Update(midiEvent{number: 7, value: 127}); again != nil {
			t.Fatal("busy")
		}
		m, _ = m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
		if m.(panel).browser.queued != "" {
			t.Fatal("stale draft queued")
		}
		m, _ = m.Update(cmd())
		if !m.(panel).muted || s.Next == nil || s.Next.Preset.Name != step.want || !s.Next.Mono.Muted() {
			t.Fatalf("want %s", step.want)
		}
		p = sessionPanel(s.Next, s)
	}
}

func TestMIDIDuplicateRig(t *testing.T) {
	p, s := testLibrary(t)
	q := p.currentPreset()
	for _, file := range []string{"a.json", "b.json", "c.json"} {
		if file == "c.json" {
			q.Name = "third"
		}
		if err := library.SaveAs(s.Dir, file, q); err != nil {
			t.Fatal(err)
		}
		if err := s.IncludeSaved(file); err != nil {
			t.Fatal(err)
		}
	}
	// A and B contain identical JSON. PC 1 selects B, so next must select C.
	for _, event := range []midiEvent{{program: true, number: 1}, {number: 80, value: 127}} {
		s.Next = nil
		m, cmd := p.Update(event)
		if cmd == nil {
			t.Fatal("missing switch")
		}
		m.Update(cmd())
		if s.Next == nil {
			t.Fatal("no preset")
		}
		p = sessionPanel(s.Next, s)
	}
	if s.Next.Preset.Name != "third" {
		t.Fatal("stuck on duplicate Rig")
	}
}

func TestMIDILatestPreset(t *testing.T) {
	p, s := midiPresets(t)
	pc := func(n byte) midiEvent { return midiEvent{program: true, number: n} }
	next := midiEvent{number: 80, value: 127}
	prev := midiEvent{number: 81, value: 64}
	m, load := p.Update(pc(0))
	// Even a result already on its way to the UI must not be applied.
	stale := load()
	for _, event := range []midiEvent{next, next, pc(0), prev, prev, pc(99), {number: 80, value: 0}, {number: 7, value: 127}} {
		var cmd tea.Cmd
		m, cmd = m.Update(event)
		if cmd != nil || s.Next != nil {
			t.Fatal("parallel preparation")
		}
	}
	checkLibraryView(t, m.(panel), "Apply preparing", `"b"`)
	m, last := m.Update(stale)
	checkLibraryView(t, m.(panel), "Apply preparing", `"b"`)
	if last == nil || s.Next != nil || m.(panel).output != p.output {
		t.Fatal("stale result applied or gain changed")
	}
	m, _ = m.Update(last())
	if s.Next == nil || s.Next.Preset.Name != "b" || !s.Next.Mono.Muted() || !m.(panel).muted {
		t.Fatal("expected muted B")
	}
}

func TestMIDICancelInFlight(t *testing.T) {
	p, s := midiPresets(t)
	started := make(chan struct{})
	s.PreparePlayback = func(ctx context.Context, q config.Preset, _ int) (*library.Ready, error) {
		if q.Name == "a" {
			close(started)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
				return nil, context.DeadlineExceeded
			}
		}
		return library.Prepare(q)
	}
	m, load := p.Update(midiEvent{program: true})
	result := make(chan tea.Msg, 1)
	go func() { result <- load() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not start")
	}
	m, _ = m.Update(midiEvent{number: 80, value: 127})
	m, _ = m.Update(midiEvent{number: 80, value: 127})
	stale := (<-result).(libraryResult)
	if stale.err != context.Canceled {
		t.Fatal("worker not canceled", stale.err)
	}
	m, cmd := m.Update(stale)
	if cmd == nil {
		t.Fatal("missing replacement")
	}
	m.Update(cmd())
	if s.Next == nil || s.Next.Preset.Name != "c" {
		t.Fatal("next twice must select C")
	}
}

func TestMIDICancelPending(t *testing.T) {
	for _, stop := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 1, Height: 1}, tea.KeyPressMsg{Code: tea.KeyEsc}, tea.KeyPressMsg{Code: 'm', Text: "m"}} {
		p, s := midiPresets(t)
		p.mute(false)
		s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) {
			t.Fatal("evaluated canceled target")
			return nil, nil
		}
		m, load := p.Update(midiEvent{program: true})
		m, _ = m.Update(midiEvent{program: true, number: 1})
		m, _ = m.Update(stop)
		m, _ = m.Update(midiEvent{program: true, number: 2})
		m, cmd := m.Update(load())
		if cmd != nil || s.Next != nil || m.(panel).browser.busy {
			t.Fatalf("switch after %T", stop)
		}
		if key, ok := stop.(tea.KeyPressMsg); !ok || key.Code != tea.KeyEsc {
			if !p.controls.Muted() {
				t.Fatalf("unmuted after %T", stop)
			}
		}
	}
}

func TestMIDISupersedeBeforeFade(t *testing.T) {
	p, s := midiPresets(t)
	p.mute(false)
	var started string
	s.Evaluate = func(ctx context.Context, _ config.Preset, next *library.Ready) (*library.Fade, error) {
		return &library.Fade{Mono: next.Mono, Start: func() library.PollFade {
			if ctx.Err() != nil || started != "" {
				t.Fatal("stale or duplicate fade")
			}
			started = next.Preset.Name
			return func() (bool, bool) { return true, true }
		}}, nil
	}
	pc := func(n byte) midiEvent { return midiEvent{program: true, number: n} }
	m, first := p.Update(pc(0))
	stale := first()
	m, _ = m.Update(pc(1))
	m, second := m.Update(stale)
	if second == nil || started != "" {
		t.Fatal("did not discard prepared fade")
	}
	m, cmd := m.Update(second())
	if cmd != nil || started != "b" {
		t.Fatal("wrong fade", started)
	}
	m, cmd = m.Update(pc(2))
	if cmd != nil || m.(panel).browser.queued != "" {
		t.Fatal("replaced a published fade")
	}
	m, _ = m.Update(meterTick{})
	if m.(panel).browser.original.Name != "b" || s.Next != nil {
		t.Fatal("handoff")
	}
}

func BenchmarkMIDIRig(b *testing.B) {
	entries := make([]library.Entry, library.MaxEntries)
	for i := range entries {
		entries[i].Kind = "rig"
		entries[i].Path = "other"
	}
	entries[len(entries)-1].Path = "last"
	b.ReportAllocs()
	for b.Loop() {
		if e := midiRig(entries, "last", midiEvent{number: 80, value: 127}); e == nil || e.Path != "other" {
			b.Fatal("wrap")
		}
	}
}

func TestMIDIMuteCancelsWhileMuted(t *testing.T) {
	p, s := midiPresets(t)
	m, first := p.Update(midiEvent{program: true})
	m, _ = m.Update(midiEvent{program: true, number: 1})
	m, _ = m.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	m, cmd := m.Update(first())
	if cmd != nil || s.Next != nil || m.(panel).browser.busy || !p.controls.Muted() {
		t.Fatal("mute left a MIDI switch pending")
	}
}

func TestMIDILatestInvalidKeepsOriginal(t *testing.T) {
	p, s := midiPresets(t)
	m, first := p.Update(midiEvent{program: true})
	stale := first()
	m, _ = m.Update(midiEvent{program: true, number: 1})
	if err := os.Remove(filepath.Join(s.Dir, "b.json")); err != nil {
		t.Fatal(err)
	}
	m, last := m.Update(stale)
	if last == nil {
		t.Fatal("missing replacement")
	}
	m, cmd := m.Update(last())
	got := m.(panel)
	if cmd != nil || s.Next != nil || got.controls != p.controls || got.browser.busy || got.browser.status == "" || got.browser.original.Name != "original" {
		t.Fatal("failed replacement did not preserve original")
	}
}

func TestMIDILearnedNextDuringPreparation(t *testing.T) {
	p, s := midiPresets(t)
	s.Show.Bindings = []library.Binding{{Action: "Next Rig", CC: 31}}
	load := applyPackMessage(&p, midiEvent{program: true})
	stale := load()
	applyPackMessage(&p, midiEvent{number: 31, value: 127})
	last := applyPackMessage(&p, stale)
	if last == nil {
		t.Fatal("ignored next during preparation")
	}
	applyPackMessage(&p, last())
	if s.Next == nil || s.Next.Preset.Name != "b" {
		t.Fatal("wrong target")
	}
}

func TestMIDILearnedToggleRestart(t *testing.T) {
	p, s := midiPresets(t)
	s.Show.Bindings = []library.Binding{{Action: "Next Rig", CC: 31, Toggle: true}}
	for i, value := range []byte{127, 0, 127} {
		load := applyPackMessage(&p, midiEvent{number: 31, value: value})
		if load == nil {
			t.Fatal("missed edge", i)
		}
		applyPackMessage(&p, load())
		if s.Next == nil || s.Next.Preset.Name != []string{"a", "b", "c"}[i] {
			t.Fatal("unexpected Rig", i)
		}
		p = sessionPanel(s.Next, s)
		s.Next = nil
	}
}

func TestMIDIExpressionFX(t *testing.T) {
	p, s := midiPresets(t)
	s.Show.Bindings = []library.Binding{
		{Action: "Tremolo", CC: 30},
		{Action: "Tremolo Depth", CC: 31, Low: 10, High: 90},
		{Action: "Drive Mix", CC: 32, Low: 10, High: 90},
	}
	send := func(cc, value byte) { applyPackMessage(&p, midiEvent{number: cc, value: value}) }
	send(31, 127)
	send(32, 127)
	if p.controls.Settings().FX != (dsp.FX{}) {
		t.Fatal("pedal enabled FX")
	}
	send(30, 127)
	edit := p.controls.Settings()
	if !edit.FX.Tremolo.Enabled {
		t.Fatal("momentary press")
	}
	edit.FX = edit.FX.WithDefaults()
	edit.FX.Drive.Enabled = true
	if err := p.controls.UpdateLiveEffects(edit); err != nil {
		t.Fatal(err)
	}
	for _, v := range []byte{127, 0, 64, 65, 63, 127} {
		send(31, v)
		send(32, v)
		want := 10 + (int(v)*80+63)/127
		f := p.controls.Settings().FX
		if f.Drive.Mix != want || f.Tremolo.Depth != want || !p.muted {
			t.Fatal(v, f)
		}
	}
	send(30, 0)
	if p.controls.Settings().FX.Tremolo.Enabled {
		t.Fatal("release")
	}
	p.muted = false
	p.controls.SetMuted(false)
	if err := p.controls.SetGainTarget(-12, -12); err != nil {
		t.Fatal(err)
	}
	send(32, 0)
	if p.controls.Settings().FX.Drive.Mix != 90 {
		t.Fatal("pending gain bypassed")
	}
	send(30, 127)
	applyPackMessage(&p, midiLost{})
	if p.controls.Settings().FX.Tremolo.Enabled {
		t.Fatal("disconnect left pedal held")
	}
}

func TestMIDIBurst(t *testing.T) {
	var pipe [2]int
	if err := syscall.Pipe2(pipe[:], syscall.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(pipe[0])
	var data []byte
	var want []midiEvent
	for i := range 160 {
		v := byte(i % 128)
		data = append(data, 0xb1, 30, v, 0xb0, 31, 127, 31, 0, 0xc0, v)
		want = append(want, midiEvent{false, 30, v, 1}, midiEvent{false, 31, 127, 0}, midiEvent{false, 31, 0, 0}, midiEvent{true, v, 0, 0})
	}
	n, err := syscall.Write(pipe[1], data)
	syscall.Close(pipe[1])
	if err != nil || n != len(data) {
		t.Fatal(n, err)
	}
	var got []midiEvent
	var losses int
	readMIDI(t.Context(), pipe[0], func(m tea.Msg) {
		if e, ok := m.(midiEvent); ok {
			got = append(got, e)
		} else {
			losses++
		}
	})
	if losses != 1 || !slices.Equal(got, want) {
		t.Fatal(len(got), losses)
	}
}

func TestMIDIDriveAllowsCompressorRelease(t *testing.T) {
	for _, initial := range []bool{false, true} {
		for _, lost := range []bool{false, true} {
			p, s := midiPresets(t)
			s.Show.Bindings = []library.Binding{{Action: "Compressor", CC: 30}, {Action: "Drive Mix", CC: 31, High: 100}}
			edit := p.controls.Settings()
			edit.FX = edit.FX.WithDefaults()
			edit.FX.Compressor.Makeup = 6
			edit.FX.Compressor.Enabled = initial
			edit.FX.Drive.Enabled = true
			if err := p.controls.UpdateLiveEffects(edit); err != nil {
				t.Fatal(err)
			}
			if !initial {
				applyPackMessage(&p, midiEvent{number: 30, value: 127})
			}
			if !p.controls.Settings().FX.Compressor.Enabled {
				t.Fatal("press")
			}
			p.muted = false
			p.controls.SetMuted(false)
			applyPackMessage(&p, midiEvent{number: 31, value: 0})
			if initial {
				applyPackMessage(&p, midiEvent{number: 30, value: 127})
			}
			if lost {
				applyPackMessage(&p, midiLost{})
			} else {
				applyPackMessage(&p, midiEvent{number: 30})
			}
			if got := p.controls.Settings().FX; got.Compressor.Enabled || got.Drive != edit.FX.Drive {
				t.Fatal(lost, got)
			}
		}
	}
}
