package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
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
}

func stageCard(title, name string, off bool) rackStage {
	detail := "● ON"
	if off {
		detail = "○ OFF"
	}
	return rackStage{title, name, detail, off}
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

func stageRow(w int, stages []rackStage) []string {
	colors := []lipgloss.Style{steel.Background(mint), steel.Background(brass), steel.Background(blue)}
	return coloredStageRow(w, stages, colors)
}

func coloredStageRow(w int, stages []rackStage, colors []lipgloss.Style) []string {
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
		parts = append(parts, stage.view(width, colors[i]))
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Center, parts...), "\n")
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
	var colors []lipgloss.Style
	palette := [switchCount]lipgloss.Style{steel.Background(mint), steel.Background(brass), steel.Background(blue)}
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
		title = fmt.Sprintf("%d %s", i+1, title)
		if i == selected {
			title = "› " + title
		}
		blockNumbers = append(blockNumbers, i+1)
		colors = append(colors, palette[k])
		stages = append(stages, stageCard(title, name, edit.Blocks[i].Bypass))
	}
	if cards {
		return coloredStageRow(w, stages, colors)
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
	in := rackStage{"IN", fmt.Sprintf("%+d dB", p.input), "Gain", false}
	out := rackStage{"OUT", fmt.Sprintf("%+d dB", p.output), "Gain", false}
	center := rackStage{"DRY", "Direct", "BYPASS", false}
	if p.hasEffects && !p.controls.Bypassed() {
		edit := p.controls.Settings()
		center = stageCard("NAM", p.name, edit.Blocks[0].Bypass)
		if p.amp != nil && p.amp.CabFile != "" {
			out = stageCard("CAB / IR", p.cabName(), edit.Blocks[1].Bypass)
		}
	}
	if p.demoTick != nil && !p.demoNoAmp {
		d := demoRigs[p.demoIndex]
		center = stageCard("AMP  /  NAM", d.amp, p.demoStages[p.demoPre].Bypass)
		if p.demoNAM {
			center.title, center.name = "NAM", d.amp+".nam"
		}
		if p.demoCab != "" {
			out = stageCard("CAB / IR", p.demoCab, p.demoStages[len(p.demoPedals)+1].Bypass)
		}
		if len(p.demoPedals) > 0 {
			in = stageCard("PEDAL", p.demoPedals[0], p.demoStages[0].Bypass)
		}
	}
	stages := []rackStage{in, center, out}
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
	lines := stageRow(w, stages)
	if room > len(lines) {
		lines = append([]string{""}, lines...)
	}
	return lines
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
		var stages []rackStage
		for i, b := range blocks {
			s := v.Blocks[i]
			title, name := fmt.Sprintf("%02d  %s", i+1, strings.ToUpper(b.Kind)), cleanLabel(b.ID)
			if p.amp != nil {
				if b.Role == "pedal" {
					title = fmt.Sprintf("%02d  PEDAL", i+1)
				}
				title += " · " + name
				name = cleanLabel(filepath.Base(b.File))
			}
			stages = append(stages, rackStage{title, name, fmt.Sprintf("%s  Mix %.0f%%", on(!s.Bypass), 100*s.Mix), s.Bypass})
		}
		lines = append(lines, section(fmt.Sprintf("RIG  %d of %d", len(blocks), len(blocks)), w))
		lines = append(lines, stageRow(w, stages)...)
	} else {
		n := min(room-2, len(blocks))
		lines = append(lines, "", section(fmt.Sprintf("RIG  %d of %d", n, len(blocks)), w))
		for i, b := range blocks[:n] {
			s := v.Blocks[i]
			row := fmt.Sprintf("%2d  %-4s  %-3s  Mix %3.0f%%  %s", i+1, branchLabel(b.Branch), on(!s.Bypass), 100*s.Mix, cleanLabel(b.ID))
			lines = append(lines, ansi.Truncate(row, w, "…"))
		}
	}
	return lines
}
