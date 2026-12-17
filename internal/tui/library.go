package tui

import (
	"context"
	"fmt"
	"io"
	"math/big"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func RunLibrary(in io.Reader, out io.Writer, dir string) error {
	c, err := library.Scan(dir)
	if err != nil {
		return err
	}
	p := config.Preset{Name: "New Rig", OutputDB: -18, Rig: &dsp.Rig{Gate: dsp.DefaultGate()}}
	model := newPanel(&dsp.Controls{}, "OFFLINE", p)
	model.browser = newBrowser(&library.Session{Catalog: c, Offline: true}, p)
	_, err = tea.NewProgram(model, tea.WithInput(in), tea.WithOutput(out)).Run()
	return err
}

type browser struct {
	// Only compare identity until the worker returns its private draft.
	validating                       *library.Draft
	midiTarget                       *library.Entry // latest requested Rig while a MIDI switch is pending
	session                          *library.Session
	cancel                           context.CancelFunc
	queued                           string
	livePreview                      bool
	poll                             library.PollFade
	pending                          libraryResult
	original                         config.Preset
	draft                            library.Draft
	mixer                            *mixerEditor
	details                          *entryDetails
	visible, busy, favorites, recent bool
	switching, interrupted           bool
	ids                              []int
	cursor                           int
	query, prompt, text, status      string
}

func (p *panel) attachLibrary(s *library.Session, q config.Preset) {
	p.browser = newBrowser(s, q)
	if state := s.BeforePreview; state != nil && s.Return == nil {
		p.otherInput, p.otherOutput, p.bpm = state.OtherInput, state.OtherOutput, state.BPM
		p.memoryB, p.outputSelected = state.MemoryB, state.OutputSelected
		s.BeforePreview = nil
	}
}

func (b *browser) interruptSwitch() {
	if b != nil && b.switching {
		b.interrupted = true
		b.queued = ""
		if b.cancel != nil {
			b.cancel()
		}
	}
}

func newBrowser(s *library.Session, p config.Preset) *browser {
	b := &browser{session: s, original: p, visible: s.Offline, draft: library.Draft{Preset: library.Clone(p)}}
	b.filter()
	return b
}

func (b *browser) filter() {
	b.ids = b.session.Filter(b.query, b.favorites, b.recent)
	b.cursor = 0
}
func (b *browser) entry() library.Entry {
	if len(b.ids) == 0 {
		return library.Entry{}
	}
	return b.session.Entries[b.ids[b.cursor]]
}

type libraryResult struct {
	edited       *library.Draft
	loadedRig    bool
	next, backup *library.Ready
	fade         *library.Fade
	saved        string
	err          error
}

func (p panel) finishLibrary(msg libraryResult) (tea.Model, tea.Cmd) {
	b := p.browser
	if msg.edited != nil {
		// Esc may have discarded this edit and started another operation.
		if b.validating != msg.edited {
			return p, nil
		}
		b.validating = nil
	}
	if b.cancel != nil {
		defer b.cancel()
		b.cancel = nil
	}
	if b.queued != "" {
		key := b.queued
		b.queued = ""
		return p.prepareTarget(key, b.midiTarget)
	}
	b.midiTarget = nil
	b.busy = false
	b.switching = false
	if b.interrupted {
		b.interrupted = false
		b.visible = b.session.Return == nil
		b.status = "切替を取り消しました"
		return p, nil
	}
	if msg.err != nil {
		if b.session.Return != nil {
			b.visible = false
		}
		b.status = msg.err.Error()
		return p, nil
	}
	if msg.edited != nil {
		// Draft edits clone the Rig. Revalidating the same role keeps
		// the original Rig and must also preserve the redo stack.
		if msg.edited.Preset.Rig != b.draft.Preset.Rig {
			b.draft.Change(msg.edited.Preset)
		}
		if msg.loadedRig {
			b.draft.Index = 0
			b.markRecent()
		}
		return p, nil
	}
	if msg.saved != "" {
		b.status = "保存しました " + msg.saved
		if err := b.session.IncludeSaved(msg.saved); err != nil {
			b.status += " / " + err.Error()
		} else {
			b.filter()
		}
		return p, nil
	}
	if p.blurred || p.small() {
		b.visible = b.session.Return == nil
		b.status = "切替を取り消しました"
		return p, nil
	}
	if msg.fade != nil && !p.muted {
		if poll := msg.fade.Start(); poll != nil {
			msg.fade.Start = nil
			b.poll, b.pending = poll, msg
			b.busy, b.switching = true, true
			return p, nil
		}
	}
	return p.restart(msg)
}

func (p panel) finishCanceledFade() (tea.Model, tea.Cmd) {
	b := p.browser
	b.busy, b.switching, b.interrupted = false, false, false
	b.visible = b.session.Return == nil
	b.status = "切替を取り消しました"
	return p, nextMeterTick()
}

func (p panel) adopt(msg libraryResult) panel {
	p.savePreview(msg)
	next := panelFor(&msg.fade.Mono.Controls, "RIG", msg.next.Preset, p.muted)
	next.width, next.height, next.latest, next.blurred = p.width, p.height, p.latest, p.blurred
	next.attachLibrary(p.browser.session, msg.next.Preset)
	next.browser.livePreview = msg.backup != nil
	return next
}

func (p panel) savePreview(msg libraryResult) {
	b := p.browser
	if msg.backup != nil {
		msg.backup.Mono.SetBypass(p.controls.Bypassed())
		b.session.BeforePreview = &library.Performance{
			OtherInput: p.otherInput, OtherOutput: p.otherOutput, BPM: p.bpm,
			MemoryB: p.memoryB, OutputSelected: p.outputSelected,
		}
	}
	b.session.Return = msg.backup
}

func (p panel) restart(msg libraryResult) (tea.Model, tea.Cmd) {
	p.savePreview(msg)
	msg.next.Mono.SetMuted(true)
	p.browser.session.Next = msg.next
	p.mute(true)
	p.quitting = true
	return p, tea.Quit
}

func (p panel) currentPreset() config.Preset {
	q := library.Clone(p.browser.original)
	q.InputDB, q.OutputDB = p.input, p.output
	edit := p.controls.Settings()
	q.Rig.Gate, q.Rig.Master = edit.Gate, edit.Master
	for i := range q.Rig.Blocks {
		b, x := &q.Rig.Blocks[i], edit.Blocks[i]
		b.InDB, b.OutDB, b.Mix, b.Bypass, b.EQ = x.InDB, x.OutDB, x.Mix, x.Bypass, x.EQ
	}
	return q
}

func parsePitchMix(text string) (float32, bool) {
	// Round outward for the range check so a value just above 1 cannot
	// become valid. A nonzero mix must not round to bypass in the DSP.
	value, _, err := big.ParseFloat(text, 10, 64, big.AwayFromZero)
	if err != nil || value.Sign() < 0 || value.Cmp(big.NewFloat(1)) > 0 {
		return 0, false
	}
	mix, _ := value.Float32()
	return mix, mix != 0 || value.Sign() == 0
}

func (b *browser) editPitch(value string) {
	fields := strings.Fields(value)
	if len(fields) != 2 {
		b.status = "Pitch 入力例: -7 0.75"
		return
	}
	semi, semiErr := strconv.Atoi(fields[0])
	mix, ok := parsePitchMix(fields[1])
	pitch := dsp.Pitch{Semitones: semi, Mix: mix}
	if semiErr != nil || !ok || pitch.Validate() != nil {
		b.status = "Pitch 半音 -24〜24 / Mix 0〜1"
		return
	}
	if pitch != b.draft.Preset.Rig.Pitch {
		q := library.Clone(b.draft.Preset)
		q.Rig.Pitch = pitch
		b.draft.Change(q)
	}
}

// Keep asset I/O off the event loop. Only the UI owns the undo/redo stacks.
func (b *browser) validateEdit(loadedRig bool, edit func(*library.Draft) error) tea.Cmd {
	candidate := &library.Draft{Preset: b.draft.Preset, Index: b.draft.Index}
	b.busy = true
	b.validating = candidate
	return func() tea.Msg {
		err := edit(candidate)
		return libraryResult{edited: candidate, loadedRig: loadedRig, err: err}
	}
}

func (p panel) libraryKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	b := p.browser
	s := b.session
	key := msg.Keystroke()
	if !b.visible {
		if msg.IsRepeat {
			return p, nil
		}
		if s.Return != nil {
			switch key {
			case "y":
				s.Return = nil
				s.BeforePreview = nil
			case "n":
				if b.livePreview && !p.muted && s.Evaluate != nil {
					p.clicking = false
					p.controls.SetMetronome(0)
					b.original = p.currentPreset()
					b.visible = true
					return p.prepareSwitch("n")
				}
				if s.BeginSwitch != nil {
					s.BeginSwitch(context.Background(), false)
				}
				return p.finishLibrary(libraryResult{next: s.Return})
			}
			return p, nil
		}
		p.openLibrary(key == "g")
		return p, nil
	}
	if b.details != nil && key != "q" {
		if key == "esc" || key == "a" {
			if !msg.IsRepeat {
				b.details = nil
			}
		} else {
			b.details.move(key, p.contentWidth(), p.height)
		}
		return p, nil
	}
	if key == "esc" && b.validating != nil {
		b.validating = nil
		b.busy, b.visible = false, s.Offline
		return p, nil
	}
	choosingRole := b.prompt == "IR" || b.prompt == "NAM"
	quit := key == "q" && (b.prompt == "" || b.prompt == "Pitch" || choosingRole)
	// Holding Esc to close a subview must not also exit the editor.
	if quit || key == "esc" && !msg.IsRepeat && s.Offline && b.prompt == "" && b.mixer == nil {
		p.mute(true)
		p.quitting = true
		return p, tea.Quit
	}
	if b.mixer != nil {
		b.mixerKey(key, msg.IsRepeat)
		return p, nil
	}
	if choosingRole {
		if msg.IsRepeat {
			return p, nil
		}
		if key == "esc" {
			b.prompt = ""
			return p, nil
		}
		roles := []string{"", "room", "reverb", "cab"}
		setRole := (*library.Draft).SetIRRole
		if b.prompt == "NAM" {
			roles = []string{"", "amp_head", "amp_cab", "cab", "pedal", "preamp", "power_amp", "eq", "unknown"}
			setRole = (*library.Draft).SetNAMRole
		}
		n, err := strconv.Atoi(key)
		if err != nil || n < 0 || n >= len(roles) {
			return p, nil
		}
		b.prompt = ""
		return p, b.validateEdit(false, func(d *library.Draft) error { return setRole(d, roles[n]) })
	}
	if b.prompt != "" {
		switch key {
		case "esc":
			b.prompt = ""
		case "backspace":
			r := []rune(b.text)
			if len(r) > 0 {
				b.text = string(r[:len(r)-1])
			}
		case "enter":
			action, value := b.prompt, strings.TrimSpace(b.text)
			b.prompt = ""
			switch action {
			case "Filter":
				b.query = value
				b.filter()
			case "Pitch":
				b.editPitch(value)
			case "Name":
				b.draft.Rename(value)
			case "Save As":
				if value == "" {
					return p, nil
				}
				if !strings.HasSuffix(value, ".json") {
					value += ".json"
				}
				dir, q := s.Dir, b.draft.Preset
				b.busy = true
				return p, func() tea.Msg { return libraryResult{saved: value, err: library.SaveAs(dir, value, q)} }
			}
		default:
			if len(b.text) < 160 {
				for _, r := range msg.Text {
					if unicode.IsPrint(r) {
						b.text += string(r)
					}
				}
			}
		}
		return p, nil
	}
	if key == "esc" {
		if b.poll != nil {
			p.mute(true)
		}
		b.interruptSwitch()
	}
	if b.busy && b.switching && b.midiTarget == nil && !b.interrupted && b.poll == nil && s.Return == nil && !msg.IsRepeat && (key == "p" || key == "v") {
		b.queued = key
		b.cancel()
	}
	if b.busy || msg.IsRepeat && key != "up" && key != "down" {
		return p, nil
	}
	if key == "a" {
		if len(b.ids) > 0 {
			b.details = newEntryDetails(s.Catalog, b.entry())
		}
		return p, nil
	}
	b.status = ""
	switch key {
	case "esc", "i":
		if !s.Offline {
			b.visible = false
		}
	case "up":
		b.cursor = max(0, b.cursor-1)
	case "down":
		b.cursor = max(0, min(len(b.ids)-1, b.cursor+1))
	case "left":
		b.draft.Index = max(0, b.draft.Index-1)
	case "right":
		b.draft.Index = max(0, min(len(b.draft.Preset.Rig.Blocks)-1, b.draft.Index+1))
	case "/":
		b.prompt, b.text = "Filter", ""
	case "c":
		b.openMixer()
	case "n":
		blocks := b.draft.Preset.Rig.Blocks
		if len(blocks) == 0 || blocks[b.draft.Index].Kind != "nam" {
			b.status = "NAM 段を選択してください"
			return p, nil
		}
		b.prompt = "NAM"
	case "j":
		b.prompt, b.text = "Pitch", ""
	case "r":
		b.prompt, b.text = "Name", ""
	case "s":
		b.prompt, b.text = "Save As", ""
	case "f":
		if len(b.ids) > 0 {
			e := &s.Entries[b.ids[b.cursor]]
			e.Favorite = !e.Favorite
			if b.favorites {
				b.filter()
			}
		}
	case "g":
		b.favorites = !b.favorites
		b.filter()
	case "o":
		b.recent = !b.recent
		b.filter()
	case "u", "ctrl+z":
		b.draft.Undo(false)
	case "ctrl+y":
		b.draft.Undo(true)
	case "+", "enter", "x", "d", "h", "l", "z", "w":
		e := b.entry()
		selectAsset := key == "+" || key == "enter"
		blocks := b.draft.Preset.Rig.Blocks
		if key == "z" && len(blocks) > 0 && blocks[b.draft.Index].Kind == "ir" {
			b.prompt = "IR"
			return p, nil
		}
		if key == "z" || selectAsset && e.Kind == "rig" {
			return p, b.validateEdit(selectAsset, func(d *library.Draft) error { return d.Apply(key, e) })
		}
		if err := b.draft.Apply(key, e); err != nil {
			b.status = err.Error()
		} else if selectAsset {
			b.markRecent()
		}
	case "v", "p":
		if s.Offline {
			b.status = "オフライン編集 • s 保存"
			return p, nil
		}
		return p.prepareSwitch(key)
	}
	return p, nil
}

