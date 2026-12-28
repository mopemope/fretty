package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	border                  = lipgloss.NewStyle().Foreground(lipgloss.Color("#63768a"))
	focus                   = lipgloss.NewStyle().Background(lipgloss.Color("#12474b")).Foreground(mint).Bold(true)
	focusRail               = lipgloss.NewStyle().Foreground(mint).Render("┃")
	rail                    = border.Render("│")
	divider                 = border.Render("─")
	leftJoin, rightJoin     = border.Render("├"), border.Render("┤")
	topLeft, topRight       = border.Render("╭"), border.Render("╮")
	bottomLeft, bottomRight = border.Render("╰"), border.Render("╯")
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
	label, cells := fitCells(label, max(0, w-3))
	return divider + " " + style.Render(label) + border.Render(" "+strings.Repeat("─", max(0, w-cells-3)))
}

// Most rows already fit. Bound the speculative width scan to four bytes
// per cell so long labels go straight to Truncate's own width check.
func fitCells(s string, width int) (string, int) {
	if len(s) <= 4*width {
		if cells := ansi.StringWidth(s); cells <= width {
			return s, cells
		}
	}
	// Clipping before a wide grapheme can leave a spare cell.
	s = ansi.Truncate(s, width, "…")
	return s, ansi.StringWidth(s)
}

const gapMarked = "Audible gap marked"

// Use the margins first. A full-height view shares its title and footer
// with the frame so no controls or scrollable rows are lost.
func (p panel) layout(lines []string) string {
	w := p.contentWidth()
	// Ctrl+O also works inside panels without the Amp notice row. Keep
	// their existing recording, error and transport rows in place.
	if (p.saveNotice == gapMarked || !p.gapDeadline.IsZero()) && len(lines) > 0 && !slices.ContainsFunc(lines, func(row string) bool {
		return strings.Contains(row, gapMarked)
	}) {
		const mark = "  Gap marked"
		if ansi.StringWidth(lines[0]+mark) <= w {
			lines[0] += mark
		} else if len(lines) < p.height {
			lines = append(lines, "✓ "+gapMarked)
		}
	}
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
	var out strings.Builder
	size := 0
	for _, line := range lines {
		size += len(line)
	}
	out.Grow(size + len(lines)*(len(pad)+width+2*len(rail)+1))
	rows := len(lines)
	if separate {
		rows += 2
	}
	out.WriteString(strings.Repeat("\n", max(0, min(3, (p.height-rows)/2))))
	out.WriteString(pad)
	bar := ""
	if separate {
		bar = strings.Repeat("─", width-2)
		out.WriteString(border.Render("╭" + bar + "╮"))
	}
	for i, line := range lines {
		if i > 0 || separate {
			out.WriteByte('\n')
			out.WriteString(pad)
		}
		var cells int
		if right {
			line, cells = fitCells(line, w)
		} else {
			line = ansi.Truncate(line, w, "…")
		}
		left, end := rail, rail
		leftGap, rightGap := " ", " "
		switch {
		case strings.HasPrefix(line, divider):
			left, leftGap = leftJoin, divider
			if strings.HasSuffix(ansi.Strip(line), "─") {
				end, rightGap = rightJoin, divider
			}
		case !separate && i == 0:
			left, end = topLeft, topRight
		case !separate && i == len(lines)-1:
			left, end = bottomLeft, bottomRight
		}
		out.WriteString(left)
		if !right {
			out.WriteString(line)
			continue
		}
		if inset {
			out.WriteString(leftGap)
		}
		out.WriteString(line)
		fill := max(0, w-cells)
		if !separate && (i == 0 || i == len(lines)-1) && fill > 2 {
			out.WriteString(border.Render(" " + strings.Repeat("─", fill-1)))
			rightGap = divider
		} else {
			out.WriteString(strings.Repeat(" ", fill))
		}
		if inset {
			out.WriteString(rightGap)
		}
		out.WriteString(end)
	}
	if separate {
		out.WriteByte('\n')
		out.WriteString(pad)
		out.WriteString(border.Render("╰" + bar + "╯"))
	}
	return out.String()
}

// Join cell-aligned columns in place, using the left pane as the row budget.
func joinPanes(left, right []string, lw, rw int) []string {
	for i, row := range left {
		row, cells := fitCells(row, lw)
		other := ""
		if i < len(right) {
			other = ansi.Truncate(right[i], rw, "…")
		}
		left[i] = row + strings.Repeat(" ", max(0, lw-cells)) + " │ " + other
	}
	return left
}
