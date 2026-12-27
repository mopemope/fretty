package tui

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

var stageFields = [...]string{"IN", "OUT", "MIX"}

type stageMixFocus struct {
	active, chain bool
	row, field    int
}

type mixStage struct {
	index, kind int
	name        string
}

func (p panel) mixStages() []mixStage {
	var stages []mixStage
	blocks := p.switchBlocks()
	amp, pedals := library.PedalTargets(blocks)
	hasPost := amp >= 0 && len(pedals) > 0 && pedals[len(pedals)-1] > amp
	for i, b := range blocks {
		if k := switchKind(b); k >= 0 {
			name := switchNames[k]
			if k == pedalSwitch && hasPost && i <= pedals[len(pedals)-1] {
				name = pedalSide(i, amp)
			}
			if p.rig != nil || len(p.demoPedals) > 1 || hasPost {
				name = fmt.Sprintf("%d %s · %s", i+1, name, cleanLabel(b.ID))
			}
			if p.stageMix.chain {
				label := cleanLabel(filepath.Base(b.File))
				if p.demoTick != nil {
					label = b.ID
				}
				name = fmt.Sprintf("%d %s", i+1, label)
			}
			stages = append(stages, mixStage{i, k, name})
		}
	}
	return stages
}

func (p *panel) stageMixKey(key string, repeat bool) bool {
	f := &p.stageMix
	if key == "x" && p.page == 0 && !p.controls.Bypassed() && p.canNavigate() && len(p.mixStages()) > 0 {
		if !repeat {
			p.knob = 0
			*f = stageMixFocus{active: !f.active}
		}
		return true
	}
	if !f.active {
		return false
	}
	switch key {
	case "esc", "enter":
		if !repeat {
			*f = stageMixFocus{}
		}
		return true
	case "1", "2", "3", "4", "5", "P", "R", "shift+p", "shift+r":
		if !repeat {
			*f = stageMixFocus{}
		}
		return false
	case "tab", "shift+tab":
		step := 1
		if key == "shift+tab" {
			step = -1
		}
		f.field = (f.field + step + 3) % 3
	case "up", "down":
		step := 1
		if key == "up" {
			step = -1
		}
		n := len(p.mixStages())
		f.row = (f.row + step + n) % n
	case "left", "right", "0":
		if key == "0" && repeat {
			return true
		}
		i := p.mixStages()[f.row].index
		if key == "0" && f.field != 2 {
			b := p.stageSettings().Blocks[i]
			db := b.InDB
			if f.field == 1 {
				db = b.OutDB
			}
			if !p.confirmGainReset(fmt.Sprintf("%d %s", i+1, stageFields[f.field]), db) {
				return true
			}
		}
		defer p.remember(p.ampState())
		if p.demoTick != nil {
			adjustStage(&p.demoStages[i], f.field, key)
		} else {
			v := p.controls.Settings()
			adjustStage(&v.Blocks[i], f.field, key)
			if err := p.controls.UpdateEffects(v); err != nil {
				p.failureNotice(effectNotice(err, "Stage unchanged"))
			}
		}
	default:
		return false
	}
	return true
}

func adjustStage(b *dsp.BlockEdit, field int, key string) {
	step := 1
	if key == "left" {
		step = -1
	}
	if field == 2 {
		percent := int(math.Round(float64(b.Mix)*100)) + step
		if key == "0" {
			percent = 100
		}
		b.Mix = float32(max(0, min(100, percent))) / 100
		return
	}
	gain := &b.InDB
	if field == 1 {
		gain = &b.OutDB
	}
	if key == "0" {
		*gain = 0
	} else {
		*gain = max(dsp.MinGainDB, min(dsp.MaxGainDB, *gain+step))
	}
}

// Scroll by stage while keeping the field visible even at 38×10.
func (p panel) stageMixLines(w, room int) []string {
	stages := p.mixStages()
	if room < 1 || len(stages) == 0 {
		return nil
	}
	f := p.stageMix
	fieldWidth := min(14, (w-12)/3)
	separator := ""
	if w >= 54 {
		separator = rail
		// Keep the stage label wide enough for the selection and ON/OFF.
		fieldWidth = min(fieldWidth, (w-15)/3)
	}
	labelWidth := w - 3*(fieldWidth+ansi.StringWidth(separator))
	label := func(style lipgloss.Style, s string) string {
		return style.Width(labelWidth).Render(ansi.Truncate(s, labelWidth, "…"))
	}
	cell := steel.Width(fieldWidth).Align(lipgloss.Center)
	var lines []string

	compact := room == 1
	if !compact {
		title := " STAGE"
		if f.active {
			title = " MIX"
			if f.chain {
				title = " CHAIN"
			}
		}
		header := label(steel, title)
		for j, s := range stageFields {
			style := cell.Foreground(brass).Bold(true)
			if f.active && j == f.field {
				style = focus.Width(fieldWidth).Align(lipgloss.Center)
				s = "› " + s
			}
			header += separator + style.Render(s)
		}
		lines = append(lines, header)
		room--
	}
	top := max(0, f.row-room+1)
	edit := p.stageSettings()
	for i := top; i < min(len(stages), top+room); i++ {
		stage := stages[i]
		b := edit.Blocks[stage.index]

		values := []string{fmt.Sprintf("%+d dB", b.InDB), fmt.Sprintf("%+d dB", b.OutDB), fmt.Sprintf("%.0f%%", 100*b.Mix)}
		if f.active && f.row == i && f.field == 2 && math.Abs(float64(b.Mix)*100-math.Round(float64(b.Mix)*100)) > .001 {
			values[2] = fmt.Sprintf("%.1f%%", b.Mix*100)
		}
		if compact && f.active {
			mode := "MIX ←→"
			if f.chain {
				mode = "CHAIN ↑↓"
			}
			return []string{focus.Render(fmt.Sprintf("› %s %d %s %s [%s]", mode, stage.index+1, on(!b.Bypass), stageFields[f.field], values[f.field]))}
		}
		if f.chain || b.Bypass {
			stage.name = fmt.Sprintf("%-3s %s", on(!b.Bypass), stage.name)
		}
		marker, rowStyle := "  ", steel
		if f.active && f.row == i {
			marker, rowStyle = "› ", focus
		}
		if compact {
			marker += stageFields[f.field] + " "
		}
		line := label(rowStyle, marker+stage.name)
		for j, s := range values {
			style := cell
			if b.Bypass {
				style = style.Foreground(lipgloss.Color("#aeb7c3"))
			}
			if j == 2 && fieldWidth >= 13 && len(s)+9 <= fieldWidth {
				n := int(math.Round(float64(b.Mix) * 6))
				s = strings.Repeat("━", n) + strings.Repeat("─", 6-n) + fmt.Sprintf(" %4s", s)
			}
			if f.active && f.row == i && f.field == j {
				style = style.Background(mint).Foreground(lipgloss.Color("#151a24")).Bold(true)
				s = "[" + s + "]"
			}
			line += separator + style.Render(s)
		}
		lines = append(lines, line)
	}
	return lines
}
