package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
)

var (
	steel      = lipgloss.NewStyle().Background(lipgloss.Color("#19202b")).Foreground(lipgloss.Color("#efe9da"))
	brass      = lipgloss.Color("#f6c678")
	mint       = lipgloss.Color("#83dfc5")
	blue       = lipgloss.Color("#a8caff")
	coral      = lipgloss.Color("#ff967f")
	violet     = lipgloss.Color("#c5a4ff")
	ink        = lipgloss.Color("#151a24")
	badgeStyle = lipgloss.NewStyle().Foreground(ink).Bold(true)
)

// Keep the stages aligned even with wide filenames and no color.
type rackStage struct {
	title, name, detail string
	off                 bool
	colorIndex          int // By position for a serial Rig, by switch kind for pedals.
}

func stageCard(title, name string, off bool, colorIndex int) rackStage {
	detail := "● ON"
	if off {
		detail = "○ OFF"
	}
	return rackStage{title, name, detail, off, colorIndex}
}

func (stage rackStage) view(w int, color lipgloss.Style) string {
	center := steel.Width(w - 2).Align(lipgloss.Center)
	if stage.off {
		color = steel.Background(lipgloss.Color("#939ba6"))
		center = center.Foreground(lipgloss.Color("#aeb7c3"))
	}
	badge := badgeStyle.Background(color.GetBackground()).Width(w - 2).Align(lipgloss.Center)
	body := strings.Join([]string{
		badge.Render(ansi.Truncate(stage.title, w-2, "…")),
		center.Bold(true).Render(ansi.Truncate(stage.name, w-2, "…")),
		center.Foreground(color.GetBackground()).Render(stage.detail),
	}, "\n")
	frame := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(color.GetBackground())
	if strings.HasPrefix(stage.title, "›") {
		frame = frame.Border(lipgloss.ThickBorder()).BorderForeground(mint)
	}
	return frame.Render(body)
}

// Panel copies share only the most recent card row. Layout, meters and
// compact text stay outside the cache.
type rackCache = atomic.Pointer[rackRendering]

type rackRendering struct {
	width  int
	stages []rackStage
	rows   []string
}

func (p panel) markStage(i int, title string) string {
	if !p.wideDashboard() || p.baseline == nil || p.baseline.rig == nil {
		return title
	}
	blocks := p.switchBlocks()
	if p.amp == nil && p.demoTick == nil && p.rig != nil {
		blocks = p.rig.Blocks
	}
	if i >= len(blocks) {
		return title
	}
	b := p.baseline
	if i >= len(b.rig.Blocks) || b.edit.Blocks[i] != p.stageSettings().Blocks[i] ||
		b.rig.Blocks[i].File != blocks[i].File || b.rig.Blocks[i].SHA256 != blocks[i].SHA256 {
		return title + " ●"
	}
	return title
}

func (p panel) stageRow(w int, stages []rackStage) []string {
	if p.rackCache != nil {
		if c := p.rackCache.Load(); c != nil && c.width == w && slices.Equal(c.stages, stages) {
			return slices.Clone(c.rows)
		}
	}
	palette := [switchCount]lipgloss.Style{steel.Background(mint), steel.Background(brass), steel.Background(blue)}
	link := "──▶"
	if len(stages) > 4 {
		link = "▶"
	}
	available := w - (len(stages)-1)*ansi.StringWidth(link)
	side := available / len(stages)
	if len(stages) == 3 && w >= 54 {
		side--
	}
	var parts []string
	for i, stage := range stages {
		if i > 0 {
			parts = append(parts, strong.Foreground(brass).Render(link))
		}
		width := side
		if len(stages) > 4 {
			if i < available%len(stages) {
				width++
			}
		} else if i == 1 {
			width = available - side*(len(stages)-1)
		}
		parts = append(parts, stage.view(width, palette[stage.colorIndex]))
	}
	rows := strings.Split(lipgloss.JoinHorizontal(lipgloss.Center, parts...), "\n")
	if p.rackCache != nil {
		p.rackCache.Store(&rackRendering{w, slices.Clone(stages), slices.Clone(rows)})
	}
	return rows
}

