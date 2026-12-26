package tui

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/practice"
)

func practiceWAV(t *testing.T, rate int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "practice track.wav")
	data := make([]byte, 44+rate*6)
	copy(data, "RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00........\x02\x00\x10\x00data")
	for i, v := range map[int]int{4: len(data) - 8, 24: rate, 28: rate * 2, 40: len(data) - 44} {
		binary.LittleEndian.PutUint32(data[i:], uint32(v))
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func practiceScreen(t *testing.T) (panel, *library.Session) {
	t.Helper()
	p, s := showPanel(t)
	p.practice = &practicePanel{player: new(practice.Player)}
	return p, s
}
func openPracticeWAV(t *testing.T, p *panel, path string) {
	t.Helper()
	loadPracticeWAV(t, p, path, false)
}

func loadPracticeWAV(t *testing.T, p *panel, path string, discard bool) {
	t.Helper()
	if !p.practicing() {
		sendHistoryKey(p, 'p')
	}
	sendLibrary(p, 'o')
	applyPackMessage(p, tea.PasteMsg{Content: path})
	cmd := sendLibrary(p, tea.KeyEnter)
	if discard {
		panelView(t, *p, "Open WAV?", "d Discard")
		cmd = sendLibrary(p, 'd')
	}
	if cmd == nil {
		t.Fatal("no load", p.View().Content)
	}
	applyPackMessage(p, cmd())
	if !p.muted || p.practice.track == nil || p.practice.track.Len() != 3*practice.Rate {
		t.Fatal("load", p.View().Content)
	}
}

func TestPracticeTransport(t *testing.T) {
	p, _ := practiceScreen(t)
	path := practiceWAV(t, 44100)
	sendLibrary(&p, 'u')
	openPracticeWAV(t, &p, path)
	panelView(t, p, "Practice", "03.000")
	showKeys(&p, tea.KeyRight, 'a', tea.KeyRight, 'b', '-', 'g', 'c', ']', '.', 's')
	m := p.practice
	if !m.settings.Loop || m.settings.A != 48000 || m.settings.B != 96000 || m.settings.Speed != 95 || m.settings.Step != 5 || !m.settings.CountIn || m.settings.Volume != -17 {
		t.Fatal(m.settings)
	}
	saved, err := library.LoadPractice(m.track)
	if err != nil || saved == nil || saved.Settings != m.settings {
		t.Fatal("settings", err)
	}
	showKeys(&p, 'r')
	loadPracticeWAV(t, &p, path, true)
	if m.settings != saved.Settings || m.frame != 48000 {
		t.Fatal("restore", m.settings)
	}
	if sendLibrary(&p, ' ') != nil || m.player.Status().Playing {
		t.Fatal("played muted")
	}
	sendLibrary(&p, 'u')
	play := sendLibrary(&p, ' ')
	if play == nil {
		t.Fatal("play", p.View().Content)
	}
	applyPackMessage(&p, play())
	if !m.player.Status().Counting {
		t.Fatal("no count")
	}
	m.player.Mix(make([]float32, 160000), make([]float32, 160000))
	before := m.player.Status()
	if before.Lap != 2 || before.Speed != 100 {
		t.Fatal(before)
	}
	sendLibrary(&p, ' ')
	m.player.Mix(make([]float32, 512), make([]float32, 512))
	sendLibrary(&p, ' ')
	if m.player.Status() != before {
		t.Fatal("pause lost position", m.player.Status())
	}
	applyPackMessage(&p, midiEvent{number: 7, value: 127})
	if p.output != p.rigSource.OutputDB {
		t.Fatal("MIDI changed gain in Practice")
	}
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	if !p.muted || p.practicing() || m.player.Status().Playing {
		t.Fatal("focus resumed playback")
	}
}

func TestPracticeSaveConflict(t *testing.T) {
	a, _ := practiceScreen(t)
	b, _ := practiceScreen(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path := practiceWAV(t, 48000)
	openPracticeWAV(t, &a, path)
	openPracticeWAV(t, &b, path)
	showKeys(&a, tea.KeyRight, 'b', '1', 'A', tea.KeyEnter, 's', '-', 's')
	if a.practice.hint != "Saved for this WAV" {
		t.Fatal(a.practice.hint)
	}
	showKeys(&b, tea.KeyRight, 'a', '2', 'B', tea.KeyEnter)
	for range 2 {
		sendLibrary(&b, 's')
		if !strings.Contains(b.practice.hint, "changed") || b.practice.sections[1] == nil {
			t.Errorf("stale save should warn and keep edits: %q", b.practice.hint)
		}
	}
	showKeys(&b, 'q', 's')
	panelView(t, b, "Unsaved Practice", "Not saved", "settings changed")
	if b.quitting || b.practice.sections[1] == nil {
		t.Fatal("conflict lost pending edits")
	}
	sendLibrary(&b, tea.KeyEsc)
	loadPracticeWAV(t, &b, path, true)
	if b.practice.sections[0] == nil || b.practice.sections[1] != nil || b.practice.settings.Speed != 95 {
		t.Fatal("first session's settings lost", b.practice.sections, b.practice.settings)
	}
	showKeys(&b, '-', 's')
	sendLibrary(&a, 's')
	if b.practice.hint != "Saved for this WAV" || !strings.Contains(a.practice.hint, "changed") {
		t.Fatal("reopened WAV must own the new revision", a.practice.hint, b.practice.hint)
	}
	openPracticeWAV(t, &a, practiceWAV(t, 44100))
	sendLibrary(&a, 's')
	if a.practice.hint != "Saved for this WAV" {
		t.Fatal("previous revision carried to a different WAV", a.practice.hint)
	}
}

func TestPracticeSetlist(t *testing.T) {
	p, s := practiceScreen(t)
	path := practiceWAV(t, 48000)
	showKeys(&p, tea.KeyF6, 's', 'c', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEnter)
	if s.SongIndex != 1 {
		t.Fatal("song")
	}
	openPracticeWAV(t, &p, path)
	showKeys(&p, tea.KeyRight, 'a', '-', ']', 'd', 's', tea.KeyEsc)
	loaded := &library.Session{Catalog: s.Catalog}
	loaded.RestoreSelection()
	if loaded.ShowError != nil || len(loaded.Show.Songs) != 1 {
		t.Fatal(loaded.ShowError)
	}
	song := loaded.Show.Songs[0]
	if song.Practice == nil || song.Practice.Settings.A != practice.Rate || !song.Practice.Settings.FollowDelay || song.BPM != 121 || song.Scene != 1 || song.Rig != p.rigRef() {
		t.Fatal(song)
	}
	showKeys(&p, tea.KeyF6, tea.KeyTab, tea.KeyRight, tea.KeyEsc)
	sendHistoryKey(&p, 'p')
	if p.practice.track != nil {
		t.Fatal("stale BPM")
	}
	openPracticeWAV(t, &p, path)
	if !p.practice.settings.FollowDelay || p.practice.settings.BPM != 122 || p.practice.settings.Speed != 95 {
		t.Fatal("restore", p.practice.settings)
	}
	showKeys(&p, tea.KeyEsc, tea.KeyF6, tea.KeyTab, tea.KeyDelete, 'y', tea.KeyEsc)
	sendHistoryKey(&p, 'p')
	if p.practice.track != nil {
		t.Fatal("deleted song leaked into standalone")
	}
}

func TestPracticeInterrupt(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	sendLibrary(&p, 'u')
	start := sendLibrary(&p, ' ')()
	sendLibrary(&p, 'm')
	sendLibrary(&p, 'u')
	applyPackMessage(&p, start)
	if p.practice.player.Status().Playing {
		t.Fatal("late start after mute")
	}
	showKeys(&p, 'o', 'u')
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 30, Height: 10})
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
	sendLibrary(&p, 'u')
	if !p.muted || !strings.Contains(p.inputNotice, "interrupted") {
		t.Fatal("typing escaped into Amp")
	}
}

