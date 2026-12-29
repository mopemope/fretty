package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/toneplan"
)

type TakeOptions struct{ Blind, Match, Edit bool }

type takePicker struct {
	edit                          bool
	ctx                           context.Context
	cfg                           config.Config
	takes                         []recording.Pair
	rigs                          []library.Entry
	session                       toneplan.Reamp
	cursor, bpm, width, height    int
	blind, match, listen, blurred bool
	notice                        string
	details                       bool
	detailTop                     int
	job                           context.Context
	cancel                        context.CancelFunc
}

type takeResult struct {
	session toneplan.Reamp
	rigs    []library.Entry
	err     error
}

// RunTakes keeps device startup outside the offline program. Only an
// explicit listen or edit key can request playback. Listening preserves
// the pinned DI and A for another B. Editing can change the saved Rig.
func RunTakes(ctx context.Context, in *os.File, out io.Writer, cfg config.Config, play func(toneplan.Reamp, TakeOptions) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	input := TerminalInput{File: in, OnDisconnect: cancel}
	click, err := library.LoadClick(cfg.OutputDB)
	m := takePicker{ctx: ctx, cfg: cfg, bpm: click.BPM, width: 80, height: 24}
	if err != nil {
		m.notice = "Cannot read click settings. Check BPM before selecting DI"
	}
	if err := m.scan(); err != nil {
		return err
	}
	for ctx.Err() == nil {
		final, err := tea.NewProgram(m, tea.WithInput(input), tea.WithOutput(out), tea.WithContext(ctx), tea.WithoutSignalHandler(), tea.WithWindowSize(m.width, m.height)).Run()
		if cause := context.Cause(ctx); errors.Is(cause, errTerminalDisconnected) {
			return cause
		}
		if err != nil {
			return err
		}
		m = final.(takePicker)
		if !m.listen || ctx.Err() != nil {
			return nil
		}
		opts := TakeOptions{Blind: m.blind, Match: m.match, Edit: m.edit}
		m.listen, m.edit = false, false
		err = m.session.Check(ctx, cfg)
		if err == nil {
			err = play(m.session, opts)
			if err == nil && opts.Edit {
				// A save can change the Rig list and invalidate the rendered A.
				err = m.scan()
			}
		}
		if errors.Is(err, errTerminalDisconnected) {
			return err
		}
		if err != nil {
			m.fail(err)
		}
	}
	return nil
}

func (m *takePicker) scan() error {
	m.session, m.rigs, m.cursor = toneplan.Reamp{}, nil, 0
	m.blind, m.match = false, false
	var err error
	m.takes, err = recording.Pairs()
	return err
}

func (m *takePicker) fail(err error) {
	if errors.Is(err, toneplan.ErrReampChanged) {
		m.session, m.rigs, m.takes, m.cursor = toneplan.Reamp{}, nil, nil, 0
		m.blind, m.match = false, false
	}
	m.notice = cleanLabel(err.Error())
}

func (m takePicker) Init() tea.Cmd { return nil }

func (m takePicker) choose(mix bool) (tea.Model, tea.Cmd) {
	if m.session.Pair.Name == "" {
		if len(m.takes) == 0 {
			return m, nil
		}
		if m.takes[m.cursor].DI.Frames == 0 {
			m.notice = "Mix only. Choose a take with DI"
			return m, nil
		}
	} else if !mix && len(m.rigs) == 0 {
		return m, nil
	}
	m.job, m.cancel = context.WithCancel(m.ctx)
	return m, func() tea.Msg {
		s := m.session
		if s.Pair.Name == "" {
			s, err := toneplan.SelectTake(m.takes[m.cursor], m.bpm)
			if err != nil {
				return takeResult{err: err}
			}
			catalog, err := library.ScanSavedRigs(m.job, m.cfg.RigDir, m.cfg.AssetDirs)
			if err != nil {
				return takeResult{err: err}
			}
			return takeResult{session: s, rigs: catalog.Entries}
		}
		var err error
		if mix {
			s, err = s.WithMix(m.job, m.cfg)
		} else {
			s, err = s.WithRig(m.job, m.cfg, m.rigs[m.cursor])
		}
		return takeResult{session: s, err: err}
	}
}