func (p panel) pedalRack(w, room int) []string {
	blocks := p.switchBlocks()
	amp, pedals := library.PedalTargets(blocks)
	selected := -1
	if p.stageMix.chain && p.chooser == nil {
		selected = p.mixStages()[p.stageMix.row].index
	}
	if len(blocks) == 0 || selected < 0 && !p.demoNoAmp && (len(pedals) == 0 || len(pedals) == 1 && pedals[0] < amp) {
		return nil
	}
	edit := p.stageSettings()
	cards := room >= 5 && w >= len(blocks)*13
	var stages []rackStage
	var blockNumbers []int // Compact rows omit blocks that cannot be selected.
	for i, b := range blocks {
		k := switchKind(b)
		if b.Branch != "" || k < 0 {
			if selected < 0 {
				return nil
			}
			cards = false
			if k < 0 {
				continue
			}
		}
		name := cleanLabel(filepath.Base(b.File))
		if p.demoTick != nil {
			name = strings.TrimSuffix(b.ID, ".wav")
		}
		title := strings.ToUpper(switchNames[k])
		if k == pedalSwitch && amp >= 0 {
			title = pedalSide(i, amp)
		}
		if p.wideDashboard() {
			title = fmt.Sprintf("%02d %s [%d]", i+1, title, firstStageKey+k)
		} else {
			title = fmt.Sprintf("%d %s", i+1, title)
		}
		if i == selected {
			title = "› " + title
		}
		blockNumbers = append(blockNumbers, i+1)
		card := stageCard(p.markStage(i, title), name, edit.Blocks[i].Bypass, k)
		if p.wideDashboard() && w >= len(blocks)*18 {
			card.detail = fmt.Sprintf("%s Mix %.0f%%", on(!card.off), 100*edit.Blocks[i].Mix)
		}
		if i == selected && cards {
			v := edit.Blocks[i]
			card.detail = []string{fmt.Sprintf("IN %+d dB", v.InDB), fmt.Sprintf("OUT %+d dB", v.OutDB), fmt.Sprintf("MIX %.0f%%", v.Mix*100)}[p.stageMix.field]
		}
		stages = append(stages, card)
	}
	if cards {
		return p.stageRow(w, stages)
	}

	var lines []string
	width := (w - 1) / 2
	for i, stage := range stages {
		style := steel.Foreground(mint)
		if stage.off {
			style = steel.Foreground(lipgloss.Color("#aeb7c3"))
		}
		label := fmt.Sprintf(" %-8s %-5s %s", stage.title, stage.detail, stage.name)
		if width < 27 {
			label = fmt.Sprintf("%d %-3s %s", blockNumbers[i], on(!stage.off), stage.name)
		}
		if strings.HasPrefix(stage.title, "›") {
			style = focus
			if width < 27 {
				label = "› " + label
			}
		}
		cell := style.Width(width).Render(ansi.Truncate(label, width, "…"))
		if i%2 == 0 {
			lines = append(lines, cell)
		} else {
			lines[len(lines)-1] += " " + cell
		}
	}
	return lines
}

func (p panel) signalRack(w, room int) []string {
	if !p.controls.Bypassed() {
		if rack := p.pedalRack(w, room); rack != nil {
			return rack
		}
	}
	if p.rig != nil && !p.controls.Bypassed() {
		return p.rigRack(w, room)
	}
	in := rackStage{"IN", fmt.Sprintf("%+d dB", p.input), "Gain", false, 0}
	out := rackStage{"OUT", fmt.Sprintf("%+d dB", p.output), "Gain", false, 2}
	center := rackStage{"DRY", "Direct", "BYPASS", false, 1}
	if p.hasEffects && !p.controls.Bypassed() {
		edit := p.controls.Settings()
		center = stageCard("NAM", p.name, edit.Blocks[0].Bypass, ampSwitch)
		if p.amp != nil && p.amp.CabFile != "" {
			out = stageCard("CAB / IR", p.cabName(), edit.Blocks[1].Bypass, cabSwitch)
		}
	}
	if p.demoTick != nil && !p.demoNoAmp && !p.controls.Bypassed() {
		d := demoRigs[p.demoIndex]
		center = stageCard("AMP  /  NAM", d.amp, p.demoStages[p.demoPre].Bypass, ampSwitch)
		if p.demoNAM {
			center.title, center.name = "NAM", d.amp+".nam"
		}
		if p.demoCab != "" {
			out = stageCard("CAB / IR", p.demoCab, p.demoStages[len(p.demoPedals)+1].Bypass, cabSwitch)
		}
		if len(p.demoPedals) > 0 {
			in = stageCard("PEDAL", p.demoPedals[0], p.demoStages[0].Bypass, pedalSwitch)
		}
	}
	stages := []rackStage{in, center, out}
	if p.wideDashboard() && !p.controls.Bypassed() {
		for i, b := range p.switchBlocks() {
			if k := switchKind(b); k >= 0 {
				stages[k].title = p.markStage(i, fmt.Sprintf("%02d %s [%d]", i+1, strings.ToUpper(switchNames[k]), firstStageKey+k))
				v := p.stageSettings().Blocks[i]
				stages[k].detail = fmt.Sprintf("%s Mix %.0f%%", on(!v.Bypass), 100*v.Mix)
			}
		}
	}
	if w < 54 || room < 5 {
		if p.demoTick == nil {
			return nil
		}
		title := "DEMO RIG"
		if p.demoNAM {
			title = "DEMO NAM"
		}
		lines := []string{section(title, w)}
		for _, stage := range stages {
			lines = append(lines, fmt.Sprintf("  %-12s %s", stage.title, stage.name))
		}
		return lines
	}
	lines := p.stageRow(w, stages)
	if room > len(lines) {
		lines = append([]string{""}, lines...)
	}
	return lines
}