func TestPracticeRejectWAV(t *testing.T) {
	p, _ := practiceScreen(t)
	path := practiceWAV(t, 48000)
	openPracticeWAV(t, &p, path)
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path + ".link", filepath.Dir(path), practiceWAV(t, 32000)} {
		sendLibrary(&p, 'o')
		applyPackMessage(&p, tea.PasteMsg{Content: file})
		load := sendLibrary(&p, tea.KeyEnter)
		applyPackMessage(&p, load())
		if p.practice.track != nil || p.practice.hint == "" || !p.muted {
			t.Fatal("bad open", p.View().Content)
		}
	}
}

func TestPracticeSections(t *testing.T) {
	for _, song := range []bool{false, true} {
		p, _ := practiceScreen(t)
		if song {
			showKeys(&p, tea.KeyF6, 's', 'c', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEnter)
		}
		path := practiceWAV(t, 48000)
		openPracticeWAV(t, &p, path)
		showKeys(&p, tea.KeyRight, 'b', '-', '-', 'g', 't', 'h', '1', 'A', tea.KeyEnter, 'r', tea.KeyRight, 'a', '2', 'B', tea.KeyEnter, 's')
		openPracticeWAV(t, &p, path)
		sendLibrary(&p, '1')
		if p.practice.settings.B != practice.Rate || p.practice.frame != 0 || p.practice.settings.Step != 5 || p.practice.settings.Goal() != 95 || p.practice.settings.Meter != "3/4" {
			t.Fatal("first section not restored", p.practice.settings)
		}
		sendLibrary(&p, '2')
		if p.practice.settings.A != practice.Rate || p.practice.frame != practice.Rate {
			t.Fatal("second section", p.practice.settings)
		}
		showKeys(&p, tea.KeyDelete, '1', 's')
		openPracticeWAV(t, &p, path)
		sendLibrary(&p, '1')
		if !p.practice.typing {
			t.Fatal("deleted section returned")
		}
	}
}

