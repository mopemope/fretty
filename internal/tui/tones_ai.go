package tui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/assetcredit"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

// AIProposal is a staged batch as full presets. Presets[i].Rig == nil
// marks a row whose assets can no longer be resolved. Slot is -1 until loaded.
type AIProposal struct {
	Batch         string
	plans         []toneplan.PlanSpec
	receipts      [][]assetcredit.Receipt
	Presets       []config.Preset
	Labels        []string
	Slot          int
	trims         []*float64 // matched slots available for in-place changes
	baseline      dsp.Edit
	input, output int
}

var errExpired = errors.New("Expired · F5 Refresh")
var errAIChanged = errors.New("Assets changed · F5 Refresh")
var errQueue = errors.New("Queue unavailable · F5 Retry")

// Resolve each requested batch once per refresh. Revisiting a set must
// keep the original receipts for the load-time check, including Downloads.
type aiSets struct {
	batches  []toneplan.Batch
	catalog  *library.Catalog
	resolved []*AIProposal
	receipts map[string]assetcredit.Receipt
}

// A download can be inspected anew in another batch. Keep the first
// receipt per path, including missing receipts and same-hash copies.
func (sets aiSets) rememberReceipts(rig *dsp.Rig, receipts []assetcredit.Receipt) bool {
	if rig == nil || len(receipts) == 0 || len(receipts) != len(rig.Blocks) {
		return false
	}
	for i, b := range rig.Blocks {
		if first, ok := sets.receipts[b.File]; ok && first != receipts[i] {
			return false
		}
		sets.receipts[b.File] = receipts[i]
	}
	return true
}

func (sets aiSets) index(id string) int {
	return slices.IndexFunc(sets.batches, func(b toneplan.Batch) bool { return b.ID == id })
}

type aiResult struct {
	owner *chooser
	id    uint64
	batch string
	sets  aiSets
	ai    *AIProposal
	err   error
}

func (r *aiResult) read(ctx context.Context, cfg config.Config, fullScale *float64) {
	if r.sets.batches == nil {
		batches, err := toneplan.QueueBatches()
		if err != nil {
			r.err = errQueue
			return
		}
		r.sets.batches = batches
	}
	if r.batch == "" {
		if len(r.sets.batches) == 0 {
			return
		}
		r.batch = r.sets.batches[0].ID
	}
	i := r.sets.index(r.batch)
	if i < 0 {
		r.err = errExpired
		return
	}
	for _, ai := range r.sets.resolved {
		if ai.Batch == r.batch {
			r.ai = ai
			return
		}
	}
	if r.sets.catalog == nil {
		catalog, err := library.ScanEditor(cfg)
		if err != nil {
			r.err = errors.New("Assets unavailable · F5 Retry")
			return
		}
		r.sets.catalog = catalog
	}
	batch := r.sets.batches[i]
	// Only an accepted scan may publish new receipts to the chooser.
	seen := make(map[string]assetcredit.Receipt)
	maps.Copy(seen, r.sets.receipts)
	r.sets.receipts = seen
	resolver := toneplan.Resolver{Catalog: r.sets.catalog}
	ai := &AIProposal{Batch: batch.ID, plans: batch.Plans, Slot: -1, receipts: make([][]assetcredit.Receipt, len(batch.Plans))}
	for i, spec := range batch.Plans {
		preset, receipts, err := resolver.ResolveWithReceipts(ctx, spec)
		if err != nil || !r.sets.rememberReceipts(preset.Rig, receipts) {
			ai.Presets = append(ai.Presets, config.Preset{})
			ai.Labels = append(ai.Labels, fmt.Sprintf("%d unavailable", i+1))
			continue
		}
		ai.receipts[i] = receipts
		preset.Rig.FullScale = fullScale
		preset.Name = cleanLabel(filepath.Base(preset.Rig.Blocks[0].File))
		m, amp := preset.Rig.Master, preset.Rig.Blocks[0]
		ai.Presets = append(ai.Presets, preset)
		label := fmt.Sprintf("%d %s EQ %+d/%+d/%+d IN %+d", i+1, filepath.Base(amp.File), m.Bass, m.Middle, m.Treble, amp.InDB)
		if variant := spec.ShapeLabel(); spec.Version >= 3 || variant != "" {
			if variant == "" {
				variant = spec.Variant
			}
			if variant == "" {
				variant = "Custom"
				if spec.FX != nil {
					variant = proposalFXLabel(preset.Rig)
				}
			}
			gate := "off"
			if preset.Rig.Gate.Enabled {
				gate = fmt.Sprint(preset.Rig.Gate.Threshold)
			}
			if spec.Controls != nil {
				variant = fmt.Sprintf("GAIN %+d trim %s PRES%+d RES%+d %s", amp.AmpGain.DB, on(amp.AmpGain.Compensate), amp.AmpTone.Presence, amp.AmpTone.Resonance, variant)
			}
			label = fmt.Sprintf("%d %s IN%+d EQ%+d/%+d/%+d G%s %s", i+1, variant, amp.InDB, m.Bass, m.Middle, m.Treble, gate, filepath.Base(amp.File))
		}
		ai.Labels = append(ai.Labels, label)
	}
	r.ai = ai
	r.sets.resolved = append(slices.Clip(r.sets.resolved), ai)
}