// A single line can still identify the route when there is no room for cards.
// Parallel stages have no serial ordering, so leave them to the branch list.
func (p panel) shortRoute(w int) string {
	if p.rig == nil || p.controls.Bypassed() || len(p.rig.Blocks) == 0 || len(p.rig.Blocks) > 3 {
		return ""
	}
	var names []string
	for _, b := range p.rig.Blocks {
		if b.Branch != "" {
			return ""
		}
		name := b.ID
		if b.File != "" {
			name = filepath.Base(b.File)
		}
		names = append(names, ansi.Truncate(cleanLabel(name), (w+3)/len(p.rig.Blocks)-3, "…"))
	}
	return strings.Join(names, " → ")
}

func (p panel) rigRack(w, room int) []string {
	v := p.controls.Settings()
	blocks := p.rig.Blocks
	// Only draw arrows if the entire signal path is serial and fits.
	cards := w >= 54 && room >= 6 && len(blocks) > 0 && len(blocks) <= 3
	for _, b := range blocks {
		if b.Branch != "" {
			cards = false
		}
	}
	var lines []string
	if cards {
		count, _ := p.stageCounts()
		var stages []rackStage
		for i, b := range blocks {
			s := v.Blocks[i]
			title, name := fmt.Sprintf("%02d  %s", i+1, strings.ToUpper(b.Kind)), cleanLabel(b.ID)
			if p.amp != nil {
				if b.Role == "pedal" {
					title = fmt.Sprintf("%02d  PEDAL", i+1)
				}
				title += " · " + name
				if k := switchKind(b); k >= 0 && p.wideDashboard() && count[k] == 1 {
					title = fmt.Sprintf("%02d %s [%d]", i+1, strings.ToUpper(switchNames[k]), firstStageKey+k)
				}
				if p.wideDashboard() && b.Role == "pedal" {
					if amp, _ := library.PedalTargets(blocks); amp >= 0 {
						title += " " + pedalSide(i, amp)
					}
				}
				name = cleanLabel(filepath.Base(b.File))
			}
			stages = append(stages, rackStage{p.markStage(i, title), name, fmt.Sprintf("%s  Mix %.0f%%", on(!s.Bypass), 100*s.Mix), s.Bypass, i})
		}
		lines = append(lines, section(fmt.Sprintf("RIG  %d of %d", len(blocks), len(blocks)), w))
		lines = append(lines, p.stageRow(w, stages)...)
	} else {
		n := min(room-2, len(blocks))
		lines = append(lines, "", section(fmt.Sprintf("RIG  %d of %d", n, len(blocks)), w))
		for i, b := range blocks[:n] {
			s := v.Blocks[i]
			row := fmt.Sprintf("%2d  %-4s  %-3s  Mix %3.0f%%  %s", i+1, branchLabel(b.Branch), on(!s.Bypass), 100*s.Mix, cleanLabel(b.ID))
			lines = append(lines, ansi.Truncate(p.markStage(i, row), w, "…"))
		}
	}
	return lines
}