func (m takePicker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		if m.lines() == nil {
			m.listen = false
		}
	case tea.BlurMsg:
		m.blurred, m.listen = true, false
		if m.cancel != nil {
			m.cancel()
		}
	case tea.FocusMsg:
		m.blurred = false
	case takeResult:
		if m.job == nil {
			return m, nil
		}
		cancelled := m.job.Err() != nil
		m.cancel()
		m.job, m.cancel = nil, nil
		if cancelled {
			m.notice = "Canceled"
		} else if v.err != nil {
			m.fail(v.err)
		} else {
			if m.session.Pair.Name == "" {
				m.rigs, m.cursor = v.rigs, 0
			}
			m.session = v.session
		}
	case tea.KeyPressMsg:
		k := shortcut(v)
		if k == "q" || k == "ctrl+c" {
			if m.cancel != nil {
				m.cancel()
			}
			m.listen = false
			return m, tea.Quit
		}
		if m.job != nil {
			if k == "esc" {
				m.cancel()
			}
			return m, nil
		}
		if m.listen || m.blurred || v.IsRepeat && k != "up" && k != "down" && k != "[" && k != "]" {
			return m, nil
		}
		if m.details {
			if k == "tab" || k == "shift+tab" || k == "esc" {
				m.details = false
			} else if m.width >= 40 && m.height >= 3 {
				_, m.detailTop = m.detailPage(k)
			}
			return m, nil
		}
		if k != "esc" && m.lines() == nil {
			return m, nil
		}
		selected := m.session.Pair.Name != ""
		if selected && !m.blind && (k == "tab" || k == "shift+tab") {
			m.details, m.detailTop = true, 0
			return m, nil
		}
		m.notice = ""
		n := len(m.takes)
		if selected {
			n = len(m.rigs)
		}
		switch {
		case k == "r" || k == "esc":
			if err := m.scan(); err != nil {
				m.fail(err)
			}
		case k == "e" && !m.blind && m.session.Rigs[0] != nil && m.session.Rigs[1] == nil:
			m.listen, m.edit = true, true
			return m, tea.Quit
		case k == "p" && m.session.Rigs[0] != nil:
			m.listen, m.edit = true, false
			return m, tea.Quit
		case k == "b" && m.session.Rigs[1] != nil:
			m.blind = !m.blind
		case k == "l" && m.session.Rigs[1] != nil:
			m.match = !m.match
		case m.blind:
			// Do not expose candidate paths, errors or measurements.
		case k == "up":
			m.cursor = max(0, m.cursor-1)
		case k == "down" && n > 0:
			m.cursor = min(n-1, m.cursor+1)
		case k == "[" && !selected:
			m.bpm = max(dsp.MinBPM, m.bpm-1)
		case k == "]" && !selected:
			m.bpm = min(dsp.MaxBPM, m.bpm+1)
		case k == "enter":
			return m.choose(false)
		case k == "m" && selected:
			return m.choose(true)
		}
	}
	return m, nil
}

func takeLabel(p recording.Pair) string {
	kind := "Mix + DI"
	switch {
	case p.DI.Frames == 0:
		kind = "Mix only"
	case p.Mix.Frames == 0:
		kind = "DI only"
	case !p.Aligned():
		return fmt.Sprintf("Length mismatch  %s  Mix %.3fs / DI %.3fs", p.Name, float64(p.Mix.Frames)/recording.Rate, float64(p.DI.Frames)/recording.Rate)
	}
	return fmt.Sprintf("%-10s  %s  %.3fs", kind, p.Name, float64(max(p.Mix.Frames, p.DI.Frames))/recording.Rate)
}

func takeValue(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%+.1f", *v)
}

func takeLevel(name string, m toneplan.Measurement) string {
	return fmt.Sprintf("%s  %s LUFS  %+.1f dBTP  clips %d", name, takeValue(m.LUFS), 20*math.Log10(m.TruePeak), m.Left.Clips+m.Right.Clips)
}

func (m takePicker) rigNames() [2]string {
	var names [2]string
	for i, r := range m.session.Rigs {
		if r != nil {
			names[i] = r.Name
		}
	}
	return comparisonNames(names, m.width-4)
}

func (m takePicker) measurements() []string {
	var lines []string
	s := m.session
	ref := "A"
	if mix := s.Mix(); mix != nil {
		ref = "Mix"
		lines = append(lines, takeLevel("Mix", *mix), "WAV match · rhythm, tails and clipping affect estimates")
	}
	names := m.rigNames()
	for i, r := range s.Rigs {
		if r == nil {
			break
		}
		slot := string(rune('A' + i))
		lines = append(lines, slot+"  "+names[i], takeLevel(slot, r.Row.Measurement))
		if d, match := s.Delta(i); d != nil {
			desc := fmt.Sprintf("  vs %s  Low/Mid/High %s / %s / %s dB  RMS %+.1f", ref, takeValue(d.Low), takeValue(d.Mid), takeValue(d.High), d.RMS)
			if match != nil {
				desc += fmt.Sprintf("  distance %.2f", match.Distance)
			}
			lines = append(lines, desc)
		} else if s.Mix() != nil {
			lines = append(lines, "  No match · check clipping and dynamics")
		}
	}
	return lines
}

func (m takePicker) detailPage(key string) ([]string, int) {
	lines := []string{takeLabel(m.session.Pair)}
	if m.notice != "" {
		lines = append(lines, m.notice)
	}
	lines = append(lines, m.measurements()...)
	if len(m.rigs) > 0 {
		lines = append(lines, fmt.Sprintf("Selected  %q", m.rigs[m.cursor].Path))
	}
	lines = strings.Split(ansi.Wrap(strings.Join(lines, "\n"), m.width, ""), "\n")
	rows := m.height - 1
	last := max(0, len(lines)-rows)
	top := scrollTop(key, min(m.detailTop, last), rows, last)
	end := min(len(lines), top+rows)
	footer := fmt.Sprintf("↑↓ %d–%d/%d  Tab / Esc Back", top+1, end, len(lines))
	return append(lines[top:end], footer), top
}

