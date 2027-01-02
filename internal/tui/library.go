package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func newLibraryPreset() config.Preset {
	return config.Preset{Name: "New Rig", OutputDB: -18, Rig: &dsp.Rig{Gate: dsp.DefaultGate()}}
}

func RunLibrary(in io.Reader, out io.Writer, cfg config.Config) error {
	c, err := library.ScanEditor(cfg)
	if err != nil {
		return err
	}
	p := newLibraryPreset()
	model := newPanel(&dsp.Controls{}, "OFFLINE", p)
	model.display = displayDefaults()
	session := &library.Session{Catalog: c, AutoNAMDBu: cfg.Audio.AutoNAMDBu, Offline: true}
	session.RestoreSelection()
	session.EnableBackup()
	model.browser = newBrowser(session, p)
	defer model.browser.closeSimilar()
	defer model.browser.closeMixerCheck()
	_, err = tea.NewProgram(model, tea.WithInput(in), tea.WithOutput(out)).Run()
	if saveErr := session.SaveSelection(); saveErr != nil {
		fmt.Fprintln(out, "Cannot save library state:", saveErr)
	}
	return err
}

var libraryKinds = [...]string{"all", "nam", "ir", "preset", "rig"}

type libraryTab struct {
	list      rows[int]
	reselect  bool
	total     int   // Before search and favorite filtering.
	recentIDs []int // Includes files hidden by search or favorites.
	ids       []int
	cursor    int
}

type browser struct {
	similar *similarView
	starter *rigStarter
	// Only compare identity until the worker returns its private draft.
	validating             *library.Draft
	midiTarget             *library.Entry // latest requested Rig while a MIDI switch is pending
	session                *library.Session
	cancel                 context.CancelFunc
	queued                 string
	livePreview            bool
	poll                   library.PollFade
	pending                libraryResult
	request                library.SwitchRequest
	notice, restartLabel   string
	original               config.Preset
	draft                  library.Draft
	mixer                  *mixerEditor
	details                *entryDetails
	pack                   *tonePackView
	tone3000               *tone3000View
	tone3000Fixture        *tone3000Fixture
	tone3000Retry          time.Time
	paths                  *libraryPaths
	loadFailures           map[string]string
	excludedKinds          map[string]bool
	labels                 map[string]string
	labeledCatalog         *library.Catalog
	assets                 map[string]int // asset path to unfiltered catalog index
	helpSearch             *keySearch
	helpPage               int // 1-based, zero when closed.
	visible, busy          bool
	rescanning             bool
	discardRescan          bool
	scanID                 uint64
	switching, interrupted bool
	tabs                   [len(libraryKinds)]libraryTab
	tab                    int
	*libraryTab            // Active list and cursor. Switching tabs leaves the draft untouched.
	prompt, text, status   string
	input                  fieldInput
	savedPreset            config.Preset
	exitAction             string
	saveReturnPrompt       string // Return to the list after Enter, or the search prompt after history edits.
	historyPos             int    // Zero is the unfinished input.
	searchDraft            string
	historyMatches         []string
	recovery               config.Preset
	recoveryIndex          int
	backupFailed           bool
	clearRecentTab         int      // Index of the confirmation target, independent of the visible tab.
	clearHistoryTabs       []string // Pending confirmation, scoped to one tab or all tabs.
}

func (p *panel) attachLibrary(s *library.Session, q config.Preset) {
	p.browser = newBrowser(s, q)
	p.setPlayView(s.PlayView)
	if s.Click == nil {
		s.Click = p.click
	}
	p.click = s.Click
	for i, latched := range s.LatchedCC {
		if latched {
			p.ccDown[i], p.ccAccepted[i] = true, true
		}
	}
	s.LatchedCC = [128]bool{}
	p.resumePack()
	p.browser.resumeUnbackedDraft()
	p.restoreTunerSettings(s.Tuner)
	if !s.Offline && p.rig != nil {
		state := s.BeforePreview
		if state != nil && s.Return == nil {
			p.otherInput, p.otherOutput = state.OtherInput, state.OtherOutput
			p.memoryB, p.outputSelected = state.MemoryB, state.OutputSelected
			s.BeforePreview = nil
		}
		p.markAmpClean()
		if state != nil && s.Return == nil && state.Baseline != nil {
			base, saved := p.baseline, state.Baseline
			base.input, base.output, base.memory = saved.Input, saved.Output, state.BaselineMemory
			base.edit = saved.Edit
			library.ApplyRigSettings(base.rig, saved.Edit)
		}
		if n := s.PendingSong; n > 0 && n <= len(s.Show.Songs) && s.Show.Songs[n-1].Rig == p.rigRef() {
			p.startSong(n - 1)
		}
		s.PendingSong = 0
	}
	p.controls.SetDelayTempo(p.click.BPM)
}

func (b *browser) interruptSwitch() {
	b.closeSimilar()
	b.closeMixerCheck()
	if b != nil && b.rescanning {
		// The worker still reads the old catalog. Keep edits blocked until it returns.
		b.discardRescan = true
	}
	if b != nil && b.switching && b.request.Action != "Pack return" && b.pending.packAction != "return" {
		b.interrupted = true
		b.queued = ""
		if b.cancel != nil {
			b.cancel()
		}
	}
}

func newBrowser(s *library.Session, p config.Preset) *browser {
	b := &browser{session: s, original: p, visible: s.Offline, draft: library.Draft{Preset: library.Clone(p)}}
	b.savedPreset = b.draft.Preset
	b.tab = max(0, slices.Index(libraryKinds[:], s.ActiveTab()))
	b.filter()
	if b.visible {
		b.offerRecovery()
	}
	return b
}

func (b *browser) view() library.TabView {
	return b.session.View(libraryKinds[b.tab])
}

func (b *browser) filter() {
	// Partition before applying each tab's search, including ALL.
	for i := range b.tabs {
		b.tabs[i].ids = b.tabs[i].ids[:0]
	}
	b.excludedKinds = make(map[string]bool)
	for _, x := range b.session.Exclusions {
		b.excludedKinds[x.Kind] = true
	}
	if b.labeledCatalog != b.session.Catalog {
		b.labeledCatalog = b.session.Catalog
		b.labels = assetLabels(b.labeledCatalog)
	}
	b.assets = make(map[string]int)
	for id := range b.session.Entries {
		e := &b.session.Entries[id]
		if e.Kind == "nam" || e.Kind == "ir" {
			b.assets[e.Path] = id
		}
		b.tabs[0].ids = append(b.tabs[0].ids, id)
		kind := b.session.Entries[id].Kind
		for i := 1; i < len(libraryKinds); i++ {
			if kind == libraryKinds[i] {
				b.tabs[i].ids = append(b.tabs[i].ids, id)
				break
			}
		}
	}
	for i, kind := range libraryKinds {
		tab := &b.tabs[i]
		tab.recentIDs = tab.recentIDs[:0]
		for _, id := range tab.ids {
			if b.session.Entries[id].Recent > 0 {
				tab.recentIDs = append(tab.recentIDs, id)
			}
		}
		tab.total = len(tab.ids)
		tab.ids = b.session.ApplyView(tab.ids, b.session.View(kind))
		tab.cursor = b.session.Cursor(kind, tab.ids)
		tab.list.reset(tab.ids)
	}
	initial := b.libraryTab == nil
	b.libraryTab = &b.tabs[b.tab]
	if !initial || b.session.Offline {
		b.remember()
	}
}

func (b *browser) remember() {
	b.session.Remember(libraryKinds[b.tab], b.ids, b.cursor)
}