// Keep the receipt itself, since the block alone cannot distinguish an
// imported credit from identical metadata embedded in the NAM.
func (ai *AIProposal) receiptsMatch(slot int, rig *dsp.Rig) bool {
	if rig == nil || slot >= len(ai.receipts) || len(ai.receipts[slot]) != len(rig.Blocks) {
		return false
	}
	for i, b := range rig.Blocks {
		r, state := assetcredit.ReadReceipt(b.File, b.SHA256)
		if state == assetcredit.Invalid || r != ai.receipts[slot][i] {
			return false
		}
	}
	return true
}

type aiNotice struct {
	revision uint64
	ids      []string
	err      error
}

func (p panel) pollAI() tea.Cmd {
	revision := p.amp.aiRevision
	return func() tea.Msg {
		ids, err := toneplan.PeekBatchIDs()
		return aiNotice{revision, ids, err}
	}
}

func (p *panel) noticeAI(msg aiNotice) {
	p.aiTicks = 0
	if !p.watchAI() || msg.revision != p.amp.aiRevision || msg.err != nil {
		return
	}
	p.pendingAI = ""
	for _, id := range msg.ids {
		if !slices.Contains(p.amp.seenAI, id) {
			p.pendingAI = id
			break
		}
	}
	c := p.chooser
	if c != nil && !c.loading && !c.aiScanning && c.ai != nil && !slices.Contains(msg.ids, c.aiBatch) {
		c.ai, c.aiErr = nil, errExpired.Error()
	}
}

func (p panel) watchAI() bool {
	return p.amp != nil && p.amp.Disabled == "" && p.demoTick == nil && p.browser == nil && p.comparison == nil
}

func (p *panel) startAI() {
	if p.watchAI() && p.amp.StartAI {
		p.amp.StartAI = false // The same port survives a muted restart.
		p.showAI()
	}
}

func (p *panel) showAI() {
	p.chooser = &chooser{tab: tabAI, wait: spinner.New()}
}

// scanAIOnce starts the first scan when the AI tab is shown.
func (p panel) scanAIOnce() tea.Cmd {
	c := p.chooser
	if c == nil || c.tab != tabAI || c.rig || c.aiScanned || c.aiScanning {
		return nil
	}
	parent := p.scanCtx
	if parent == nil {
		parent = context.Background()
	}
	c.status = ""
	c.aiScanning = true
	c.aiID++
	result := aiResult{owner: c, id: c.aiID, batch: c.aiBatch, sets: c.aiSets}
	cfg := config.Config{
		AssetDirs: config.AssetDirs{ModelDir: p.amp.Dir, IRDir: p.amp.IRDir},
		RigDir:    p.amp.RigDir, PresetDir: p.amp.PresetDir,
	}
	fullScale := p.amp.FullScale
	return func() tea.Msg {
		if parent.Err() != nil {
			return nil
		}
		result.read(parent, cfg, fullScale)
		return result
	}
}

