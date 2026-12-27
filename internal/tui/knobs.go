package tui

import (
	"fmt"
	"image/color"
	"math"
	"sync/atomic"

	"charm.land/lipgloss/v2"
	"github.com/mopemope/fretty/internal/dsp"
)

var knobLights = [...]color.Color{mint, brass, coral, violet}

var knobNames = [...]string{"GATE", "GAIN", "BASS", "MIDDLE", "TREBLE", "PRESENCE", "RESONANCE"}
var knobKeys = [...]string{"1", "2", "3", "4", "5", "P", "R"}

// GAIN and tone belong to the selected amp. Gate and master EQ share
// the four positions in knobSettings, independent of the shortcut keys.
func knobIndex(key int) int {
	if key > gainKnob {
		return key - 2
	}
	return key - 1
}

func (p panel) knobOrder() []int {
	if i, _ := p.gainStage(); i >= 0 {
		return []int{1, 2, 3, 4, 5, presenceKnob, resonanceKnob}
	}
	return []int{1, 3, 4, 5}
}

type knobSettings struct {
	enabled bool
	db      [4]int
}

func (p panel) hasKnobs() bool {
	return p.page == 0 && (p.demoTick != nil || p.hasEffects && !p.controls.Bypassed())
}

func (p panel) knobs() knobSettings {
	if p.demoTick != nil {
		return p.demoKnobs
	}
	v := p.controls.Settings()
	return knobSettings{v.Gate.Enabled, [4]int{v.Gate.Threshold, v.Master.Bass, v.Master.Middle, v.Master.Treble}}
}

func (p *panel) knobKey(key string, repeat bool) bool {
	if !p.hasKnobs() {
		return false
	}
	if ampKnob(key) != 0 || (p.knob == gainKnob || toneKnob(p.knob)) && (key == "left" || key == "right" || key == "0" || key == "enter") {
		return p.ampKnobKey(key, repeat)
	}
	switch key {
	case "1", "3", "4", "5":
		if !repeat {
			p.editNotice = ""
			p.knob = int(key[0] - '0')
		}
		return true
	case "up", "down", "tab", "shift+tab":
		p.knob = 0
		return false
	case "left", "right", "0", "enter":
		if p.knob == 0 {
			return false
		}
	default:
		return false
	}
	if repeat && (key == "0" || key == "enter") {
		return true
	}
	before := p.knobs()
	k := before
	i := knobIndex(p.knob)
	low, high, reset := -dsp.MaxEQGainDB, dsp.MaxEQGainDB, 0
	if i == 0 {
		low, high, reset = dsp.MinGateThresholdDB, 0, dsp.DefaultGate().Threshold
	}
	switch key {
	case "enter":
		if i != 0 {
			return true
		}
		k.enabled = !k.enabled
	case "0":
		k.db[i] = reset
	case "left":
		k.db[i] = max(low, k.db[i]-1)
	case "right":
		k.db[i] = min(high, k.db[i]+1)
	}
	if k == before {
		return true
	}
	defer p.remember(p.ampState())
	if p.demoTick != nil {
		p.demoKnobs = k
		return true
	}
	p.editNotice = ""
	v := p.controls.Settings()
	v.Gate.Enabled, v.Gate.Threshold = k.enabled, k.db[0]
	v.Master.Bass, v.Master.Middle, v.Master.Treble = k.db[1], k.db[2], k.db[3]
	if err := p.controls.UpdateEffects(v); err != nil {
		p.editNotice = "Knob unchanged"
	}
	return true
}

func (k knobSettings) value(i int) string {
	if i == 0 {
		if !k.enabled {
			return fmt.Sprintf("OFF %d dB", k.db[i])
		}
		return fmt.Sprintf("%d dB", k.db[i])
	}
	return fmt.Sprintf("%+d dB", k.db[i])
}

// Each braille cell supplies two by four dots. Draw a 270° scale and a
// rotating pointer in nine columns, keeping the exact dB value below it.
func dial(fraction float64) [3]string {
	var pixels [3][9]rune
	dots := [4][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}
	const sweep = 1.5 * math.Pi
	sin, cos := math.Sincos((fraction - .5) * sweep)
	for y := range 12 {
		for x := range 18 {
			dx, dy := (float64(x)-8.5)*.85, 5.5-float64(y)
			r := dx*dx + dy*dy
			// Cut a radial line out of the face.
			if r <= 22 && !(dx*sin+dy*cos > 0 && math.Abs(dx*cos-dy*sin) < .85) {
				pixels[y/4][x/2] |= dots[y%4][x%2]
			}
		}
	}
	for i := range 13 {
		a := (float64(i)/12 - .5) * sweep
		x := int(math.Round(8.5 + 7.5*math.Sin(a)))
		y := int(math.Round(5.5 - 5.5*math.Cos(a)))
		pixels[y/4][x/2] |= dots[y%4][x%2]
	}
	var lines [3]string
	for y, row := range pixels {
		for x := range row {
			row[x] += 0x2800
		}
		lines[y] = string(row[:])
	}
	return lines
}

