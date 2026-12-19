package tui

import (
	"context"
	"fmt"
	"path/filepath"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

// AIProposal is the newest staged batch as full presets. Presets[i].Rig == nil
// marks a row whose assets can no longer be resolved. Slot is -1 until loaded.
type AIProposal struct {
	Batch   string
	Presets []config.Preset
	Labels  []string
	Slot    int
}

// aiResult carries one finished AI scan back to its chooser.
type aiResult struct {
	owner *chooser
	id    uint64
	ai    *AIProposal
	err   error
}

// readAIProposal resolves the newest staged batch against the asset folders.
func readAIProposal(ctx context.Context, modelDir, irDir string, fullScale *float64) (*AIProposal, error) {
	batches, err := toneplan.Batches()
	if err != nil {
		return nil, err
	}
	catalog, err := library.ScanEditor(config.Config{AssetDirs: config.AssetDirs{ModelDir: modelDir, IRDir: irDir}})
	if err != nil {
		return nil, err
	}
	resolver := toneplan.Resolver{Catalog: catalog}
	batch := batches[0]
	ai := &AIProposal{Batch: batch.ID, Slot: -1}
	for i, spec := range batch.Plans {
		preset, err := resolver.Resolve(ctx, spec, config.Preset{})
		if err != nil || preset.Rig == nil || len(preset.Rig.Blocks) == 0 {
			ai.Presets = append(ai.Presets, config.Preset{})
			ai.Labels = append(ai.Labels, fmt.Sprintf("%d unavailable", i+1))
			continue
		}
		preset.Rig.FullScale = fullScale
		m, amp := preset.Rig.Master, preset.Rig.Blocks[0]
		ai.Presets = append(ai.Presets, preset)
		label := fmt.Sprintf("%d %s EQ %+d/%+d/%+d IN %+d", i+1, filepath.Base(amp.File), m.Bass, m.Middle, m.Treble, amp.InDB)
		if spec.Version == 3 {
			variant := spec.Variant
			if variant == "" {
				variant = "Custom"
			}
			gate := "off"
			if preset.Rig.Gate.Enabled {
				gate = fmt.Sprint(preset.Rig.Gate.Threshold)
			}
			label = fmt.Sprintf("%d %s IN%+d EQ%+d/%+d/%+d G%s %s", i+1, variant, amp.InDB, m.Bass, m.Middle, m.Treble, gate, filepath.Base(amp.File))
		}
		ai.Labels = append(ai.Labels, label)
	}
	return ai, nil
}

type aiNotice string

func pollAI() tea.Msg { return aiNotice(toneplan.LatestBatchID()) }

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
	id := c.aiID
	dir, irDir, fullScale := p.amp.Dir, p.amp.IRDir, p.amp.FullScale
	return func() tea.Msg {
		if parent.Err() != nil {
			return nil
		}
		ai, err := readAIProposal(parent, dir, irDir, fullScale)
		return aiResult{owner: c, id: id, ai: ai, err: err}
	}
}

func (p panel) finishAI(msg aiResult) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c == nil || c != msg.owner || !c.aiScanning || c.aiID != msg.id {
		return p, nil
	}
	c.aiScanning, c.aiScanned = false, true
	c.ai, c.aiErr, c.aiRow = msg.ai, "", 0
	if msg.err != nil || msg.ai == nil || len(msg.ai.Presets) == 0 {
		c.ai, c.aiErr = nil, "No AI proposals"
	} else {
		p.amp.seenAI = msg.ai.Batch
		p.pendingAI = ""
	}
	return p, nil
}

// aiKey handles the AI tab list keys.
func (p panel) aiKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c.scanning || c.aiScanning || c.ai == nil {
		return p, nil
	}
	switch msg.Keystroke() {
	case "up":
		c.aiRow = max(0, c.aiRow-1)
	case "down":
		c.aiRow = min(len(c.ai.Presets)-1, c.aiRow+1)
	case "home":
		c.aiRow = 0
	case "end":
		c.aiRow = len(c.ai.Presets) - 1
	case "enter":
		return p.loadAI(c.ai, c.aiRow)
	default:
		return p, nil
	}
	c.status = ""
	return p, nil
}