func TestPracticeFollowTransport(t *testing.T) {
	for _, end := range []rune{'m', tea.KeyEscape, 0} {
		p, _ := practiceScreen(t)
		openPracticeWAV(t, &p, practiceWAV(t, 48000))
		m := p.practice
		m.settings.BPM = 120
		p.controls.SetDelayTempo(119)
		showKeys(&p, 'd', '-', '-', '-', '-', '-', 'g', 's')
		saved, err := library.LoadPractice(m.track)
		if err != nil || saved == nil || !saved.Settings.FollowDelay || saved.Settings.BPM != 120 {
			t.Fatal("save", saved, err)
		}
		sendLibrary(&p, 'u')
		cmd := sendLibrary(&p, ' ')
		if cmd == nil {
			t.Fatal(p.View().Content)
		}
		applyPackMessage(&p, cmd())
		tempo := func() int { return m.player.Block().Tempo().BPM100 }
		if tempo() != 9000 {
			t.Fatal(tempo())
		}
		m.player.Mix(make([]float32, 192000), make([]float32, 192000))
		if tempo() != 9600 || p.controls.DelayTempo() != 119 || m.settings.BPM != 120 {
			t.Fatal(tempo(), p.controls.DelayTempo())
		}
		sendLibrary(&p, ' ')
		if tempo() != 0 {
			t.Fatal("paused")
		}
		sendLibrary(&p, ' ')
		if tempo() != 9600 {
			t.Fatal("resume")
		}
		if end == 0 {
			applyPackMessage(&p, tea.BlurMsg{})
		} else {
			sendLibrary(&p, end)
		}
		if tempo() != 0 || p.controls.DelayTempo() != 119 {
			t.Fatal("left override", end)
		}
	}
	d := dsp.Delay{Enabled: true, Sync: "1/4"}
	if !strings.Contains(practiceDelayHint(d, 2000, 121, true), ">1500 ms · session 121 BPM") || !strings.Contains(practiceDelayHint(d, 9075, 120, true), "90.75 BPM") {
		t.Fatal("missing effective tempo or fallback")
	}
	d.Sync = ""
	if !strings.Contains(practiceDelayHint(d, 9075, 120, true), "manual ms unchanged") {
		t.Fatal("manual")
	}
}