// Keep the selected take, both candidates and listening options visible
// when inline measurements would displace the entire scrolling list.
func (m takePicker) compactRows() []string {
	s := m.session
	lines := []string{fmt.Sprintf("REAMP · Offline · %d BPM  Tab Details", m.bpm), takeLabel(s.Pair)}
	for i, name := range m.rigNames() {
		if r := s.Rigs[i]; r != nil {
			slot := string(rune('A' + i))
			if r.Row.Left.Clips+r.Row.Right.Clips > 0 {
				slot += " CLIP"
			}
			lines = append(lines, slot+"  "+name)
		}
	}
	action := "Choose A"
	if s.Rigs[0] != nil {
		action = "Set B"
	}
	lines = append(lines, "↑↓ Rig  Enter "+action+"  Esc Takes")
	lines = append(lines, "m Mix ref "+on(s.Mix() != nil))
	if s.Rigs[0] == nil {
		lines[len(lines)-1] += "  q Quit"
	}
	if len(m.rigs) == 0 {
		lines = append(lines, "No saved Rigs · check rig_dir")
	}
	return lines
}

func (m takePicker) appendStatus(lines []string) []string {
	if m.session.Rigs[0] != nil && m.session.Rigs[1] == nil {
		lines = append(lines, "p Open muted · e Edit A muted · q Quit")
	} else if m.session.Rigs[0] != nil {
		lines = append(lines, "p Open muted playback · q Quit")
	}
	if m.session.Rigs[1] != nil {
		lines = append(lines, "b Blind "+on(m.blind)+" · l Match LUFS "+on(m.match))
	}
	if m.job != nil {
		lines = append(lines, "Preparing… · Esc Cancel")
	} else if m.notice != "" {
		lines = append(lines, m.notice)
	}
	return lines
}

func (m takePicker) lines() []string {
	if m.width < 40 || m.height < 3 {
		return nil
	}
	if m.details {
		rows, _ := m.detailPage("")
		return rows
	}
	s := m.session
	lines := []string{fmt.Sprintf("FRETTY  REAMP  ·  Offline  ·  %d BPM", m.bpm)}
	n := len(m.takes)
	label := func(i int) string { return takeLabel(m.takes[i]) }
	if s.Pair.Name == "" {
		lines = append(lines, "↑↓ Take · Enter Select DI · [ ] Tempo · r Rescan · q Quit")
		if n == 0 {
			lines = append(lines, "No available takes")
		}
	} else {
		lines = append(lines, takeLabel(s.Pair))
		n = len(m.rigs)
		label = func(i int) string {
			name := ansi.Truncate(cleanLabel(m.rigs[i].Name), m.width/3, "…")
			path := fmt.Sprintf("%q", m.rigs[i].Path)
			if extra := ansi.StringWidth(name) + 4 + ansi.StringWidth(path) - m.width; extra > 0 {
				path = ansi.TruncateLeft(path, extra+1, "…")
			}
			return name + "  " + path
		}
		if m.blind {
			n = 0
			lines = append(lines, "Blind A/B · order randomized on playback", "Esc Takes")
		} else {
			lines = append(lines, m.measurements()...)
			action := "Choose A"
			if s.Rigs[0] != nil {
				action = "Set B (keep A)"
			}
			lines = append(lines, "↑↓ Rig · Enter "+action+" · m Mix reference · Esc Takes · Tab Details")
			if n == 0 {
				lines = append(lines, "No saved Rigs. Check rig_dir or the working directory")
			}
		}
	}
	lines = m.appendStatus(lines)
	// Wrap measurements before sizing the scrolling list so narrow screens
	// keep the reference distance and the controls visible.
	lines = strings.Split(ansi.Wrap(strings.Join(lines, "\n"), m.width, ""), "\n")
	if s.Pair.Name != "" && !m.blind && len(lines)+min(n, 1) > m.height {
		lines = m.appendStatus(m.compactRows())
	}
	count := min(n, max(0, m.height-len(lines)))
	start := min(max(0, m.cursor-count/2), n-count)
	for i := start; i < start+count; i++ {
		prefix := "  "
		if i == m.cursor {
			prefix = "› "
		}
		lines = append(lines, prefix+label(i))
	}
	if m.height < len(lines) || n > 0 && count == 0 {
		return nil
	}
	return lines
}

func (m takePicker) View() tea.View {
	lines := m.lines()
	if lines == nil {
		lines = []string{"Resize to 40×10 · Esc Takes · q Quit"}
		if m.details || m.job != nil {
			lines[0] = "Resize to 40×10 · Esc Back · q Quit"
		}
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(cleanLabel(line), max(1, m.width), "…")
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen, v.ReportFocus = true, true
	return v
}
