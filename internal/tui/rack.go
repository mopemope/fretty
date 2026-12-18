package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	steel = lipgloss.NewStyle().Background(lipgloss.Color("#19202b")).Foreground(lipgloss.Color("#efe9da"))
	brass = lipgloss.Color("#f6c678")
	mint  = lipgloss.Color("#83dfc5")
	blue  = lipgloss.Color("#a8caff")
)

// Keep the three stages aligned even with wide filenames and no color.
type rackStage struct{ title, name, detail string }

func (stage rackStage) view(w int, color lipgloss.Style) string {
	center := steel.Width(w - 2).Align(lipgloss.Center)
	badge := color.Width(w - 2).Align(lipgloss.Center).Bold(true).Foreground(lipgloss.Color("#151a24"))
	body := strings.Join([]string{
		badge.Render(stage.title),
		center.Bold(true).Render(ansi.Truncate(stage.name, w-4, "…")),
		center.Render(stage.detail),
	}, "\n")
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Render(body)
}

func stageRow(w int, stages []rackStage) []string {
	colors := []lipgloss.Style{steel.Background(mint), steel.Background(brass), steel.Background(blue)}
	const link = "──▶"
	available := w - (len(stages)-1)*ansi.StringWidth(link)
	side := available / len(stages)
	if len(stages) == 3 {
		side--
	}
	var parts []string
	for i, stage := range stages {
		if i > 0 {
			parts = append(parts, link)
		}
		width := side
		if i == 1 {
			width = available - side*(len(stages)-1)
		}
		parts = append(parts, stage.view(width, colors[i]))
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Center, parts...), "\n")
}

func (p panel) signalRack(w, room int) []string {
	if p.rig != nil && !p.controls.Bypassed() {
		return p.rigRack(w, room)
	}
	in := rackStage{"IN", fmt.Sprintf("%+d dB", p.input), "Gain"}
	out := rackStage{"OUT", fmt.Sprintf("%+d dB", p.output), "Gain"}
	center := rackStage{"DRY", "Direct", "BYPASS"}
	if p.hasEffects && !p.controls.Bypassed() {
		center = rackStage{"NAM", p.name, "● ACTIVE"}
	}
	stages := []rackStage{in, center, out}
	var strip []string
	if p.demoTick != nil {
		d := demoRigs[p.demoIndex]
		stages = []rackStage{{"PEDAL", d.pedal, "● ON"}, {"AMP  /  NAM", d.amp, "● ON"}, {"CAB  /  IR", d.cab, "● ON"}}
		if room >= 8 && w >= 54 {
			strip = masterStrip(w, fmt.Sprintf("%d dB", d.gate), d.bass, d.middle, d.treble)
		}
	}
	if w < 54 || room < 5 {
		if p.demoTick == nil {
			return nil
		}
		lines := []string{section("DEMO RIG", w)}
		for _, stage := range stages {
			lines = append(lines, fmt.Sprintf("  %-12s %s", stage.title, stage.name))
		}
		return lines
	}
	lines := append(stageRow(w, stages), strip...)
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
			stages = append(stages, rackStage{fmt.Sprintf("%02d  %s", i+1, strings.ToUpper(b.Kind)), cleanLabel(b.ID), fmt.Sprintf("%s  Mix %.0f%%", on(!s.Bypass), 100*s.Mix)})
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
	if w >= 54 && room-len(lines) >= 3 {
		gate := "OFF"
		if v.Gate.Enabled {
			gate = fmt.Sprintf("%d dB", v.Gate.Threshold)
		}
		lines = append(lines, masterStrip(w, gate, v.Master.Bass, v.Master.Middle, v.Master.Treble)...)
	}
	return lines
}

func masterStrip(w int, gate string, bass, mid, treble int) []string {
	cell := steel.Width(w / 4).Align(lipgloss.Center)
	var labels, values string
	readings := []string{gate, fmt.Sprintf("%+d dB", bass), fmt.Sprintf("%+d dB", mid), fmt.Sprintf("%+d dB", treble)}
	for i, label := range []string{"GATE", "BASS", "MIDDLE", "TREBLE"} {
		if i == 3 {
			cell = cell.Width(w - 3*(w/4))
		}
		labels += cell.Foreground(brass).Bold(true).Render(label)
		values += cell.Render("◉ " + readings[i])
	}
	return []string{"", labels, values}
}