func TestPracticeStreamingHash(t *testing.T) {
	path := practiceWAV(t, 44100)
	w, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	w = append(w, []byte("JUNK\x03\x00\x00\x00abc\x00")...)
	binary.LittleEndian.PutUint32(w[4:], uint32(len(w)-8))
	if err := os.WriteFile(path, w, 0600); err != nil {
		t.Fatal(err)
	}
	tr, err := practice.Open(t.Context(), path)
	if err != nil || tr.Hash != fmt.Sprintf("%x", sha256.Sum256(w)) || tr.Len() != 3*48000 {
		t.Fatal("changed identity", err)
	}
}

func TestPracticePitch(t *testing.T) {
	p, _ := practiceScreen(t)
	p.click.Meter = "6/8"
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, 'x')
	if p.practice.settings.Transpose != 0 {
		t.Fatal("whole song")
	}
	showKeys(&p, 'l', 'x', 'x', 'z', 's')
	saved, err := library.LoadPractice(p.practice.track)
	if err != nil || saved == nil || saved.Settings.Transpose != 1 || saved.Settings.Meter != "6/8" {
		t.Fatal(saved, err)
	}
	showKeys(&p, 'l')
	if p.practice.settings.Transpose != 0 {
		t.Fatal("stale pitch")
	}
}

func TestPracticeRejectedPitchKeepsPlayback(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	sendLibrary(&p, 'u')
	m := p.practice
	for _, shift := range []int{0, practice.MaxShift, -practice.MaxShift} {
		m.settings.Loop = shift != 0
		m.settings.Transpose = shift
		play := sendLibrary(&p, ' ')
		if play == nil {
			t.Fatal("play", shift)
		}
		applyPackMessage(&p, play())
		m.player.Mix(make([]float32, 256), make([]float32, 256))
		before := m.player.Status()
		key := 'x'
		if shift < 0 {
			key = 'z'
		}
		sendLibrary(&p, key)
		if !before.Playing || m.player.Status() != before || m.settings.Transpose != shift || m.hint == "" {
			t.Fatal("rejected pitch change interrupted playback", shift, before, m.player.Status())
		}
		m.stop()
	}
}

func TestPracticeLevels(t *testing.T) {
	m := practice.MixStatus{Frames: 4800, TrackDB: -27, FreePercent: 5}
	if v := practiceLevels(-8, -18, m); !strings.Contains(v, "5% free · Try T-27dB") {
		t.Fatal(v)
	}
	if v := practiceLevels(-8, -28, m); strings.Contains(v, "Try") {
		t.Fatal(v)
	}
	m.LowerGuitar = true
	if v := practiceLevels(-8, -18, m); !strings.Contains(v, "Lower guitar") {
		t.Fatal(v)
	}
}

func TestPracticeMixWarning(t *testing.T) {
	p, _ := practiceScreen(t)
	p.width, p.height = 38, 10
	v := practice.Status{Limited: true, Mix: practice.MixStatus{Frames: 24000, TrackDB: -59, FreePercent: 100}}
	for _, c := range []struct {
		hits int
		want string
	}{{0, "0.00%"}, {1, "<0.01%"}, {120, "0.50%"}, {24000, "100.00%"}} {
		v.Mix.LimitedFrames = c.hits
		for _, peak := range []float32{0, 1} {
			p.held.Output = peak
			warn := p.practiceWarning(v)
			if !strings.Contains(warn, "LIMIT "+c.want) || (peak == 1 && !strings.Contains(warn, "CLIP POST held")) || ansi.StringWidth(warn) > 36 {
				t.Fatal(warn)
			}
		}
	}
	if levels := practiceLevels(-60, -18, v.Mix); ansi.StringWidth(levels) > 36 || !strings.Contains(levels, "↑↓") || !strings.Contains(levels, ",.") {
		t.Fatal(levels)
	}
}