func (b *browser) tabBar(width int) string {
	var labels [len(libraryKinds)]string
	for i, kind := range libraryKinds {
		labels[i] = strings.ToUpper(kind) + " " + strconv.Itoa(len(b.tabs[i].ids))
	}
	// Reserve two cells per label for the active brackets at every width.
	const shortHint = "  Tab"
	const fullHint = "  Tab Next tab / Shift+Tab"
	compact := ansi.StringWidth(strings.Join(labels[:], " "))+2*len(labels)+len(shortHint) > width
	if compact {
		for i, kind := range libraryKinds {
			labels[i] = strings.ToUpper(kind)
		}
	}
	for i, label := range labels {
		if i == b.tab {
			labels[i] = "\x1b[1;7m[" + label + "]\x1b[0m"
		} else if !compact {
			labels[i] = " " + label + " "
		}
	}
	bar := strings.Join(labels[:], " ")
	if ansi.StringWidth(bar)+len(fullHint) <= width {
		return bar + fullHint
	}
	if compact {
		return bar + " Tab / Search"
	}
	return bar + shortHint
}

func (b *browser) entry() library.Entry {
	if len(b.ids) == 0 {
		return library.Entry{}
	}
	return b.session.Entries[b.ids[b.cursor]]
}

// Compare the entire catalog, independent of tabs, filters and cursor order.
// IncludeSaved may have appended a Rig out of path order.
func rescanSummary(before, after *library.Catalog) string {
	previous := make(map[string]int, len(before.Entries))
	for i := range before.Entries {
		previous[before.Entries[i].Path] = i
	}
	added, changed := 0, 0
	for i := range after.Entries {
		e := &after.Entries[i]
		j, ok := previous[e.Path]
		if !ok {
			added++
			continue
		}
		old := &before.Entries[j]
		if old.Kind != e.Kind || old.Hash != e.Hash || old.Bytes != e.Bytes {
			changed++
		}
		delete(previous, e.Path)
	}
	summary := fmt.Sprintf("+%d Edit%d Del%d Skip%d", added, changed, len(previous), after.Skipped)
	// Keep all four counts visible even with a 36-cell status line and quotes.
	if full := fmt.Sprintf("%d files  %s", len(after.Entries), summary); ansi.StringWidth(full) <= 34 {
		return full
	}
	if ansi.StringWidth(summary) > 34 {
		return strings.ReplaceAll(summary, " ", "")
	}
	return summary
}

type rescanResult struct {
	owner    *browser
	id       uint64
	summary  string
	catalog  *library.Catalog
	restored *library.Session
	err      error
}

func (b *browser) rescan() tea.Cmd {
	b.busy, b.rescanning = true, true
	catalog := b.session.Catalog
	b.scanID++
	id := b.scanID
	return func() tea.Msg {
		next, err := catalog.Rescan()
		if err != nil {
			return rescanResult{owner: b, id: id, err: err}
		}
		restored, err := next.PrepareSelection(catalog)
		return rescanResult{owner: b, id: id, catalog: next, restored: restored, summary: rescanSummary(catalog, next), err: err}
	}
}

func (p panel) finishRescan(result rescanResult) (tea.Model, tea.Cmd) {
	b := p.browser
	b.busy, b.rescanning = false, false
	if b.discardRescan {
		b.discardRescan = false
		b.status = "Rescan canceled"
		return p, nil
	}
	if result.err != nil {
		b.status = "Rescan failed " + result.err.Error()
		return p, nil
	}
	if result.restored != nil {
		// Different roots replace the Show, including its MIDI bindings
		// and the song that owns any outstanding Practice edits.
		if p.holdsSwitch() {
			b.status = "Release MIDI pedal · F5 retry"
			return p, nil
		}
		if p.practice != nil && p.practice.song != nil {
			return p.guardPractice("Change library", func(p panel) (tea.Model, tea.Cmd) {
				p.applyRescan(result)
				return p, nil
			})
		}
	}
	p.applyRescan(result)
	return p, nil
}

func (p *panel) applyRescan(result rescanResult) {
	b := p.browser
	var previous [len(libraryKinds)]namChoice
	for i, tab := range b.tabs {
		if len(tab.ids) > 0 {
			e := b.session.Entries[tab.ids[tab.cursor]]
			previous[i] = namChoice{e.Path, e.Hash}
		}
	}
	if result.restored == nil {
		b.session.ReplaceCatalog(result.catalog)
	} else {
		channel := b.session.Show.Channel
		if err := b.session.SwitchLibrary(result.restored); err != nil {
			b.status = "Rescan canceled, history not saved " + err.Error()
			return
		}
		p.syncPracticeSong()
		if b.session.Show.Channel != channel {
			p.ccDown = [128]bool{}
		}
		p.ccAccepted = [128]bool{}
		p.outputPedal = outputPedal{}
		p.cacheNextRig()
		if tab := slices.Index(libraryKinds[:], b.session.ActiveTab()); tab >= 0 {
			b.tab = tab
		}
	}
	b.loadFailures = nil
	b.filter()
	for i, old := range previous {
		tab := &b.tabs[i]
		if old.path != "" && len(tab.ids) == 0 {
			tab.reselect = true
		} else if old.path != "" {
			next := b.session.Entries[tab.ids[tab.cursor]]
			tab.reselect = tab.reselect || next.Path != old.path || next.Hash != old.hash
		}
	}
	b.saveSelection("")
	if b.prompt == "" {
		b.status = result.summary
	}
}

type libraryResult struct {
	keepAmpEdits     bool
	song             int
	songBPM          int
	sceneBase        *config.Preset
	packAction       string
	packDraft        *config.Preset
	packDraftVersion *dsp.Rig
	request          library.SwitchRequest
	review           *proposalView
	edited           *library.Draft
	slotDraft        *config.Preset
	loadedRig        bool
	next, backup     *library.Ready
	fade             *library.Fade
	saved            string
	err              error
}

func (p panel) finishLibrary(msg libraryResult) (tea.Model, tea.Cmd) {
	b := p.browser
	// Ignore a delayed or duplicate worker before touching a newer cancel
	// function, queued target, or a fade that is already owned by the poll.
	if msg.request.ID != 0 {
		if msg.request.ID != b.request.ID {
			return p, nil
		}
		b.request = library.SwitchRequest{}
	}
	if msg.edited != nil || msg.slotDraft != nil || msg.saved != "" {
		defer b.trackDraft(b.draft.Preset, b.savedPreset)
	}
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
	// A queued switch can pause for confirmation. Retire the completed
	// worker first so canceling that prompt leaves the Library idle.
	target := b.midiTarget
	b.midiTarget = nil
	b.busy, b.switching = false, false
	if b.queued != "" {
		key := b.queued
		b.queued = ""
		if target == nil {
			return p.prepareSwitch(key)
		}
		return p.prepareTarget(key, target)
	}
	direct := target != nil
	if msg.packAction != "" {
		if handled := p.finishPackPreparation(msg); handled {
			return p, nil
		}
	}
	if b.interrupted {
		b.interrupted = false
		if msg.request.Action != recallRigSlot {
			b.visible = b.session.Return == nil
		}
		b.notice = "Switch canceled"
		b.status = ""
		return p, nil
	}
	if msg.loadedRig {
		path := b.entry().Path
		if msg.err == nil {
			delete(b.loadFailures, path)
		} else {
			if b.loadFailures == nil {
				b.loadFailures = make(map[string]string)
			}
			b.loadFailures[path] = fmt.Sprintf("%.512s", msg.err)
		}
	}
	if msg.err != nil {
		if b.session.Return != nil || direct && p.clicking && b.prompt == "" {
			b.visible = false
		}
		if msg.request.ID != 0 {
			b.notice = "Switch failed, kept previous Rig"
		}
		b.status = msg.err.Error()
		return p, nil
	}
	if msg.slotDraft != nil {
		b.draft.Change(*msg.slotDraft)
		b.draft.Index = 0
		b.status = "Rig recalled to draft"
		return p, nil
	}
	if msg.edited != nil {
		if msg.review != nil {
			b.paths = msg.review.libraryPaths
			b.paths.proposal = msg.review
			return p, nil
		}
		// Draft edits clone the Rig. Revalidating the same role keeps
		// the original Rig and must also preserve the redo stack.
		if msg.edited.Preset.Rig != b.draft.Preset.Rig {
			b.draft.Change(msg.edited.Preset)
		}
		if msg.loadedRig {
			b.savedPreset = b.draft.Preset
			b.draft.Index = 0
			b.markRecent()
		}
		return p, nil
	}
	if msg.saved != "" {
		b.exitAction = "" // A pending discard question no longer applies.
		b.savedPreset = b.draft.Preset
		if !b.session.Offline && p.ampUnsaved() && reflect.DeepEqual(b.savedPreset, p.currentPreset()) {
			p.markAmpClean()
		}
		b.status = "Saved " + msg.saved
		if err := b.session.IncludeSaved(msg.saved); err != nil {
			b.status += " / " + err.Error()
		} else {
			b.filter()
		}
		return p, nil
	}
	if msg.packAction != "return" && (p.blurred || p.small()) {
		b.visible = b.session.Return == nil
		b.notice = "Switch canceled"
		b.status = ""
		return p, nil
	}
	if msg.fade != nil && !p.muted {
		if msg.song > 0 {
			msg.fade.Mono.SetDelayTempo(msg.songBPM)
		}
		if poll := msg.fade.Start(); poll != nil {
			msg.fade.Start = nil
			b.poll, b.pending = poll, msg
			b.busy, b.switching = true, true
			return p, nil
		}
	}
	// Before a fade is published we can safely keep the old stream.
	// A failed in-flight fade still takes the mandatory muted restart path.
	if p.clicking && !p.muted && !p.controls.Muted() && msg.packAction == "" {
		b.notice = keepRhythmNotice
		if (direct || msg.song > 0) && b.prompt == "" || b.session.Return != nil {
			b.visible = false
		}
		return p, nil
	}
	return p.restart(msg)
}