func (b *browser) markRecent() {
	s := b.session
	s.Clock++
	s.Entries[b.ids[b.cursor]].Recent = s.Clock
	if b.recent {
		b.filter()
	}
}

func (p *panel) openLibrary(live bool) {
	b := p.browser
	s := b.session
	if !live || s.Evaluate == nil || p.muted {
		p.mute(true)
	} else {
		p.clicking = false
		p.controls.SetMetronome(0)
	}
	b.original = p.currentPreset()
	b.draft = library.Draft{Preset: library.Clone(b.original)}
	b.visible = true
	b.status = ""
}

func (p panel) prepareSwitch(key string) (tea.Model, tea.Cmd) {
	return p.prepareTarget(key, nil)
}

func (p panel) prepareTarget(key string, target *library.Entry) (tea.Model, tea.Cmd) {
	b := p.browser
	q, original := b.draft.Preset, b.original
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.switching, b.busy = true, true
	b.midiTarget = target
	evaluate, restore := b.session.Evaluate, b.session.Return
	if begin := b.session.BeginSwitch; begin != nil {
		ctx = begin(ctx, !p.muted && evaluate != nil)
	}
	prepare := b.session.PreparePlayback
	if prepare == nil {
		prepare = func(_ context.Context, p config.Preset) (*library.Ready, error) { return library.Prepare(p) }
	}
	return p, func() tea.Msg {
		var result libraryResult
		if key == "n" {
			result.next = restore
		} else {
			if ctx.Err() != nil {
				return libraryResult{err: ctx.Err()}
			}
			if target != nil {
				// Load, check the catalog hash and pin assets off the event loop.
				d := library.Draft{Preset: q}
				if err := d.Apply("enter", *target); err != nil {
					return libraryResult{err: err}
				}
				q = d.Preset
				if ctx.Err() != nil {
					return libraryResult{err: ctx.Err()}
				}
			}
			result.next, result.err = prepare(ctx, q)
			if result.err == nil && key == "v" && ctx.Err() == nil {
				result.backup, result.err = prepare(ctx, original)
				if result.err != nil {
					result.err = fmt.Errorf("復帰元 %w", result.err)
				}
			}
		}
		if result.err == nil && !p.muted && evaluate != nil && ctx.Err() == nil {
			result.fade, result.err = evaluate(ctx, original, result.next)
		}
		return result
	}
}