func (p panel) finishAI(msg aiResult) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c == nil || c != msg.owner || !c.aiScanning || c.aiID != msg.id {
		return p, nil
	}
	if c.aiBatch != "" && msg.batch != c.aiBatch || msg.ai != nil && msg.ai.Batch != msg.batch {
		return p, nil
	}
	refreshed := c.aiSets.batches == nil
	c.aiScanning, c.aiScanned = false, true
	c.aiSets, c.ai, c.aiErr = msg.sets, msg.ai, ""
	if refreshed && msg.err != errQueue {
		p.amp.aiRevision++
		p.pendingAI, p.amp.seenAI = "", nil
		for _, b := range msg.sets.batches {
			p.amp.seenAI = append(p.amp.seenAI, b.ID)
		}
	}
	if msg.err != nil {
		c.aiErr = msg.err.Error()
	} else if msg.ai == nil {
		c.aiErr = "No AI proposals"
	} else {
		c.aiBatch = msg.batch
		if c.aiSlot == 0 {
			c.aiSlot = 1
		}
		if c.aiSlot > len(msg.ai.Presets) {
			c.ai, c.aiErr = nil, errExpired.Error()
		}
	}
	return p, nil
}

func (p panel) aiKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c.scanning || c.aiScanning {
		return p, nil
	}
	key := msg.Keystroke()
	if (key == "y" || key == "x") && !msg.IsRepeat {
		return p.shareAI(key == "x")
	}
	if key == "[" || key == "]" {
		i := c.aiSets.index(c.aiBatch)
		if i < 0 {
			i = 0
		} else if key == "[" {
			i++
		} else {
			i--
		}
		if i < 0 || i >= len(c.aiSets.batches) {
			return p, nil
		}
		c.aiBatch, c.aiSlot = c.aiSets.batches[i].ID, 1
		c.aiScanned = false
		return p, p.scanAIOnce()
	}
	if c.ai == nil {
		return p, nil
	}
	switch msg.Keystroke() {
	case "up":
		c.aiSlot = max(1, c.aiSlot-1)
	case "down":
		c.aiSlot = min(len(c.ai.Presets), c.aiSlot+1)
	case "home":
		c.aiSlot = 1
	case "end":
		c.aiSlot = len(c.ai.Presets)
	case "enter":
		ai, slot := c.ai, c.aiSlot-1
		if p.ampUnsaved() {
			return p.askEdits("Load AI candidate", func(p panel) (tea.Model, tea.Cmd) { return p.loadAI(ai, slot) })
		}
		return p.loadAI(ai, slot)
	default:
		return p, nil
	}
	c.status = ""
	return p, nil
}

// Recheck the same slot for both muted loads and in-place changes.
func (ai *AIProposal) checkSlot(slot int) error {
	batch, err := toneplan.QueuedBatch(ai.Batch)
	if err != nil {
		return errQueue
	}
	if slot < 0 || slot >= len(batch.Plans) || slot >= len(ai.plans) || !reflect.DeepEqual(batch.Plans[slot], ai.plans[slot]) {
		return errExpired
	}
	return nil
}