func (p panel) finishCanceledFade() (tea.Model, tea.Cmd) {
	b := p.browser
	b.busy, b.switching, b.interrupted = false, false, false
	b.visible = b.session.Return == nil
	b.notice = "Switch canceled"
	b.status = ""
	if b.pack != nil {
		b.visible = true
		b.pack.status = b.notice
	}
	return p, nextMeterTick()
}

func (p panel) adopt(msg libraryResult) panel {
	p.savePreview(msg)
	next := panelFor(&msg.fade.Mono.Controls, "RIG", msg.next.Preset, p.muted)
	next.width, next.height, next.latest, next.blurred = p.width, p.height, p.latest, p.blurred
	// Workers started after the switch must still stop with the program.
	next.scanCtx = p.scanCtx
	next.tones = p.tones
	next.display, next.midiUnavailable = p.display, p.midiUnavailable
	if p.practice != nil {
		next.practice = &practicePanel{player: p.practice.player}
	}
	next.setTuning = p.setTuning
	next.markGap = p.markGap
	next.ccDown = p.ccDown
	next.clicking, next.drums = p.clicking && !p.muted && !next.controls.Muted(), p.drums
	next.recorder, next.take, next.recLostFocus = p.recorder, p.take, p.recLostFocus
	p.handoffPedals()
	p.browser.session.PendingSong = msg.song
	next.attachLibrary(p.browser.session, msg.next.Preset)
	if msg.packAction != "" {
		next.page, next.block, next.field, next.band = p.page, p.block, p.field, p.band
		next.browser = p.browser
		next.browser.original = msg.next.Preset
		next.browser.busy, next.browser.switching, next.browser.interrupted = false, false, false
		next.browser.completePack(msg, false)
	}
	next.browser.livePreview = msg.backup != nil
	next.browser.notice = msg.request.Action + " done"
	if next.muted {
		next.browser.notice += ", muted"
	}
	return next
}

func (p panel) savePreview(msg libraryResult) {
	b := p.browser
	b.session.Tuner = p.tunerSettings()
	if msg.packAction == "" && b.session.Return == nil && b.visible && b.unsaved() {
		state := b.draftState()
		b.session.SwitchDraft = &state
	}
	if msg.backup != nil {
		msg.backup.Mono.SetBypass(p.controls.Bypassed())
	}
	// Reapplying the current sound is not a save. Use the preview-return
	// handoff for both a stopped restart and a live adoption.
	if msg.backup != nil || msg.keepAmpEdits {
		b.session.BeforePreview = &library.Performance{
			OtherInput: p.otherInput, OtherOutput: p.otherOutput,
			MemoryB: p.memoryB, OutputSelected: p.outputSelected,
		}
		if p.ampUnsaved() {
			base := p.baseline
			b.session.BeforePreview.Baseline = &library.Scene{Input: base.input, Output: base.output, Edit: base.edit}
			b.session.BeforePreview.BaselineMemory = base.memory
		}
	}
	b.session.Return = msg.backup
}

func (b *browser) previewHasAmpEdits() bool {
	return b != nil && b.session.BeforePreview != nil && b.session.BeforePreview.Baseline != nil
}

func (p panel) restart(msg libraryResult) (tea.Model, tea.Cmd) {
	p.savePreview(msg)
	msg.next.Mono.SetMuted(true)
	p.handoffPedals()
	p.browser.session.Next = msg.next
	p.browser.session.PendingSong = msg.song
	if msg.packAction != "" {
		p.browser.completePack(msg, true)
		h := p.browser.session.PackRestart
		h.Page, h.Block, h.Field, h.Band = p.page, p.block, p.field, p.band
	}
	notice := msg.request
	p.browser.session.RestartNotice = &notice
	p.browser.notice = "Restart"
	p.mute(true)
	p.quitting = true
	return p, tea.Quit
}

func (p panel) currentPreset() config.Preset {
	return p.snapshotRig(p.browser.original)
}

