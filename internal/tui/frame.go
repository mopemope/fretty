package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	border    = lipgloss.NewStyle().Foreground(lipgloss.Color("#63768a"))
	focus     = lipgloss.NewStyle().Background(lipgloss.Color("#12474b")).Foreground(mint).Bold(true)
	focusRail = lipgloss.NewStyle().Foreground(mint).Render("┃")
	rail      = border.Render("│")
	divider   = border.Render("─")
)

func section(label string, w int) string {
	return panelSection(label, w, false)
}

func panelSection(label string, w int, active bool) string {
	style := accent
	if active {
		style = focus
		if ansi.StringWidth(label)+5 <= w {
			label = "› " + label
		}
	}
	label = ansi.Truncate(label, max(0, w-3), "…")
	return divider + " " + style.Render(label) + border.Render(" "+strings.Repeat("─", max(0, w-ansi.StringWidth(label)-3)))
}

// Use the margins first. A full-height view shares its title and footer
// with the frame so no controls or scrollable rows are lost.
func (p panel) layout(lines []string) string {
	w := p.contentWidth()
	right := p.width-w >= 3
	inset := p.width-w >= 5
	width := w + 1
	if right {
		width++
	}
	if inset {
		width += 2
	}
	separate := right && len(lines)+2 <= p.height
	pad := strings.Repeat(" ", (p.width-width)/2)
	for i, line := range lines {
		line = ansi.Truncate(line, w, "…")
		left, end := rail, rail
		leftGap, rightGap := " ", " "
		switch {
		case strings.HasPrefix(line, divider):
			left, end = border.Render("├"), border.Render("┤")
			leftGap, rightGap = divider, divider
		case !separate && i == 0:
			left, end = border.Render("╭"), border.Render("╮")
		case !separate && i == len(lines)-1:
			left, end = border.Render("╰"), border.Render("╯")
		}
		if !right {
			lines[i] = left + line
			continue
		}
		fill := max(0, w-ansi.StringWidth(line))
		if !separate && (i == 0 || i == len(lines)-1) && fill > 2 {
			line += border.Render(" " + strings.Repeat("─", fill-1))
			rightGap = divider
		} else {
			line += strings.Repeat(" ", fill)
		}
		if inset {
			left += leftGap
			end = rightGap + end
		}
		lines[i] = left + line + end
	}
	if separate {
		bar := strings.Repeat("─", width-2)
		lines = append([]string{border.Render("╭" + bar + "╮")}, lines...)
		lines = append(lines, border.Render("╰"+bar+"╯"))
	}
	return strings.Repeat("\n", max(0, min(3, (p.height-len(lines))/2))) + pad + strings.Join(lines, "\n"+pad)
}