// loadAI prepares one candidate on a worker and starts it muted, like a saved Rig.
func (p panel) loadAI(ai *AIProposal, slot int) (tea.Model, tea.Cmd) {
	if ai == nil || slot < 0 || slot >= len(ai.Presets) || ai.Presets[slot].Rig == nil {
		return p, nil
	}
	result := p.beginCapture()
	preset := library.Clone(ai.Presets[slot])
	preset.InputDB, preset.OutputDB = result.next.Preset.InputDB, result.next.Preset.OutputDB
	loaded := *ai
	loaded.Slot = slot
	result.ai = &loaded
	audio := p.amp.Audio
	match := audio.MatchRigLevels && p.amp.DI == nil
	parent := p.scanCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	p.chooser.cancel = cancel
	return p, func() tea.Msg {
		defer cancel()
		if err := loaded.checkSlot(slot); err != nil {
			result.err = err
			return result
		}
		ready, err := library.Prepare(preset)
		if err != nil {
			result.err = err
			return result
		}
		if !loaded.receiptsMatch(slot, ready.Preset.Rig) {
			result.err = errAIChanged
			return result
		}
		if match {
			if err := loaded.prepareLevels(ctx, ready, audio); err != nil {
				result.err = err
				return result
			}
		}
		loaded.baseline = ready.Mono.Settings()
		loaded.input, loaded.output = preset.InputDB, preset.OutputDB
		result.next.Preset, result.next.Mono = ready.Preset, ready.Mono
		return result
	}
}

// Measure only slots that can use the same live processor. A failed
// alternative can still be retried through the stopped load.
func (ai *AIProposal) prepareLevels(ctx context.Context, ready *library.Ready, a config.Audio) error {
	p := ready.Preset
	if err := toneplan.MatchRigLevel(ctx, p, ready.Mono, a); err != nil {
		return err
	}
	ai.trims = make([]*float64, len(ai.Presets))
	current, _ := ready.Mono.RigTrimDB()
	ai.trims[ai.Slot] = &current
	for i, q := range ai.Presets {
		if i == ai.Slot || !sameAssets(ai.Presets[ai.Slot], q) || !sameAIControls(p, q) {
			continue
		}
		q.InputDB, q.OutputDB = p.InputDB, p.OutputDB
		if db, err := toneplan.RigLevelTrim(ctx, q, a.AutoNAMDBu, ready.Mono.OversampleFactor()); err == nil {
			ai.trims[i] = &db
		}
	}
	return ctx.Err()
}

// Fit all four saved values on a 38-column screen, including the slot.
func proposalAmpSummary(b dsp.Block) string {
	return fmt.Sprintf("GAIN%+d trim %s PRES%+d RES%+d", b.AmpGain.DB, on(b.AmpGain.Compensate), b.AmpTone.Presence, b.AmpTone.Resonance)
}