// Keep the same ordered stage edits for Library drafts and standalone saves.
func (p panel) snapshotRig(base config.Preset) config.Preset {
	q := library.Clone(base)
	q.InputDB, q.OutputDB = p.input, p.output
	q.GainMemory = p.savedGainMemory()
	library.ApplyRigSettings(q.Rig, p.controls.Settings())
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
		b.status = "Pitch example: -7 0.75"
		return
	}
	semi, semiErr := strconv.Atoi(fields[0])
	mix, ok := parsePitchMix(fields[1])
	pitch := dsp.Pitch{Semitones: semi, Mix: mix}
	if semiErr != nil || !ok || pitch.Validate() != nil {
		b.status = "Pitch -24 to 24 / Mix 0 to 1"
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

// Previewing a candidate keeps the draft and matching rows intact.
func (b *browser) filterQueryHistory() {
	b.historyPos, b.searchDraft = 0, b.text
	b.historyMatches = b.historyMatches[:0]
	needle := strings.ToLower(b.text)
	for _, query := range b.view().QueryHistory {
		if needle == "" || strings.Contains(strings.ToLower(query), needle) {
			b.historyMatches = append(b.historyMatches, query)
		}
	}
}

func (b *browser) editPrompt(msg tea.Msg) {
	before := b.text
	b.text = b.input.edit(before, msg, library.QueryInputLimit)
	if b.prompt == "Filter" && before != b.text {
		b.filterQueryHistory()
	}
}

func (b *browser) moveQueryHistory(key string) {
	history := b.historyMatches
	if key == "up" {
		if b.historyPos == len(history) {
			return
		}
		b.historyPos++
	} else {
		if b.historyPos == 0 {
			return
		}
		b.historyPos--
	}
	if b.historyPos == 0 {
		b.text = b.searchDraft
	} else {
		b.text = history[b.historyPos-1]
	}
}

func (b *browser) historyCount(tabs []string) int {
	count := 0
	for _, tab := range tabs {
		count += len(b.session.View(tab).QueryHistory)
	}
	return count
}

func (b *browser) hasRecentData() bool {
	return len(b.tabs[0].recentIDs) > 0 || b.session.CanUndoRecentDeletion() || b.session.CanRedoRecentDeletion() || b.session.HasOfflineRecent()
}

// Refresh the affected list and publish the change once per operation.
func (b *browser) finishHistoryChange(changed bool) {
	if !changed {
		return
	}
	if b.prompt == "Filter" {
		b.text = b.searchDraft
		b.filterQueryHistory()
		b.saveSelection("Filter")
	} else {
		b.filter()
		b.saveSelection("")
	}
}

// Retry only the write, without repeating an edit or toggling a favorite again.
// SaveSelection keeps the session dirty on failure.
func (b *browser) saveSelection(nextPrompt string) {
	if err := b.session.QueueSelection(); err != nil {
		b.saveReturnPrompt = nextPrompt
		b.prompt, b.status = "SelectionSaveError", err.Error()
		return
	}
	b.prompt, b.status = nextPrompt, ""
}

// Draft edits replace snapshots, including on undo and redo.
func (b *browser) unsaved() bool {
	return !reflect.DeepEqual(b.draft.Preset, b.savedPreset)
}

func (p panel) leaveLibrary(quit bool) (tea.Model, tea.Cmd) {
	b := p.browser
	dirty := b.unsaved()
	if quit || dirty {
		p.mute(true)
	}
	if quit {
		b.interruptSwitch()
		// A published fade can still replace this panel. Don't offer
		// y Discard while the next tick can change it to y Keep.
		if b.poll != nil {
			return p, nil
		}
	}
	if dirty && b.exitAction == "" {
		b.exitAction = "back"
		if quit {
			b.exitAction = "quit"
		}
		return p, nil
	}
	if dirty {
		// Discarding our edits must leave another session's draft alone.
		if err := b.session.ClearBackup(); err != nil && !errors.Is(err, library.ErrStateChanged) {
			b.exitAction = ""
			b.status = "Cannot delete draft " + err.Error()
			if b.pack != nil {
				b.pack.status = b.status
			}
			return p, nil
		}
		if b.backupFailed {
			b.backupFailed, b.status = false, ""
		}
	}
	b.exitAction = ""
	if quit {
		if dirty {
			b.draft = library.Draft{Preset: library.Clone(b.savedPreset)}
		}
		return p.requestQuit(false)
	}
	b.visible = false
	p.setPlayView(p.playView)
	return p, nil
}

func (p panel) libraryKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	b := p.browser
	s := b.session
	key := shortcut(msg)
	if !b.visible {
		if msg.IsRepeat {
			return p, nil
		}
		if s.Return != nil {
			switch key {
			case "y":
				s.Return = nil
				s.BeforePreview = nil
				b.resumeUnbackedDraft()
			case "n":
				if b.livePreview && !p.muted && s.Evaluate != nil {
					b.original = p.currentPreset()
					b.visible = true
					return p.prepareSwitch("n")
				}
				if s.BeginSwitch != nil {
					s.BeginSwitch(context.Background(), false)
				}
				req := b.beginRequest("n", nil)
				return p.finishLibrary(libraryResult{request: req, next: s.Return})
			}
			return p, nil
		}
		p.openLibrary(key == "g")
		return p, nil
	}
	if b.similar != nil {
		if key != "q" {
			b.similarKey(msg)
			return p, nil
		}
		b.closeSimilar()
	}
	if b.exitAction != "" {
		if !msg.IsRepeat {
			switch key {
			case "esc", "n":
				b.exitAction = ""
			case "y":
				return p.leaveLibrary(b.exitAction == "quit")
			}
		}
		return p, nil
	}
	if b.prompt == "Recover" {
		if !msg.IsRepeat {
			b.recoverKey(key)
		}
		return p, nil
	}
	defer b.trackDraft(b.draft.Preset, b.savedPreset)
	if b.helpSearch != nil {
		if !msg.IsRepeat || (key != "esc" && key != "enter") {
			b.searchHelp(msg)
		}
		return p, nil
	}
	if b.helpPage != 0 && b.prompt == "" && key != "q" {
		if !msg.IsRepeat || (key != "?" && key != "esc") {
			if key == "/" && !p.muted && !s.Offline {
				p.pendingInput = &msg
				return p, nil
			}
			b.moveHelp(key)
		}
		return p, nil
	}
	if b.starter != nil && key != "q" {
		return p, b.starterKey(msg, p.height)
	}
	if b.paths != nil && key != "q" {
		if v := b.paths.proposal; v != nil && v.confirm != 0 {
			if msg.IsRepeat {
				return p, nil
			}
			return p, b.proposalKey(key)
		}
		if !msg.IsRepeat && b.paths.proposal != nil && (key == "tab" || key == "1" || key == "2" || key == "3") {
			return p, b.proposalKey(key)
		}
		if key == "esc" || key == b.paths.key {
			if !msg.IsRepeat {
				b.paths = nil
			}
		} else {
			b.paths.move(key, p.contentWidth(), p.height)
		}
		return p, nil
	}
	if b.tone3000 != nil {
		return p.tone3000Key(msg)
	}
	if b.pack != nil && b.details == nil {
		return p.packKey(msg)
	}
	if b.details != nil && (key != "q" || b.pack != nil) {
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
		b.busy = false
		if !s.Offline {
			return p.leaveLibrary(false)
		}
		return p, nil
	}
	choosingRole := b.prompt == "IR" || b.prompt == "NAM"
	quit := key == "q" && (b.prompt == "" || b.prompt == "Pitch" || choosingRole)
	// Holding Esc to close a subview must not also exit the editor.
	if quit || key == "esc" && !msg.IsRepeat && s.Offline && b.prompt == "" && b.mixer == nil {
		if b.validating != nil {
			b.validating = nil
			b.busy = false
		}
		return p.leaveLibrary(true)
	}
	if b.mixer != nil {
		if b.mixer.check != nil || key == "c" || key == "d" {
			return p, p.mixerCheckKey(key, msg.IsRepeat)
		}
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
	if b.prompt == "ReplaceRig" {
		if msg.IsRepeat {
			return p, nil
		}
		switch key {
		case "n", "esc":
			b.prompt = ""
		case "y":
			b.prompt = ""
			e := b.entry()
			return p, b.validateEdit(true, func(d *library.Draft) error { return d.Apply("enter", e) })
		}
		return p, nil
	}
	if b.prompt == "SelectionSaveError" {
		if !msg.IsRepeat {
			switch key {
			case "r":
				b.saveSelection(b.saveReturnPrompt)
			case "esc":
				b.prompt, b.status = b.saveReturnPrompt, ""
			}
		}
		return p, nil
	}
	if b.prompt == "ClearRecent" || b.prompt == "PurgeRecent" || b.prompt == "PurgeHistory" || b.clearHistoryTabs != nil {
		if msg.IsRepeat || (key != "y" && key != "n" && key != "esc") {
			return p, nil
		}
		prompt, tabs := b.prompt, b.clearHistoryTabs
		b.clearHistoryTabs = nil
		b.prompt = ""
		if prompt == "PurgeHistory" || tabs != nil {
			b.prompt = "Filter"
		}
		if key == "y" {
			switch prompt {
			case "ClearRecent":
				b.finishHistoryChange(s.RemoveRecent(b.tabs[b.clearRecentTab].recentIDs...))
			case "PurgeRecent":
				s.PurgeRecentHistory()
				b.finishHistoryChange(true)
			case "PurgeHistory":
				s.PurgeQueryHistory()
				b.searchDraft, b.historyMatches = "", nil
				b.filter()
				b.finishHistoryChange(true)
			default:
				b.finishHistoryChange(s.DeleteQueries(tabs, ""))
			}
		}
		return p, nil
	}
	if b.prompt != "" {
		if msg.IsRepeat && (key == "enter" || key == "esc") {
			return p, nil
		}
		switch key {
		case "up", "down":
			if b.prompt == "Filter" {
				b.moveQueryHistory(key)
				return p, nil
			}
		case "esc":
			b.prompt = ""
		case "ctrl+p":
			if b.prompt == "Filter" && !msg.IsRepeat && s.HasQueryData() {
				b.prompt = "PurgeHistory"
			}
			return p, nil
		case "ctrl+d", "ctrl+x":
			if b.prompt != "Filter" {
				// Name, Save As and Pitch keep the text field's forward delete.
				b.editPrompt(msg)
				break
			}
			if !msg.IsRepeat {
				tabs := libraryKinds[b.tab : b.tab+1]
				if key == "ctrl+x" {
					tabs = libraryKinds[:]
				}
				if b.historyCount(tabs) > 0 {
					b.clearHistoryTabs = tabs
				}
			}
			return p, nil
		case "ctrl+z", "ctrl+y":
			if b.prompt != "Filter" || msg.IsRepeat {
				return p, nil
			}
			if key == "ctrl+z" {
				b.finishHistoryChange(s.UndoQueryDeletion())
			} else {
				b.finishHistoryChange(s.RedoQueryDeletion())
			}
			return p, nil
		case "delete":
			if b.prompt != "Filter" || b.historyPos == 0 {
				// Delete removes a search only while one is selected.
				b.editPrompt(msg)
				break
			}
			if !msg.IsRepeat {
				b.finishHistoryChange(s.DeleteQueries(libraryKinds[b.tab:b.tab+1], b.historyMatches[b.historyPos-1]))
			}
			return p, nil
		case "enter":
			action, value := b.prompt, strings.TrimSpace(b.text)
			b.prompt = ""
			switch action {
			case "Filter":
				s.CommitQuery(libraryKinds[b.tab], value)
				b.filter()
				b.saveSelection("")
			case "Pitch":
				b.editPitch(value)
			case "Name":
				b.draft.Rename(value)
			case "Save As":
				if value == "" {
					return p, nil
				}
				if ext := strings.ToLower(filepath.Ext(value)); ext != ".json" && ext != ".toml" {
					value += ".json"
				}
				dir, q := s.Dir, b.draft.Preset
				b.busy = true
				return p, func() tea.Msg { return libraryResult{saved: value, err: library.SaveAs(dir, value, q)} }
			}
		default:
			b.editPrompt(msg)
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
	if b.busy || msg.IsRepeat && key != "up" && key != "down" && key != "pgup" && key != "pgdown" {
		return p, nil
	}
	if key == "?" {
		b.helpPage = s.HelpPage()
		if b.helpPage < 1 || b.helpPage > len(libraryKeys) {
			b.helpPage = 1
		}
		return p, nil
	}
	if key == "f9" {
		return p, p.openSimilar()
	}
	if key == "f8" {
		b.paths = p.rigMap()
		return p, nil
	}
	if b.newRig() && (key == "1" || key == "2" || key == "3") {
		b.status = ""
		b.starter = &rigStarter{full: key == "1", dual: key == "3"}
		return p, nil
	}
	if key == "f7" {
		b.tone3000 = &tone3000View{parent: p.scanCtx, source: b.tone3000Fixture, selected: -1, retry: b.tone3000Retry}
		return p, nil
	}
	if key == "f6" {
		b.openPack(p.currentPreset())
		return p, nil
	}
	if key == "f4" {
		return p, b.reviewProposals("")
	}
	if key == "f3" {
		b.paths = b.exclusions()
		return p, nil
	}
	if key == "f2" {
		b.paths = newLibraryPaths(s.Catalog)
		return p, nil
	}
	if key == "a" {
		if len(b.ids) > 0 {
			b.details = newEntryDetails(s.Catalog, b.entry())
		}
		return p, nil
	}
	b.status = ""
	if !p.muted && !s.Offline && (key == "/" || key == "j" || key == "r" || key == "s") {
		p.pendingInput = &msg
		return p, nil
	}
	if b.reselect && (key == "enter" || key == "+") {
		b.status = "Changed · ↑↓ to select"
		return p, nil
	}
	switch key {
	case "f5":
		return p, b.rescan()
	case "esc", "i":
		if !s.Offline {
			return p.leaveLibrary(false)
		}
	case "tab", "shift+tab":
		step := 1
		if key == "shift+tab" {
			step = -1
		}
		b.tab = (b.tab + step + len(b.tabs)) % len(b.tabs)
		b.libraryTab = &b.tabs[b.tab]
		b.remember()
		b.saveSelection("")
	case "up", "down", "pgup", "pgdown", "home", "end":
		if len(b.ids) == 0 {
			return p, nil
		}
		page := max(1, b.listRows(p.contentWidth(), p.height))
		b.reselect = false
		row := b.list.move(msg, b.cursor, page)
		if row != b.cursor {
			b.cursor = row
			b.remember()
			b.saveSelection("")
		}
	case "left":
		b.draft.Index = max(0, b.draft.Index-1)
	case "right":
		b.draft.Index = max(0, min(len(b.draft.Preset.Rig.Blocks)-1, b.draft.Index+1))
	case "/":
		b.prompt, b.text = "Filter", ""
		b.filterQueryHistory()
	case "c":
		b.openMixer()
	case "n":
		blocks := b.draft.Preset.Rig.Blocks
		if len(blocks) == 0 || blocks[b.draft.Index].Kind != "nam" {
			b.status = "Select a NAM stage"
			return p, nil
		}
		b.prompt = "NAM"
	case "[", "]":
		q := library.Clone(b.draft.Preset)
		step := .5
		if key == "[" {
			step = -step
		}
		q.Rig.FineTrimDB = max(-6, min(6, q.Rig.FineTrimDB+step))
		b.draft.Change(q)
		b.status = fmt.Sprintf("Fine trim %+.1f dB · Rig match", q.Rig.FineTrimDB)
	case "J", "shift+j":
		q := library.Clone(b.draft.Preset)
		q.Rig.Drive2x = !q.Rig.Drive2x
		b.draft.Change(q)
		b.status = "Drive 2x OFF"
		if q.Rig.Drive2x {
			b.status = "Drive 2x ON · +48 samples"
		}
	case "j":
		b.prompt, b.text = "Pitch", ""
	case "r":
		b.prompt, b.text = "Name", ""
	case "s":
		if b.session.Dir == "" {
			b.status = "Set rig_dir or model_dir (F2 Paths)"
			return p, nil
		}
		b.prompt, b.text = "Save As", ""
	case "H", "shift+h":
		b.showHelpPage(3)
	case "ctrl+p":
		if b.hasRecentData() {
			b.prompt = "PurgeRecent"
		}
	case "ctrl+d", "ctrl+x":
		target := b.tab
		if key == "ctrl+x" {
			target = 0 // ALL contains each file once, including hidden entries.
		}
		if len(b.tabs[target].recentIDs) > 0 {
			b.clearRecentTab = target
			b.prompt = "ClearRecent"
		}
	case "ctrl+u":
		b.finishHistoryChange(s.UndoRecentDeletion())
	case "ctrl+r":
		b.finishHistoryChange(s.RedoRecentDeletion())
	case "delete":
		if len(b.ids) > 0 {
			b.finishHistoryChange(s.RemoveRecent(b.ids[b.cursor]))
		}
	case "f":
		if len(b.ids) > 0 {
			s.ToggleFavorite(b.ids[b.cursor])
			b.filter()
			b.saveSelection("")
		}
	case "g", "o":
		kind := libraryKinds[b.tab]
		view := s.View(kind)
		if key == "g" {
			view.FavoritesOnly = !view.FavoritesOnly
		} else {
			view.RecentFirst = !view.RecentFirst
		}
		s.SetView(kind, view)
		b.filter()
		b.saveSelection("")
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
		replace := selectAsset && (e.Kind == "rig" || e.Kind == "preset")
		if replace && b.unsaved() {
			b.prompt = "ReplaceRig"
			return p, nil
		}
		if key == "z" || replace {
			return p, b.validateEdit(selectAsset, func(d *library.Draft) error { return d.Apply(key, e) })
		}
		if err := b.draft.Apply(key, e); err != nil {
			b.status = err.Error()
		} else if key == "x" {
			b.status = "Removed from draft · Ctrl+Z Undo"
		} else if selectAsset {
			b.markRecent()
		}
	case "v", "p":
		if s.Offline {
			b.status = "Offline edit • s Save"
			return p, nil
		}
		return p.prepareSwitch(key)
	}
	return p, nil
}

func (b *browser) markRecent() {
	b.remember()
	b.session.MarkRecent(b.ids[b.cursor])
	b.filter()
	b.saveSelection("")
}

const keepRhythmNotice = "Rig unchanged · m then retry"

// MIDI and Play slots apply immediately when a live switch is possible.
func (p panel) applyRig(target *library.Entry) (tea.Model, tea.Cmd) {
	if p.clicking && p.browser.session.Evaluate == nil {
		p.browser.notice = keepRhythmNotice
		return p, nil
	}
	p.openLibrary(true)
	return p.prepareTarget("p", target)
}

func (p *panel) openLibrary(live bool) {
	if p.take.Active || p.take.Preparing {
		p.stopRecording()
	}
	p.help, p.menuOpen = false, false
	p.editNotice = ""
	b := p.browser
	s := b.session
	if !live || p.muted || s.Evaluate == nil && !p.clicking {
		p.mute(true)
	}
	b.original = p.currentPreset()
	b.draft = library.Draft{Preset: library.Clone(b.original)}
	// A draft has no pedal releases of its own. Start it with momentary
	// effects released, leaving the live controls and later draft edits alone.
	if p.holdsSwitch() {
		edit := p.controls.Settings()
		for _, binding := range s.Show.Bindings {
			if p.holding(binding) && binding.Action != "Tuner" {
				p.editSwitch(&edit, binding, false)
			}
		}
		library.ApplyRigSettings(b.draft.Preset.Rig, edit)
	}
	b.savedPreset = b.draft.Preset
	b.visible = true
	b.remember()
	b.status = ""
	b.offerRecovery()
}

func (p panel) prepareSwitch(key string) (tea.Model, tea.Cmd) {
	// The list and a queued Apply must use the same edit guard.
	if key == "p" && p.ampUnsaved() && !reflect.DeepEqual(p.browser.draft.Preset, p.currentPreset()) {
		if p.clicking {
			p.browser.status = "Unsaved Amp · mute before apply"
			return p, nil
		}
		return p.askEdits("Replace unsaved Amp", func(p panel) (tea.Model, tea.Cmd) {
			return p.prepareTarget("p", nil)
		})
	}
	return p.prepareTarget(key, nil)
}

func (p panel) prepareTarget(key string, target *library.Entry) (tea.Model, tea.Cmd) {
	original := p.browser.original
	if key == "v" {
		if p.holdsSwitch() {
			p.browser.status = "Release MIDI pedal first"
			return p, nil
		}
		// A held effect may have been released since opening Library.
		original = p.currentPreset()
	}
	request := p.browser.beginRequest(key, target)
	return p.switchWorker(key, target, request, original, nil, "")
}

// switchWorker owns preparation, pinning, fade admission and the stopped
// candidate for both ordinary Rig switches and a Pack stage audition.
func (p panel) switchWorker(key string, target *library.Entry, request library.SwitchRequest, original config.Preset, build func(*libraryResult) (config.Preset, error), packAction string) (tea.Model, tea.Cmd) {
	// Resolve the draft before a worker can publish a fade or request a
	// stopped restart. Both paths replace the panel and its Practice state.
	return p.guardPractice("Switch Rig", func(p panel) (tea.Model, tea.Cmd) {
		return p.startSwitchWorker(key, target, request, original, build, packAction)
	})
}

func (p panel) startSwitchWorker(key string, target *library.Entry, request library.SwitchRequest, original config.Preset, build func(*libraryResult) (config.Preset, error), packAction string) (tea.Model, tea.Cmd) {
	b := p.browser
	q := b.draft.Preset
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.switching, b.busy = true, true
	if key != recallRigSlot {
		b.midiTarget = target
	}
	evaluate, restore := b.session.Evaluate, b.session.Return
	if begin := b.session.BeginSwitch; begin != nil {
		ctx = begin(ctx, !p.muted && evaluate != nil)
	}
	prepare, match := b.session.PreparePlayback, b.session.MatchLevel
	var trim float64
	var matched bool
	if key == "v" && !b.session.Offline {
		trim, matched = p.controls.RigTrimDB()
	}
	if prepare == nil {
		prepare = func(_ context.Context, p config.Preset, bpm int) (*library.Ready, error) {
			return library.PrepareAtTempo(p, bpm)
		}
	}
	offline := b.session.Offline
	keepEdits := key == "p" && target == nil && build == nil && p.ampUnsaved() && reflect.DeepEqual(q, p.currentPreset())
	return p, func() tea.Msg {
		result := libraryResult{request: request, packAction: packAction, keepAmpEdits: keepEdits}
		if key == "n" {
			result.next = restore
		} else {
			if ctx.Err() != nil {
				result.err = ctx.Err()
				return result
			}
			if build != nil {
				q, result.err = build(&result)
				if result.err != nil || offline {
					return result
				}
			}
			if target != nil {
				// Load, check the catalog hash and pin assets off the event loop.
				d := library.Draft{Preset: q}
				if err := d.Apply("enter", *target); err != nil {
					if key == recallRigSlot {
						err = fmt.Errorf("F5 Scan / reassign slot: %w", err)
					}
					result.err = err
					return result
				}
				q = d.Preset
				if ctx.Err() != nil {
					result.err = ctx.Err()
					return result
				}
				if offline && key == recallRigSlot {
					result.slotDraft = &q
					return result
				}
			}
			result.next, result.err = prepare(ctx, q, result.songBPM)
			if result.err == nil && match != nil {
				base := result.next.Preset
				if result.sceneBase != nil {
					base = *result.sceneBase
				}
				result.err = match(ctx, base, result.next.Mono)
			}
			if result.err == nil && key == "v" && ctx.Err() == nil {
				result.backup, result.err = prepare(ctx, original, 0)
				if result.err != nil {
					result.err = fmt.Errorf("Revert %w", result.err)
				} else if matched {
					result.backup.Mono.SetRigTrimDB(trim)
				}
			}
		}
		if result.err == nil && !p.muted && evaluate != nil && ctx.Err() == nil {
			result.fade, result.err = evaluate(ctx, original, result.next)
			if packAction == "return" && result.err != nil {
				// The pinned return processor is already prepared. It can
				// restart muted even if a fresh admission probe fails.
				result.fade, result.err = nil, nil
			}
		}
		return result
	}
}

func (b *browser) searchLines(title, prompt string, w, height int) []string {
	history := b.historyMatches
	total := len(b.view().QueryHistory)
	heading := fmt.Sprintf("Search history  %d", len(history))
	if total == 0 {
		heading = "No search history"
	} else if len(history) == 0 {
		heading = "No matching history"
	} else if b.historyPos > 0 {
		heading = fmt.Sprintf("Search history %d/%d  Del Delete", b.historyPos, len(history))
	}
	actions := ""
	if total > 0 {
		actions = "Clear Ctrl+D tab Ctrl+X all tabs"
	} else if b.historyCount(libraryKinds[:]) > 0 {
		actions = "Clear Ctrl+X all tabs"
	}
	lines := []string{title, b.tabBar(w), heading}
	help := []string{
		prompt,
		"↑↓ History Enter Confirm Esc Back",
	}
	if b.session.HasQueryData() {
		help = append(help, "Ctrl+P Purge all search history")
	}
	if actions != "" {
		help = append(help, actions)
	}
	var hints []string
	if b.session.CanUndoQueryDeletion() {
		hints = append(hints, "Ctrl+Z Undo")
	}
	if b.session.CanRedoQueryDeletion() {
		hints = append(hints, "Ctrl+Y Redo")
	}
	if len(hints) > 0 {
		help = append(help, "Delete  "+strings.Join(hints, "  "))
	}
	// Reserve room for two results before showing additional search tips.
	for _, tip := range []string{
		"kind:NAM tag:clean  Blank to clear",
		"NAME: PATH: AUTHOR: MAKE: GEAR: TAG:",
		"kind: bytes: Space=AND Match=part",
	} {
		if height-len(lines)-len(help) <= 2 {
			break
		}
		help = append(help, tip)
	}
	// Place the latest query just above the input so Up moves visually up.
	rows := min(len(history), max(0, height-len(lines)-len(help)))
	start := min(max(0, b.historyPos-1-rows/2), len(history)-rows)
	for i := start + rows; i > start; i-- {
		line := ansi.Truncate(history[i-1], w-2, "…")
		if i == b.historyPos {
			lines = append(lines, "\x1b[7m› "+line+"\x1b[0m")
		} else {
			lines = append(lines, "  "+line)
		}
	}
	for _, line := range help {
		lines = append(lines, ansi.Truncate(line, w, "…"))
	}
	return lines
}

const minPaneWidth = 72 // 36 for controls, 3 for the divider, 33 for SHA256.

func (b *browser) listRows(w, height int) int {
	// Reserve the same space across independently filtered tabs.
	rows := 0
	for i := range b.tabs {
		tab := &b.tabs[i]
		rows = max(rows, len(tab.ids))
		if w >= minPaneWidth && len(tab.ids) > 0 {
			entry := b.session.Entries[tab.ids[tab.cursor]]
			rows = max(rows, len(entry.Stages)+3)
		}
	}
	// Keep the heading, tab bar, selection, draft heading and selected
	// stage, audio state, two primary actions and one status/warning.
	const reserved = 2 + 1 + 2 + 1 + 2 + 1
	if w >= minPaneWidth {
		return max(0, min(height-reserved, 20, max(6, rows)))
	}
	// Without a preview pane, leave room for references and nearby stages.
	return max(0, min(height-reserved-2, 10, rows))
}

func (b *browser) emptySelection(view library.TabView) string {
	kind := libraryKinds[b.tab]
	path, available := b.session.NAMFolder()
	switch {
	case b.total > 0 && view.Query != "" && view.FavoritesOnly:
		return "None: / Enter clear, g clear ★"
	case b.total > 0 && view.Query != "":
		return "None: / then Enter clears search"
	case b.total > 0 && view.FavoritesOnly:
		return "None: g clear ★"
	case kind == "nam" || kind == "all" && b.total == 0 && (b.session.Skipped+len(b.loadFailures) == 0 || path != "" && !available):
		if b.excludedKinds["nam"] {
			return "NAM files skipped · F3 details"
		}
		switch {
		case path == "":
			return "model_dir unset · ? then 6"
		case !available:
			return "NAM folder unavailable · F2 Paths"
		default:
			return "No usable NAM files · F2 Paths"
		}
	// Failed selections remain in their original tab. Only ALL reports global failures.
	case kind == "all" && (b.session.Skipped > 0 || len(b.loadFailures) > 0),
		(kind == "nam" || kind == "ir") && b.excludedKinds[kind]:
		return "None: F3 Skipped/errors F5 Refresh"
	case b.excludedKinds[""], (kind == "preset" || kind == "rig") && b.excludedKinds["rig"]:
		return "None: F2 Paths F3 Skipped F5 Refresh"
	default:
		return "None: No files in this tab"
	}
}

func (b *browser) showList() bool {
	return b.similar == nil && b.starter == nil && b.tone3000 == nil && b.pack == nil && b.helpPage == 0 && b.paths == nil && b.details == nil && b.mixer == nil && b.prompt == ""
}

func (b *browser) lines(w, height int, muted bool) []string {
	s := b.session
	title := "Library Muted"
	if !muted {
		title = "Library Live m Mute"
	}
	if s.Offline {
		title = "Library Offline"
	}
	view := b.view()
	if b.exitAction != "" {
		action := "Close library?"
		if b.exitAction == "quit" {
			action = "Quit?"
		}
		return []string{title, "Discard unsaved Rig changes forever?", action, "y Discard  n / Esc Back"}
	}
	if b.starter != nil {
		return b.starter.lines(b, w, height)
	}
	if b.prompt == "Recover" {
		lines := []string{title, "Restore draft?", ansi.Truncate(strconv.Quote(b.recovery.Name), w, "…"), "y Restore  d Delete permanently", "Ctrl+C Quit and keep draft"}
		if b.status != "" {
			lines = append(lines, ansi.Truncate(strconv.Quote(b.status), w, "…"))
		}
		return lines
	}
	if view.FavoritesOnly {
		title += "  ★"
	}
	if view.RecentFirst {
		title += "  RECENT"
	}
	if b.helpPage != 0 && b.prompt == "" {
		return b.helpLines(title, w, height)
	}
	if b.paths != nil {
		if v := b.paths.proposal; v != nil && v.confirm != 0 {
			return v.confirmation(title, b.unsaved(), w)
		}
		return b.paths.lines(title, w, height)
	}
	if b.details != nil {
		return b.detailLines(title, w, height)
	}
	if b.mixer != nil {
		if b.mixer.check != nil {
			return b.mixer.check.lines(title, w)
		}
		return b.mixer.lines(title)
	}
	if b.prompt == "SelectionSaveError" {
		return []string{title, b.tabBar(w),
			"Library state save failed",
			"State file unchanged",
			ansi.Truncate(strconv.Quote(b.status), w, "…"),
			"Will retry on exit",
			"r Retry  Esc Back",
		}
	}
	if b.prompt == "ReplaceRig" {
		return []string{title, "Replace unsaved Rig and lose edits?", ansi.Truncate(strconv.Quote(b.entry().Name), w, "…"), ansi.Truncate(strconv.Quote(s.RelativePath(b.entry().Path)), w, "…"), "y Load all stages  n / Esc Back"}
	}
	if b.prompt == "ClearRecent" {
		target := b.clearRecentTab
		scope := strings.ToUpper(libraryKinds[target])
		if target == 0 {
			scope = "ALL (all types)"
		}
		return []string{title, b.tabBar(w),
			fmt.Sprintf("%s recent selections: %d", scope, len(b.tabs[target].recentIDs)),
			"Clear recent selections?",
			"Includes filtered entries",
			"Files and favorites stay",
			"y Delete  n / Esc Back",
		}
	}
	if b.prompt == "PurgeHistory" || b.prompt == "PurgeRecent" {
		count := fmt.Sprintf("%d searches", b.historyCount(libraryKinds[:]))
		question, detail := "Purge search history for all tabs?", "Includes queries and Undo/Redo"
		if b.prompt == "PurgeRecent" {
			count = fmt.Sprintf("%d visible recent selections", len(b.tabs[0].recentIDs))
			question, detail = "Purge selections for all tabs?", "Includes selection Undo/Redo"
		}
		return []string{title, b.tabBar(w),
			question, detail,
			count, "Permanent. Cannot undo.",
			"Updates the file immediately",
			"y Purge  n / Esc Back",
		}
	}
	if tabs := b.clearHistoryTabs; tabs != nil {
		scope := "All tabs"
		if len(tabs) == 1 {
			scope = strings.ToUpper(tabs[0])
		}
		return []string{title, b.tabBar(w),
			fmt.Sprintf("%s clear %d searches?", scope, b.historyCount(tabs)),
			"Includes filtered entries",
			"y Delete  n / Esc Back",
		}
	}
	fullWidth := w
	if b.showList() && w >= minPaneWidth {
		w = max(36, (fullWidth-2)/2)
	}
	e := b.entry()
	var selection string
	if len(b.ids) == 0 {
		selection = b.emptySelection(view)
	} else {
		star := ""
		if e.Favorite {
			star = "★"
		}
		label := b.labels[e.Path]
		position := fmt.Sprintf("%d/%d", b.cursor+1, len(b.ids))
		selection = label + position + " " + star + e.Kind
		// At 38 columns this can be the only visible candidate. Keep the
		// complete position and use the favorite star as the separator.
		available := w
		if b.showList() {
			available -= ansi.StringWidth(candidateHeading + " ")
		}
		used := ansi.StringWidth(selection)
		if label != "" && used > available {
			selection = label + position
			if e.Favorite {
				selection = strings.TrimSuffix(label, " ") + star + position
			}
		} else if used < available {
			path := strconv.Quote(s.RelativePath(e.Path))
			badge := rateBadge(e)
			room := available - used - 1 - ansi.StringWidth(badge)
			// Favor the path when the rate matches. Keep warnings visible.
			if room <= 0 || e.SampleRate == 48000 && ansi.StringWidth(path) > room {
				badge = ""
			}
			selection += " " + badge + path
		}
	}
	q := b.draft.Preset
	blocks := q.Rig.Blocks
	stage := "Empty • + Add stage"
	stageAction := ""
	selectionHelp := "Enter Add to draft"
	if len(blocks) > 0 {
		x := blocks[b.draft.Index]
		detail := x.Size
		selectionHelp = "Enter Replace stage in draft"
		if len(blocks) < 8 {
			selectionHelp += "  + Add"
		}
		if x.Kind == "ir" {
			stageAction = "z Role"
			detail = "IR " + x.Role
			if x.Role == "" {
				detail = "IR unset"
			}
		} else {
			if detail == "" {
				detail = "default"
			}
			if x.Role != "" {
				detail += " " + x.Role
			}
		}
		stage = fmt.Sprintf("%d/%d %s %s %q %q", b.draft.Index+1, len(blocks), branchLabel(x.Branch), detail, x.ID, filepath.Base(x.File))
	}
	if e.Kind == "preset" || e.Kind == "rig" {
		selectionHelp = "Enter Load stages into draft"
	}
	status := fmt.Sprintf("Skipped %d  / Search %q", s.Skipped, view.Query)
	if s.Skipped+len(b.loadFailures) > 0 {
		status = fmt.Sprintf("F3 Errors%d Skipped%d / Search %q", len(b.loadFailures), s.Skipped, view.Query)
	}
	hint := ""
	if len(b.tabs[0].recentIDs) > 0 {
		hint = "  Ctrl+X Clear all recent"
		if len(b.recentIDs) > 0 {
			hint = "  Clear Ctrl+D tab Ctrl+X all"
			if ansi.StringWidth(status+hint) > w {
				hint = "  Ctrl+D/Ctrl+X Clear"
			}
		}
	}
	if s.CanUndoRecentDeletion() || s.CanRedoRecentDeletion() {
		if len(b.recentIDs) > 0 {
			hint = "  ^D/^X"
		} else if len(b.tabs[0].recentIDs) > 0 {
			hint = "  ^X"
		}
		if s.CanUndoRecentDeletion() {
			hint += " Ctrl+U Undo"
		}
		if s.CanRedoRecentDeletion() {
			hint += " Ctrl+R Redo"
		}
	}
	if hint != "" && ansi.StringWidth(status+hint) > w && s.Skipped+len(b.loadFailures) == 0 {
		status = "/ Search " + strconv.Quote(view.Query)
	}
	status = ansi.Truncate(status, max(0, w-ansi.StringWidth(hint)), "…") + hint
	if b.status != "" {
		status = strconv.Quote(b.status)
	} else if b.backupFailed {
		status = "No draft backup · s Save As"
	}
	if b.prompt == "NAM" {
		status = "NAM role  Esc Back  q Quit"
	} else if b.prompt == "IR" {
		status = "IR role"
	} else if b.prompt != "" {
		prefix := b.prompt + " > "
		status = prefix + b.input.view(b.text, w-ansi.StringWidth(prefix))
	}
	if b.prompt == "Filter" {
		return b.searchLines(title, status, w, height)
	}
	if b.rescanning {
		status = "Rescanning…"
	} else if b.busy {
		status = "Working…"
	}
	help := "j Pitch v Preview p Apply Esc Back"
	if s.Offline {
		help = "j Pitch r Rename s Save As q Quit"
	}
	libraryHelp := "/ Search f★ g Filter o Recent u Undo"
	if e.Recent > 0 {
		const hint = "  Del Remove recent"
		if ansi.StringWidth(libraryHelp+hint) <= w {
			libraryHelp += hint
		} else {
			libraryHelp = "/ Search f★ g Filter o Recent Del"
		}
	}
	if hint := "  Ctrl+P Purge selections"; b.hasRecentData() && ansi.StringWidth(libraryHelp+hint) <= w {
		libraryHelp += hint
	}
	if b.showList() {
		warning := ""
		if pairs := q.DoubleCabPairs(); len(pairs) > 0 {
			pair := pairs[0]
			for _, candidate := range pairs {
				if candidate.NAM == b.draft.Index+1 || candidate.IR == b.draft.Index+1 {
					pair = candidate
					break
				}
			}
			warning = fmt.Sprintf("Warn: amp_cab + cab IR %d→%d %s", pair.NAM, pair.IR, branchLabel(pair.Branch))
			if len(pairs) > 1 {
				warning += fmt.Sprintf(" +%d", len(pairs)-1)
			}
		}
		if b.loadFailures[e.Path] != "" && warning == "" {
			warning = "Cannot load candidate · F3 details"
		}

		save := "s Save As"
		if s.Dir == "" {
			save = "F2 Paths"
		}
		help = "v Preview p Apply " + save + " Esc Back"
		if s.Offline {
			help = save + " Esc Quit a Info ?"
		}
		switch {
		case len(b.ids) == 0:
			selectionHelp = "Tab Next tab  / Search  F5 Refresh"
			help = strings.Replace(help, " a Info", "", 1)
			libraryHelp = strings.Replace(libraryHelp, " f★", "", 1)
		case b.reselect:
			selectionHelp = "Changed · ↑↓ to select"
		}
		edit := ""
		if len(blocks) > 0 {
			edit = "x Remove "
			if len(blocks) < 8 {
				edit += "d Copy "
			}
			if len(blocks) > 1 {
				edit += "h/l Move "
			}
		}
		edit += "r Name j Pitch"
		controls := []string{selectionHelp, help, libraryHelp, edit, "Shift+H History   : Rig slots"}
		if muted || s.Offline {
			controls = append(controls, "? / role  Search key bindings")
		} else {
			controls = append(controls, "? 4  Draft Rig keys")
		}
		return b.listLines(title, selection, status, warning, controls, fullWidth, height, w, muted)
	}
	lines := []string{title, selection, fmt.Sprintf("%q %q %q %d B", e.Name, e.Author, e.Make, e.Bytes), fmt.Sprintf("RIG  %q", q.Name), stage, status,
		selectionHelp,
		"x Remove d Copy h/l Move " + stageAction + " w Branch c Mix",
		libraryHelp, help}
	if pitch := q.Rig.Pitch; pitch != (dsp.Pitch{}) || b.prompt == "Pitch" {
		lines[3] = fmt.Sprintf("RIG %+dst %g %q", pitch.Semitones, pitch.Mix, q.Name)
	}
	if q.Rig.FineTrimDB != 0 {
		lines[3] = fmt.Sprintf("Fine %+.1f dB ", q.Rig.FineTrimDB) + lines[3]
	}
	if q.Rig.Drive2x {
		lines[3] = "Drive 2x " + lines[3]
	}
	if b.unsaved() {
		lines[3] = "*Unsaved " + lines[3]
	}
	if b.prompt == "NAM" {
		lines[6] = "1 amp_head   2 amp_cab"
		lines[7] = "3 cab        4 pedal"
		lines[8] = "5 preamp     6 power_amp"
		lines[9] = "7 eq         8 unknown   0 unset"
	}
	if b.prompt == "IR" {
		lines[6] = "1 Room    2 Reverb"
		lines[7] = "3 Cab     0 unset"
		lines[8] = "Long IRs require Room or Reverb"
		lines[9] = "Number Select  Esc Back  q Quit"
	}
	if b.prompt == "Name" || b.prompt == "Save As" {
		lines[9] = "Enter Confirm  Esc Back"
	}
	if b.prompt == "Pitch" {
		lines[6] = "Semitones -24 to 24 (int) Mix 0–1"
		lines[7] = "Example: -7 0.75 (75% wet)"
		lines[8] = "Either zero disables pitch"
		lines[9] = "Enter Confirm  Esc Back"
	}
	if !s.Offline {
		const actions = " r Rename s Save"
		lines[3] = ansi.Truncate(lines[3], w-ansi.StringWidth(actions), "…") + actions
	}
	bar := b.tabBar(fullWidth)
	// In compact mode keep the controls stationary across tabs.
	if height <= 10 {
		lines[1], lines[2] = bar, selection
	} else {
		rows := b.listRows(fullWidth, height)
		list := append([]string{bar}, b.fileRows(rows, w)...)
		if len(b.ids) == 0 {
			lines[2] = ""
			if rows > 0 {
				list[1], lines[1] = selection, ""
			}
		}
		lines = append(append(lines[:1:1], list...), lines[1:]...)
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w, "…")
	}
	return lines
}
