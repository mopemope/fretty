package tui

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/toneplan"
)

func pickerFixture(t *testing.T) takePicker {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	mix, di, err := recording.NewPair()
	if err != nil {
		t.Fatal(err)
	}
	var mono, stereo []byte
	for i := range 24000 {
		x := math.Float32bits(float32(.3 * math.Sin(2*math.Pi*440*float64(i)/48000)))
		mono = binary.NativeEndian.AppendUint32(mono, x)
		stereo = binary.NativeEndian.AppendUint32(stereo, x)
		stereo = binary.NativeEndian.AppendUint32(stereo, x)
	}
	for w, data := range map[*recording.WAV][]byte{mix: stereo, di: mono} {
		if err := w.WriteBlock(data); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Finish(nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	model, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	asset := filepath.Join(dir, "model.nam")
	if err := os.WriteFile(asset, model, 0600); err != nil {
		t.Fatal(err)
	}
	for i, gain := range []int{0, -6, 12} {
		body := fmt.Sprintf(`{"schema_version":1,"name":"Rig%d","input_db":0,"output_db":%d,"blocks":[{"id":"amp","kind":"nam","file":%q,"mix":1,"in_db":0,"out_db":0,"bypass":true}]}`, i, gain, asset)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("tone%d.json", i)), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	m := takePicker{ctx: t.Context(), cfg: config.Config{RigDir: dir}, width: 100, height: 24, bpm: 120}
	if err := m.scan(); err != nil {
		t.Fatal(err)
	}
	return m
}

func pickerSend(m *takePicker, msg tea.Msg) tea.Cmd {
	model, cmd := m.Update(msg)
	*m = model.(takePicker)
	return cmd
}

func pickerKey(m *takePicker, k rune) tea.Cmd { return pickerSend(m, tea.KeyPressMsg{Code: k}) }

func pickerRun(t *testing.T, m *takePicker, k rune) {
	t.Helper()
	cmd := pickerKey(m, k)
	if cmd == nil {
		t.Fatal("missing worker", m.View().Content)
	}
	pickerSend(m, cmd())
	if m.notice != "" || m.listen {
		t.Fatal(m.View().Content)
	}
}

func TestReampPicker(t *testing.T) {
	m := pickerFixture(t)
	if !strings.Contains(m.View().Content, "Mix + DI") || pickerKey(&m, 'p') != nil || m.listen {
		t.Fatal(m.View().Content)
	}
	pickerKey(&m, '[')
	pickerRun(t, &m, tea.KeyEnter)
	if len(m.rigs) != 3 || m.session.BPM != 119 || m.session.Mix() != nil {
		t.Fatal(m.View().Content)
	}
	pickerRun(t, &m, tea.KeyEnter)
	a := m.session.Rigs[0]
	if a == nil || a.Row.LUFS == nil || a.Row.Left.Clips != 0 {
		t.Fatal(m.View().Content)
	}
	pickerKey(&m, tea.KeyDown)
	pickerRun(t, &m, tea.KeyEnter)
	b := m.session.Rigs[1]
	d, _ := m.session.Delta(1)
	if d == nil || d.Low == nil || math.Abs(*d.Low) > .001 || math.Abs(d.RMS+6) > .001 || !strings.Contains(m.View().Content, "Low/Mid/High") {
		t.Fatal(m.View().Content)
	}
	pickerKey(&m, 'l')
	pickerKey(&m, 'b')
	view := m.View().Content
	if !strings.Contains(view, "Blind A/B") || strings.Contains(view, "tone") || strings.Contains(view, "dB") || strings.Contains(view, "Rig0") || !m.match {
		t.Fatal(view)
	}
	pickerSend(&m, tea.WindowSizeMsg{Width: 2, Height: 2})
	if pickerKey(&m, 'p') != nil || m.listen {
		t.Fatal("playback while too small")
	}
	pickerSend(&m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if pickerSend(&m, tea.KeyPressMsg{Code: 'p', IsRepeat: true}) != nil || m.listen {
		t.Fatal("auto-repeat opened device")
	}
	if pickerKey(&m, 'p') == nil || !m.listen {
		t.Fatal("listen not requested")
	}
	m.listen = false
	pickerKey(&m, 'b')
	pickerRun(t, &m, 'm')
	for _, width := range []int{80, 54, 40} {
		pickerSend(&m, tea.WindowSizeMsg{Width: width, Height: 24})
		view := strings.Join(strings.Fields(m.View().Content), " ")
		if !strings.Contains(view, "distance 0.") || strings.Count(view, "tone1.json") < 2 {
			t.Fatal(width, view)
		}
	}
	pickerSend(&m, tea.WindowSizeMsg{Width: 80, Height: 24})
	pickerRun(t, &m, 'm')
	pickerKey(&m, tea.KeyDown)
	pickerRun(t, &m, tea.KeyEnter)
	if m.session.Rigs[0] != a || m.session.Rigs[1] == b || m.session.Rigs[1].Row.Left.Clips == 0 {
		t.Fatal(m.View().Content)
	}
	if _, _, err := recording.SelectedDI(""); err != recording.DINone {
		t.Fatal("changed DI selection", err)
	}
}

func TestReampPickerCompact(t *testing.T) {
	m := pickerFixture(t)
	pickerSend(&m, tea.WindowSizeMsg{Width: 40, Height: 10})
	if !strings.Contains(m.View().Content, "Mix + DI") {
		t.Fatal(m.View().Content)
	}
	pickerRun(t, &m, tea.KeyEnter)
	pickerRun(t, &m, tea.KeyEnter)
	pickerKey(&m, tea.KeyDown)
	pickerRun(t, &m, tea.KeyEnter)
	pickerRun(t, &m, 'm')
	for _, width := range []int{40, 54, 80, 112} {
		for height := 10; height <= 24; height++ {
			pickerSend(&m, tea.WindowSizeMsg{Width: width, Height: height})
			v := m.View().Content
			for _, want := range []string{"tone0.json", "tone1.json", "p Open muted", "l Match LUFS", "› ", "Esc Takes"} {
				if !strings.Contains(strings.Join(strings.Fields(v), " "), want) {
					t.Fatal(width, height, want, v)
				}
			}
			lines := strings.Split(v, "\n")
			if len(lines) > height {
				t.Fatal(v)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > width {
					t.Fatal(v)
				}
			}
		}
	}
	pickerSend(&m, tea.WindowSizeMsg{Width: 40, Height: 10})
	m.notice = "Update failed"
	if v := m.View().Content; !strings.Contains(v, "Tab Details") || !strings.Contains(v, "Update failed") || !strings.Contains(v, "tone1.json") {
		t.Fatal(v)
	}
	pickerKey(&m, tea.KeyTab)
	if v := m.View().Content; !strings.Contains(v, "LUFS") || !strings.Contains(v, "Esc Back") {
		t.Fatal(v)
	}
	pickerKey(&m, tea.KeyEnd)
	pickerKey(&m, 'p')
	pickerKey(&m, 'l')
	if v := m.View().Content; !strings.Contains(v, "distance") || m.listen || m.match {
		t.Fatal(v)
	}
	pickerKey(&m, tea.KeyEsc)
	if m.session.Rigs[1] == nil || m.details || m.cursor != 1 {
		t.Fatal("leaving details lost comparison")
	}
	pickerSend(&m, tea.WindowSizeMsg{Width: 39, Height: 9})
	for _, k := range []rune{'l', 'b', 'p', 'm', tea.KeyEnter, tea.KeyUp} {
		if pickerKey(&m, k) != nil || m.listen || m.blind || m.match || m.cursor != 1 {
			t.Fatal("invisible control changed", k)
		}
	}
	pickerSend(&m, tea.WindowSizeMsg{Width: 40, Height: 10})
	pickerKey(&m, 'b')
	pickerKey(&m, tea.KeyTab)
	if v := m.View().Content; m.details || !strings.Contains(v, "Blind A/B") || strings.Contains(v, "tone0.json") || strings.Contains(v, "dB") {
		t.Fatal(v)
	}
}

func TestReampPickerCancelAndDrift(t *testing.T) {
	m := pickerFixture(t)
	cmd := pickerKey(&m, tea.KeyEnter)
	done := cmd()
	pickerSend(&m, tea.BlurMsg{})
	pickerSend(&m, done)
	if m.session.Pair.Name != "" || m.listen || pickerKey(&m, 'p') != nil {
		t.Fatal("stale job")
	}
	pickerSend(&m, tea.FocusMsg{})
	pickerRun(t, &m, tea.KeyEnter)
	pickerRun(t, &m, tea.KeyEnter)
	pickerRun(t, &m, 'm')
	s := m.session
	for _, path := range []string{s.Pair.DI.Path, s.Pair.Mix.Path, m.rigs[0].Path, filepath.Join(m.cfg.RigDir, "model.nam")} {
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		bad := append([]byte(nil), before...)
		bad[len(bad)-1] ^= 1
		if err := os.WriteFile(path, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.Check(t.Context(), m.cfg); !errors.Is(err, toneplan.ErrReampChanged) {
			t.Fatal(path, err)
		}
		if err := os.WriteFile(path, before, 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.Check(t.Context(), m.cfg); err != nil {
			t.Fatal(path, err)
		}
	}
	if err := os.Remove(s.Pair.DI.Path); err != nil {
		t.Fatal(err)
	}
	pickerKey(&m, tea.KeyDown)
	cmd = pickerKey(&m, tea.KeyEnter)
	pickerSend(&m, cmd())
	if m.session.Rigs[0] != nil || m.listen || !strings.Contains(m.View().Content, "Rescan") {
		t.Fatal(m.View().Content)
	}
}

type takeScreen chan string

func (s takeScreen) Write(b []byte) (int, error) {
	select {
	case s <- string(b):
	default:
	}
	return len(b), nil
}

func TestReampPickerReturn(t *testing.T) {
	t.Run("quit", func(t *testing.T) { testPickerReturn(t, nil) })
	t.Run("disconnect", func(t *testing.T) { testPickerReturn(t, fmt.Errorf("%w: %w", errTerminalDisconnected, io.EOF)) })
}

func testPickerReturn(t *testing.T, playbackErr error) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := pickerFixture(t)
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer keys.Close()
	out := make(takeScreen, 64)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	done := make(chan error, 1)
	calls := 0
	go func() {
		done <- RunTakes(ctx, in, out, m.cfg, func(s toneplan.Reamp, opts TakeOptions) error {
			calls++
			if s.Rigs[0] == nil || s.Rigs[1] != nil || opts != (TakeOptions{}) {
				return errors.New("wrong playback selection")
			}
			return playbackErr
		})
	}()
	steps := [][2]string{{"Select DI", "\r"}, {"Choose A", "\r"}, {"LUFS", "p"}}
	if playbackErr == nil {
		steps = append(steps, [2]string{"LUFS", "q"})
	}
	for _, step := range steps {
		for {
			select {
			case frame := <-out:
				if !strings.Contains(frame, step[0]) {
					continue
				}
				if _, err := keys.WriteString(step[1]); err != nil {
					t.Fatal(err)
				}
			case err := <-done:
				t.Fatal("early exit", step[0], err)
			case <-ctx.Done():
				t.Fatal("missing screen", step[0])
			}
			break
		}
	}
	select {
	case err := <-done:
		if !errors.Is(err, playbackErr) || calls != 1 {
			t.Fatal(err, calls)
		}
	case <-ctx.Done():
		t.Fatal("did not quit")
	}
}

func TestReampPickerReferenceLimits(t *testing.T) {
	m := pickerFixture(t)
	pickerRun(t, &m, tea.KeyEnter)
	path := m.session.Pair.Mix.Path
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint16(b[44+4*400:], 0x8000)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	// Make the edit visible even if both writes land in one filesystem tick.
	past := time.Unix(1, 0)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	cmd := pickerKey(&m, 'm')
	if cmd == nil {
		t.Fatal("missing reference check")
	}
	pickerSend(&m, cmd())
	if m.session.Pair.Name != "" || !strings.Contains(m.notice, "Rescan") {
		t.Fatal("accepted a Mix changed after listing", m.View().Content)
	}
	pickerKey(&m, 'r')
	pickerRun(t, &m, tea.KeyEnter)
	cmd = pickerKey(&m, 'm')
	if cmd == nil {
		t.Fatal("missing reference check after rescan")
	}
	pickerSend(&m, cmd())
	if m.session.Mix() != nil || !strings.Contains(m.notice, "reference WAV") {
		t.Fatal(m.View().Content)
	}
	for _, tc := range []struct {
		mix, di int
		label   string
	}{{1, 0, "Mix only"}, {0, 2, "DI only"}, {1, 2, "Length mismatch"}, {1, 1, "Mix + DI"}} {
		p := recording.Pair{Mix: recording.Take{Frames: tc.mix}, DI: recording.Take{Frames: tc.di}}
		if !strings.Contains(takeLabel(p), tc.label) {
			t.Fatal(takeLabel(p))
		}
	}
}

func TestReampPickerInputEOF(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := keys.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err = RunTakes(ctx, in, io.Discard, config.Config{}, nil)
	if ctx.Err() != nil || !errors.Is(err, io.EOF) {
		t.Fatalf("expected prompt disconnect, got %v", err)
	}
}

func TestDIEditorPicker(t *testing.T) {
	m := pickerFixture(t)
	if pickerKey(&m, 'e') != nil || m.listen {
		t.Fatal("unselected edit")
	}
	pickerRun(t, &m, tea.KeyEnter)
	pickerRun(t, &m, tea.KeyEnter)
	if !strings.Contains(m.View().Content, "e Edit A") || pickerKey(&m, 'e') == nil || !m.edit || !m.listen {
		t.Fatal(m.View().Content)
	}
	rig, dry, err := m.session.EditSource()
	if err != nil || len(dry) != 24000 || rig.Rig == nil {
		t.Fatal(err)
	}
	rig.Rig.Blocks[0].ID = "changed"
	original, _, _ := m.session.EditSource()
	if original.Rig.Blocks[0].ID == "changed" {
		t.Fatal("mutated A")
	}
	m.edit, m.listen = false, false
	pickerKey(&m, tea.KeyDown)
	pickerRun(t, &m, tea.KeyEnter)
	pickerKey(&m, 'b')
	if pickerKey(&m, 'e') != nil || m.listen || strings.Contains(m.View().Content, "Edit A") {
		t.Fatal("blind edit")
	}
}