// aiLines renders the AI tab below the tab strip.
func (p panel) aiLines(lines []string, w int) []string {
	c := p.chooser
	if c.loading {
		return append(lines, c.status)
	}
	if c.rig {
		return append(lines, "Use F4 in Library", "Esc Back")
	}
	if c.scanning || c.aiScanning || !c.aiScanned {
		return append(lines, "Scanning…", "Esc Back")
	}
	if p.pendingAI != "" {
		lines = append(lines, "New AI set · F5 Rescan")
	}
	if c.ai == nil {
		lines = append(lines, c.aiErr)
		if c.status != "" {
			lines = append(lines, c.status)
		}
		lines = append(lines, shareHelp)
		if len(c.aiSets.batches) > 1 || len(c.aiSets.batches) == 1 && c.aiSets.index(c.aiBatch) < 0 {
			return append(lines, "[ ] Choose set  F5 Refresh  Esc Back")
		}
		return append(lines, "F5 Refresh  Esc Back")
	}
	// Reserve the selected row and one detail row even with both a
	// recording error and a clipping warning. Compress navigation first.
	n := len(c.aiSets.batches)
	set := c.aiSets.index(c.aiBatch) + 1
	footer := []string{shareHelp, "↑↓ Enter Load muted  F5 Refresh  Esc"}
	if c.status != "" {
		footer = append([]string{c.status}, footer...)
	}
	if p.pendingAI != "" && len(lines)+len(footer)+3 > p.height {
		if n > 1 {
			lines[len(lines)-1] += fmt.Sprintf("  [ ] %d/%d", set, n)
		}
	} else if n > 1 {
		lines = append(lines, fmt.Sprintf("Set %d/%d · [ Older  ] Newer", set, n))
	} else {
		lines = append(lines, "Only set · [ ] disabled")
	}
	if len(lines)+len(footer)+2 > p.height {
		footer = append(footer[:len(footer)-2], "Enter Load muted F5 y Share x Clear")
	}
	selectedLabel := c.ai.Labels[c.aiSlot-1]
	if r := c.ai.Presets[c.aiSlot-1].Rig; r != nil && len(lines)+len(footer)+2 <= p.height {
		role := "Amp+Cab"
		if r.Blocks[0].Role == "amp_head" {
			role = "Head+IR"
		}
		gate := "off"
		if r.Gate.Enabled {
			gate = fmt.Sprint(r.Gate.Threshold)
		}
		// Keep the selected amp readable even when Selected/Loaded leaves
		// too few columns for the full candidate label.
		amp := r.Blocks[0]
		detail := fmt.Sprintf("%s IN%+d dB Gate %s", role, amp.InDB, gate)
		if w < 56 && (amp.AmpGain != (dsp.AmpGain{}) || amp.AmpTone != (dsp.AmpTone{})) {
			summary := proposalAmpSummary(amp)
			if len(lines)+len(footer)+3 <= p.height {
				footer = append([]string{summary}, footer...)
			} else {
				// A set notice and a share status can leave just one detail row.
				shortRole := "Full"
				if amp.Role == "amp_head" {
					shortRole = "Head"
				}
				selectedLabel = fmt.Sprintf("%d %s IN%+d G%s", c.aiSlot, shortRole, amp.InDB, gate)
				detail = summary
			}
		}
		fx := proposalFXDetails(r, w)
		for _, b := range r.Blocks {
			if b.Role == "room" || b.Role == "reverb" {
				fx = append(fx, fmt.Sprintf("%s %.1f%% %s", b.Role, 100*b.Mix, cleanLabel(filepath.Base(b.File))))
			}
		}
		if len(lines)+len(footer)+len(c.ai.Labels)+len(fx)+2 <= p.height {
			footer = append(fx, footer...)
		}
		if len(lines)+len(footer)+3 <= p.height {
			footer = append([]string{detail, fmt.Sprintf("EQ %+d/%+d/%+d dB", r.Master.Bass, r.Master.Middle, r.Master.Treble)}, footer...)
		} else {
			footer = append([]string{detail}, footer...)
		}
	}
	room := max(1, p.height-len(lines)-len(footer))
	start := max(0, min(c.aiSlot-room, len(c.ai.Labels)-room))
	for i := start; i < min(start+room, len(c.ai.Labels)); i++ {
		prefix, mark, label := "  ", "", c.ai.Labels[i]
		if i+1 == c.aiSlot {
			prefix, mark, label = "› ", " Selected", selectedLabel
		}
		if loaded := p.amp.AI; loaded != nil && loaded.Batch == c.aiBatch && loaded.Slot == i {
			mark += " Loaded"
		}
		lines = append(lines, prefix+ansi.Truncate(cleanLabel(label), w-2-len(mark), "…")+mark)
	}
	return append(lines, footer...)
}

func (p panel) aiTrial() string {
	if p.amp == nil || p.amp.AI == nil {
		return ""
	}
	ai := p.amp.AI
	if ai.Slot < 0 || ai.Slot >= len(ai.Presets) {
		return ""
	}
	label, action := "trial", "s Save Rig"
	if p.controls.Settings() != ai.baseline || p.input != ai.input || p.output != ai.output || p.savedGainMemory() != (config.GainMemory{}) {
		label = "edited"
	}
	if p.hasSavedRig() {
		action = "s Overwrite S As"
	}
	return fmt.Sprintf("AI %s %d/%d · %s", label, ai.Slot+1, len(ai.Presets), action)
}