// loadAI prepares one candidate on a worker and starts it muted, like a saved Rig.
func (p panel) loadAI(ai *AIProposal, slot int) (tea.Model, tea.Cmd) {
	if ai == nil || slot < 0 || slot >= len(ai.Presets) || ai.Presets[slot].Rig == nil {
		return p, nil
	}
	result := p.beginCapture()
	preset := ai.Presets[slot]
	rig := *preset.Rig
	rig.Blocks = append(rig.Blocks[:0:0], rig.Blocks...)
	preset.Rig = &rig
	preset.InputDB, preset.OutputDB = result.next.Preset.InputDB, result.next.Preset.OutputDB
	loaded := *ai
	loaded.Slot = slot
	result.ai = &loaded
	return p, func() tea.Msg {
		ready, err := library.Prepare(preset)
		if err != nil {
			result.err = err
			return result
		}
		result.next.Preset, result.next.Mono = ready.Preset, ready.Mono
		return result
	}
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
		return append(lines, c.aiErr, "Ask the AI · F5 Rescan", "Esc Back")
	}
	footer := []string{"Enter Load muted  F5 Rescan"}
	if c.status != "" {
		footer = append([]string{c.status}, footer...)
	}
	room := max(1, p.height-len(lines)-len(footer))
	start := max(0, min(c.aiRow-room+1, len(c.ai.Labels)-room))
	for i := start; i < min(start+room, len(c.ai.Labels)); i++ {
		prefix := "  "
		if i == c.aiRow {
			prefix = "› "
		}
		lines = append(lines, prefix+ansi.Truncate(cleanLabel(c.ai.Labels[i]), max(1, w-2), "…"))
	}
	return append(lines, footer...)
}

const aiLiveRiseDB = 3

func sameAssets(a, b config.Preset) bool {
	if a.Rig == nil || b.Rig == nil || len(a.Rig.Blocks) == 0 || len(a.Rig.Blocks) != len(b.Rig.Blocks) {
		return false
	}
	for i, x := range a.Rig.Blocks {
		y := b.Rig.Blocks[i]
		if x.Kind != y.Kind || x.SHA256 == "" || x.SHA256 != y.SHA256 {
			return false
		}
	}
	return true
}

func liveRiseOK(current, target config.Preset) bool {
	a, b := current.Rig.Master, target.Rig.Master
	// Never open a closed gate live. Count simultaneous boosts together
	// without assuming that cuts elsewhere will cancel them out.
	rise := max(0, b.Bass-a.Bass) + max(0, b.Middle-a.Middle) + max(0, b.Treble-a.Treble) +
		max(0, target.Rig.Blocks[0].InDB-current.Rig.Blocks[0].InDB)
	return current.Rig.Gate == target.Rig.Gate && rise <= aiLiveRiseDB
}

func (p panel) nextAI() (tea.Model, tea.Cmd) {
	ai := p.amp.AI
	if ai == nil || len(ai.Presets) < 2 || ai.Slot < 0 || ai.Slot >= len(ai.Presets) {
		return p, nil
	}
	current := p.ampSnapshot()
	if !sameAssets(current, ai.Presets[ai.Slot]) {
		p.saveNotice = "AI set changed · o Tones"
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
	if sameAssets(current, target) && liveRiseOK(current, target) {
		v := p.controls.Settings()
		m := target.Rig.Master
		v.Master.Bass, v.Master.Middle, v.Master.Treble = m.Bass, m.Middle, m.Treble
		v.Blocks[0].InDB = target.Rig.Blocks[0].InDB
		if err := p.controls.UpdateEffects(v); err != nil {
			p.saveNotice = "AI candidate unchanged"
			return p, nil
		}
		ai.Slot = next
		p.saveNotice = fmt.Sprintf("AI %d/%d", next+1, n)
		return p, nil
	}
	p.refreshRecording()
	if p.take.Busy() {
		p.saveNotice = "Stop recording and wait for save"
		return p, nil
	}
	p.chooser = &chooser{wait: spinner.New(), tab: tabAI, ai: ai, aiScanned: true, aiRow: next}
	return p.loadAI(ai, next)
}