func (b *browser) lines(w, height int) []string {
	s := b.session
	title := "LIBRARY   MUTED"
	if s.Offline {
		title = "LIBRARY   OFFLINE"
	}
	if b.favorites {
		title += "  ★"
	}
	if b.recent {
		title += "  RECENT"
	}
	if b.details != nil {
		return b.detailLines(title, w, height)
	}
	if b.mixer != nil {
		return b.mixer.lines(title)
	}
	e := b.entry()
	selection := "候補なし"
	if e.Path != "" {
		star := ""
		if e.Favorite {
			star = "★"
		}
		rel, _ := filepath.Rel(s.Dir, e.Path)
		selection = fmt.Sprintf("%d/%d %s%s %s", b.cursor+1, len(b.ids), star, e.Kind, strconv.Quote(rel))
	}
	q := b.draft.Preset
	blocks := q.Rig.Blocks
	stage := "空 • + 追加"
	stageAction := "zSize"
	selectionHelp := "↑↓ 候補  ←→ 段  Enter 置換  + 追加"
	if len(blocks) > 0 {
		x := blocks[b.draft.Index]
		detail := x.Size
		if x.Kind == "ir" {
			stageAction = "z用途"
			detail = "IR " + x.Role
			if x.Role == "" {
				detail = "IR 未指定"
			}
		} else {
			selectionHelp = "↑↓候補 ←→段 Enter置換 +追加 n用途"
			if detail == "" {
				detail = "default"
			}
			if x.Role != "" {
				detail += " " + x.Role
			}
		}
		stage = fmt.Sprintf("%d/%d %s %s %q %q", b.draft.Index+1, len(blocks), branchLabel(x.Branch), detail, x.ID, filepath.Base(x.File))
	}
	status := fmt.Sprintf("除外 %d  / 検索 %q", s.Skipped, b.query)
	if b.status != "" {
		status = strconv.Quote(b.status)
	}
	if b.prompt == "NAM" {
		status = "NAM 用途を選択  Esc 取消  q 終了"
	} else if b.prompt == "IR" {
		status = "IR 用途を選択"
	} else if b.prompt != "" {
		prefix := b.prompt + " > "
		text := b.text + "▏"
		if b.prompt == "Filter" || b.prompt == "Pitch" {
			// Keep the cursor visible when the cut falls inside a wide glyph.
			if excess := ansi.StringWidth(prefix+text) - w; excess > 0 {
				tail := ansi.TruncateLeft(text, excess+1, "…")
				if ansi.StringWidth(prefix+tail) > w {
					tail = ansi.TruncateLeft(text, excess+2, "…")
				}
				text = tail
			}
		}
		status = prefix + text
	}
	if b.busy {
		status = "処理中…"
	}
	help := "j Pitch v 試聴 p 確定 Esc戻る q終了"
	if s.Offline {
		help = "j Pitch r 名前 s 別名保存 q 終了"
	}
	lines := []string{title, selection, fmt.Sprintf("%q %q %q %d B", e.Name, e.Author, e.Make, e.Bytes), fmt.Sprintf("RIG  %q", q.Name), stage, status,
		selectionHelp,
		"x削除 d複製 h/l移動 " + stageAction + " w分岐 cMix",
		"/ 検索 f★ g絞込 o最近 u Undo ^Y Redo", help}
	if pitch := q.Rig.Pitch; pitch != (dsp.Pitch{}) || b.prompt == "Pitch" {
		lines[3] = fmt.Sprintf("RIG %+dst %g %q", pitch.Semitones, pitch.Mix, q.Name)
	}
	if b.prompt == "NAM" {
		lines[6] = "1 amp_head   2 amp_cab"
		lines[7] = "3 cab        4 pedal"
		lines[8] = "5 preamp     6 power_amp"
		lines[9] = "7 eq         8 unknown   0 未指定"
	}
	if b.prompt == "IR" {
		lines[6] = "1 Room    2 Reverb"
		lines[7] = "3 Cab     0 未指定"
		lines[8] = "Room/Reverb のみ長い IR に対応"
		lines[9] = "数字で選択  Esc 取消  q 終了"
	}
	if b.prompt == "Pitch" {
		lines[6] = "半音 -24〜24 (整数)  Mix 0〜1"
		lines[7] = "例  -7 0.75  (変換音 75%)"
		lines[8] = "どちらかが 0 なら無効"
		lines[9] = "Enter 確定  Esc 取消"
	}
	if b.prompt == "Filter" {
		lines[6] = "例  kind:NAM tag:clean"
		lines[7] = "NAME: PATH: AUTHOR: MAKE: GEAR: TAG:"
		lines[8] = "kind: bytes:  空白で AND"
		lines[9] = "Enter 確定  Esc 取消  空欄で解除"
	}
	if !s.Offline {
		const actions = " r 名前 s 保存"
		lines[3] = ansi.Truncate(lines[3], w-ansi.StringWidth(actions), "…") + actions
	}
	if b.prompt == "" && b.status == "" && !b.busy {
		if pairs := q.DoubleCabPairs(); len(pairs) > 0 {
			pair := pairs[0]
			for _, candidate := range pairs {
				if candidate.NAM == b.draft.Index+1 || candidate.IR == b.draft.Index+1 {
					pair = candidate
					break
				}
			}
			lines[5] = fmt.Sprintf("警告: amp_cab + cab IR %d→%d %s", pair.NAM, pair.IR, branchLabel(pair.Branch))
			if len(pairs) > 1 {
				lines[5] += fmt.Sprintf(" +%d", len(pairs)-1)
			}
		}
	}
	if rows := min(height-10, 10, len(b.ids)); rows > 0 {
		start := min(max(0, b.cursor-rows/2), len(b.ids)-rows)
		list := make([]string, 0, rows)
		for j, id := range b.ids[start : start+rows] {
			x := s.Entries[id]
			mark := "  "
			if start+j == b.cursor {
				mark = "› "
			}
			fav := " "
			if x.Favorite {
				fav = "★"
			}
			list = append(list, fmt.Sprintf("%s%s %-3s %q  %q", mark, fav, x.Kind, x.Name, x.Gear))
		}
		lines = append(append(lines[:1:1], list...), lines[1:]...)
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w, "…")
	}
	return lines
}