const aiLiveRiseDB = 3

func sameAssets(a, b config.Preset) bool {
	if a.Rig == nil || b.Rig == nil || len(a.Rig.Blocks) == 0 || len(a.Rig.Blocks) != len(b.Rig.Blocks) {
		return false
	}
	for i, x := range a.Rig.Blocks {
		y := b.Rig.Blocks[i]
		// Save may rebase a verified direct path through ../. Compare the
		// same file and credits because live EQ changes retain both.
		if x.Kind != y.Kind || x.Role != y.Role || filepath.Clean(x.File) != filepath.Clean(y.File) ||
			x.SHA256 == "" || !strings.EqualFold(x.SHA256, y.SHA256) ||
			x.Author != y.Author || x.Source != y.Source || x.License != y.License {
			return false
		}
	}
	return true
}

func proposalFXDetails(r *dsp.Rig, width int) []string {
	var lines []string
	for _, page := range []int{drivePage, tremoloPage, delayPage, compressorPage, chorusPage} {
		e := editor{page: page}
		name := e.pageName()
		if summary := e.presetSummary(r.FX, width-len(name)-1); summary != "" {
			lines = append(lines, name+" "+summary)
		}
	}
	return lines
}

func proposalFXLabel(r *dsp.Rig) string {
	var labels []string
	if d := r.FX.Drive; d.Enabled {
		labels = append(labels, fmt.Sprintf("DRV %ddB", d.GainDB))
	}
	if t := r.FX.Tremolo; t.Enabled {
		labels = append(labels, fmt.Sprintf("TRM %d%%", t.Depth))
	}
	if d := r.FX.Delay; d.Enabled {
		length := d.Sync
		if length == "" {
			length = fmt.Sprintf("%dms", d.TimeMS)
		}
		labels = append(labels, fmt.Sprintf("DLY %s %.0f%%", length, 100*d.Mix))
	}
	if c := r.FX.Compressor; c.Enabled {
		labels = append(labels, fmt.Sprintf("CMP %ddB", c.Threshold))
	}
	if h := r.FX.Chorus; h.Enabled {
		labels = append(labels, fmt.Sprintf("CHO %.0f%%", 100*h.Mix))
	}
	for _, b := range r.Blocks {
		if b.Role == "room" || b.Role == "reverb" {
			labels = append(labels, fmt.Sprintf("%s %.0f%%", b.Role, 100*b.Mix))
		}
	}
	return strings.Join(labels, " ")
}

// The in-place shortcut updates only IN and master EQ. These other
// controls must match both the saved slot and the edited sound.
func sameAIControls(current, target config.Preset) bool {
	x, y := current.Rig.Blocks[0], target.Rig.Blocks[0]
	if x.AmpGain != y.AmpGain || x.AmpTone != y.AmpTone || current.Rig.Gate != target.Rig.Gate ||
		current.Rig.FX.WithDefaults() != target.Rig.FX.WithDefaults() {
		return false
	}
	for i, b := range target.Rig.Blocks {
		if (b.Role == "room" || b.Role == "reverb") && current.Rig.Blocks[i].Mix != b.Mix {
			return false
		}
	}
	return true
}

func liveRiseOK(current, target config.Preset, trimRise float64) bool {
	a, b := current.Rig.Master, target.Rig.Master
	// Count simultaneous boosts without offsetting them against cuts.
	rise := max(0, b.Bass-a.Bass) + max(0, b.Middle-a.Middle) + max(0, b.Treble-a.Treble) +
		max(0, target.Rig.Blocks[0].InDB-current.Rig.Blocks[0].InDB)
	return float64(rise)+max(0, trimRise) <= aiLiveRiseDB && sameAIControls(current, target)
}