// Panel values share one immutable rendering, bounded across resizes.
// Callers append the strings to their own slice before layout.
type knobCache = atomic.Pointer[knobRendering]

type knobRendering struct {
	settings        knobSettings
	gain            dsp.AmpGain
	tone            dsp.AmpTone
	stage           int
	multi           bool
	width, selected int
	full            bool
	rows            []string
}

const toneStripWidth = 73

func (p panel) knobStrip(w int, full bool) []string {
	k := p.knobs()
	stage, multi := p.gainStage()
	var gain dsp.AmpGain
	var tone dsp.AmpTone
	if stage >= 0 {
		b := p.stageSettings().Blocks[stage]
		gain, tone = b.AmpGain, b.AmpTone
	}
	if p.knobCache != nil {
		if c := p.knobCache.Load(); c != nil && c.settings == k && c.gain == gain && c.tone == tone && c.stage == stage && c.multi == multi && c.width == w && c.selected == p.knob && c.full == full {
			return c.rows
		}
	}
	rows := make([]string, 2)
	if full {
		rows = make([]string, 5)
	}
	order := p.knobOrder()
	// On a small strip keep the selected amp and both tone controls together.
	if stage >= 0 {
		if toneKnob(p.knob) && w < 98 {
			order = []int{gainKnob, presenceKnob, resonanceKnob}
		} else if w < toneStripWidth {
			order = order[:5]
		}
	}
	for col, key := range order {
		width := (col+1)*w/len(order) - col*w/len(order)
		if len(order) == len(knobNames) {
			// At minimum width, reserve room for the stage number, focus
			// marker and rails. Distribute spare columns across the strip.
			extra := w - toneStripWidth
			width = [...]int{10, 11, 10, 11, 11, 10, 10}[col] + (col+1)*extra/len(order) - col*extra/len(order)
		}
		if w >= 54 && col > 0 {
			width--
			edge := rail
			if p.knob == order[col-1] || p.knob == key {
				edge = focusRail
			}
			for j := range rows {
				rows[j] += edge
			}
		}
		cell := steel.Width(width).Align(lipgloss.Center)
		title := knobKeys[key-1] + " " + knobNames[key-1]
		var value string
		var light color.Color
		var position float64
		if key == gainKnob {
			value, light = fmt.Sprintf("%+d dB", gain.DB), blue
			position = float64(gain.DB+dsp.MaxAmpGainDB) / (2 * dsp.MaxAmpGainDB)
			if multi {
				title += fmt.Sprintf(" %d", stage+1)
			}
			if gain.Compensate {
				value += " ↕"
			}
		} else if toneKnob(key) {
			db := tone.Presence
			light = coral
			if key == resonanceKnob {
				db = tone.Resonance
				light = brass
			}
			suffix := ""
			if multi && p.knob == key {
				suffix = fmt.Sprintf(" %d", stage+1)
			}
			if len(title)+len(suffix)+2 > width {
				title = "P PRES"
				if key == resonanceKnob {
					title = "R RES"
				}
			}
			title += suffix
			position = float64(db+dsp.MaxAmpToneDB) / (2 * dsp.MaxAmpToneDB)
			value = fmt.Sprintf("%+d dB", db)
		} else {
			i := knobIndex(key)
			value, light = k.value(i), knobLights[i]
			position = float64(k.db[i]+15) / 30
			if i == 0 {
				position = float64(k.db[i]+100) / 100
				if !k.enabled {
					light = lipgloss.Color("#aeb7c3")
					if width < len(value) {
						value = fmt.Sprintf("OFF %d", k.db[i])
					}
				}
			}
		}
		labelCell := cell.Foreground(light).Bold(true)
		if p.knob == key {
			cell = focus.Width(width).Align(lipgloss.Center)
			labelCell = badgeStyle.Background(light).Width(width).Align(lipgloss.Center)
			title = "› " + title
		}
		rows[0] += labelCell.Render(title)
		if full {
			for y, s := range dial(position) {
				rows[y+1] += cell.Foreground(light).Render(s)
			}
		}
		rows[len(rows)-1] += cell.Render(value)
	}
	if p.knobCache != nil {
		p.knobCache.Store(&knobRendering{k, gain, tone, stage, multi, w, p.knob, full, rows})
	}
	return rows
}