func (p panel) nextAI(confirmed bool) (tea.Model, tea.Cmd) {
	ai := p.amp.AI
	if ai == nil || len(ai.Presets) < 2 || ai.Slot < 0 || ai.Slot >= len(ai.Presets) {
		return p, nil
	}
	p.refreshRecording()
	if p.take.Busy() {
		p.saveNotice = "Stop recording and wait for save"
		return p, nil
	}
	current := p.ampSnapshot()
	if !sameAssets(current, ai.Presets[ai.Slot]) {
		p.saveNotice = p.hint("AI set changed · o Tones")
		return p, nil
	}
	n := len(ai.Presets)
	next := (ai.Slot + 1) % n
	for next != ai.Slot && ai.Presets[next].Rig == nil {
		next = (next + 1) % n
	}
	if next == ai.Slot {
		return p, nil
	}
	target := ai.Presets[next]
	// A manual edit can already equal the next preset. Still reload when
	// the saved controls differ so the edit baseline follows the new slot.
	var trim *float64
	var trimRise float64
	if ai.trims != nil {
		trim = ai.trims[next]
		if trim != nil {
			old, _ := p.controls.RigTrimDB()
			trimRise = *trim - old
		}
	}
	inPlace := (ai.trims == nil || trim != nil) && sameAssets(current, target) && sameAIControls(ai.Presets[ai.Slot], target) && liveRiseOK(current, target, trimRise)
	if !confirmed && p.ampUnsaved() {
		// An in-place switch preserves gains, gate and the other stage settings.
		v, b := p.controls.Settings(), p.baseline.edit
		if !inPlace || v.Master != b.Master || v.Blocks[0].InDB != b.Blocks[0].InDB {
			return p.askEdits("Next AI candidate", func(p panel) (tea.Model, tea.Cmd) { return p.nextAI(true) })
		}
	}
	if inPlace {
		if err := ai.checkSlot(next); err != nil {
			if err == errQueue {
				p.saveNotice = "Queue unavailable · w Retry"
			} else {
				p.saveNotice = "AI set changed · Shift+A Refresh"
			}
			return p, nil
		}
		if !ai.receiptsMatch(next, target.Rig) {
			p.saveNotice = p.hint("Assets changed · Shift+A Refresh")
			return p, nil
		}
		v := p.controls.Settings()
		m := target.Rig.Master
		v.Master.Bass, v.Master.Middle, v.Master.Treble = m.Bass, m.Middle, m.Treble
		v.Blocks[0].InDB = target.Rig.Blocks[0].InDB
		apply := func() error {
			if trim != nil {
				return p.controls.UpdateMatchedEffects(v, *trim)
			}
			return p.controls.UpdateEffects(v)
		}
		err := apply()
		if err == dsp.ErrAutoNAMLive {
			// Only the processor knows the applied trim. Keep unrelated edits
			// and retry the same IN/EQ change with the mute gate closed.
			p.muteFor("Auto NAM")
			err = apply()
		}
		if err != nil {
			p.failureNotice(effectNotice(err, "AI candidate unchanged"))
			return p, nil
		}
		p.edits = ampHistory{}
		ai.Slot = next
		ai.baseline.Master.Bass, ai.baseline.Master.Middle, ai.baseline.Master.Treble = m.Bass, m.Middle, m.Treble
		ai.baseline.Blocks[0].InDB = v.Blocks[0].InDB
		// Keep the stream but start a separate, unsaved trial.
		p.rigSource.Name, p.rigSource.RigPath, p.rigSource.RigHash = target.Name, "", ""
		p.name = cleanLabel(target.Name) + " / RIG"
		// Preserve user edits carried into the new candidate (e.g. output gain).
		p.markAmpClean()
		p.baseline.memory = config.GainMemory{}
		p.baseline.edit, p.baseline.input, p.baseline.output = ai.baseline, ai.input, ai.output
		return p, nil
	}
	p.chooser = &chooser{wait: spinner.New(), tab: tabAI, ai: ai, aiScanned: true, aiSlot: next + 1, aiBatch: ai.Batch}
	return p.loadAI(ai, next)
}
