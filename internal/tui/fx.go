package tui

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/mopemope/fretty/internal/dsp"
)

// Keep F1 destinations and the four Rig editor pages stable.
const (
	delayPage = menuLibrary + 1 + iota
	compressorPage
	chorusPage
	drivePage
	tremoloPage
)

var fxNames = [...]string{"Digital Delay", "Compressor", "Chorus", "Drive", "Tremolo"}

func (e editor) pageName() string {
	if e.page >= delayPage {
		return fxNames[e.page-delayPage]
	}
	return pageNames[e.page]
}

func (p panel) canEditFX() bool {
	return p.hasFXSource() && p.canNavigate()
}

func (p panel) hasFXSource() bool {
	if p.demoTick != nil {
		return !p.demoNoAmp || len(p.demoPedals) > 0 || p.demoCab != ""
	}
	return p.hasEffects
}

func (p *panel) nextFX(step int) {
	page := delayPage
	if p.page >= delayPage {
		page += (p.page - delayPage + len(fxNames) + step) % len(fxNames)
	}
	p.knob = 0
	p.goPage(page)
}

// Initialize only the group being edited. Listing fields must leave absent
// groups absent, including on a left arrow against an already disabled switch.
func (e editor) fxParameter(f *dsp.FX, d int) string {
	v := f.WithDefaults()
	before := v
	defer func() {
		if v.Delay != before.Delay {
			f.Delay = v.Delay
		}
		if v.Tremolo != before.Tremolo {
			f.Tremolo = v.Tremolo
		}
		if v.Drive != before.Drive {
			f.Drive = v.Drive
		}
		if v.Chorus != before.Chorus {
			f.Chorus = v.Chorus
		}
		if v.Compressor != before.Compressor {
			f.Compressor = v.Compressor
		}
	}()
	toggle := func(name string, b *bool) string {
		if d != 0 {
			*b = d > 0
		}
		return name + "  " + on(*b)
	}
	adjust := func(name string, n *int, step int, unit string) string {
		*n += d * step
		return fmt.Sprintf("%s  %d%s", name, *n, unit)
	}
	percent := func(name string, x *float32) string {
		if d != 0 {
			*x = float32(math.Round(float64(*x)*100)+float64(d)) / 100
		}
		return fmt.Sprintf("%s  %.1f%%", name, *x*100)
	}
	switch e.page {
	case delayPage:
		a := &v.Delay
		switch e.field {
		case 0:
			return toggle("Delay", &a.Enabled)
		case 1:
			sync := []string{"", "1/16", "1/8", "1/8.", "1/4"}
			i := slices.Index(sync, a.Sync)
			a.Sync = sync[(i+len(sync)+d)%len(sync)]
			if a.Sync == "" {
				return "Sync  OFF"
			}
			return "Sync  " + a.Sync
		case 2:
			if a.Sync != "" || a.TimeMS == 1 && d < 0 {
				return fmt.Sprintf("Time  %d ms", a.TimeMS)
			}
			return adjust("Time", &a.TimeMS, 1, " ms")
		case 3:
			return percent("Feedback", &a.Feedback)
		case 4:
			return percent("Mix", &a.Mix)
		case 5:
			return adjust("Damping", &a.Damping, 1, "%")
		case 6:
			return toggle("Quick switch", &a.QuickSwitch)
		case 7:
			return toggle("Keep Dry", &a.KeepDry)
		case 8:
			return toggle("Trails", &a.Trails)
		default:
			if d != 0 {
				a.Pre = d < 0
			}
			if a.Pre {
				return "Position  PRE"
			}
			return "Position  POST"
		}
	case tremoloPage:
		a := &v.Tremolo
		switch e.field {
		case 0:
			return toggle("Tremolo", &a.Enabled)
		case 1:
			if d != 0 {
				a.Rate = max(.1, min(15, (math.Round(a.Rate*10)+float64(d))/10))
			}
			return fmt.Sprintf("Rate  %.2f Hz", a.Rate)
		case 2:
			return adjust("Depth", &a.Depth, 1, "%")
		default:
			return adjust("Shape", &a.Shape, 1, "%")
		}
	case drivePage:
		a := &v.Drive
		switch e.field {
		case 0:
			return toggle("Drive", &a.Enabled)
		case 1:
			return adjust("Gain", &a.GainDB, 1, " dB")
		case 2:
			a.ToneHz = max(500, min(16000, a.ToneHz+d*100))
			return fmt.Sprintf("Tone  %d Hz", a.ToneHz)
		case 3:
			return adjust("Level", &a.LevelDB, 1, " dB")
		case 5:
			if d > 0 {
				a.TightHz = min(180, max(60, a.TightHz+d*10))
			} else if d < 0 {
				a.TightHz += d * 10
				if a.TightHz < 60 {
					a.TightHz = 0
				}
			}
			if a.TightHz == 0 {
				return "Tight  OFF"
			}
			return fmt.Sprintf("Tight  %d Hz", a.TightHz)
		default:
			return adjust("Mix", &a.Mix, 1, "%")
		}
	case compressorPage:
		c := &v.Compressor
		switch e.field {
		case 0:
			return toggle("Compressor", &c.Enabled)
		case 1:
			return adjust("Threshold", &c.Threshold, 1, " dB")
		case 2:
			return adjust("Ratio", &c.Ratio, 1, ":1")
		case 3:
			return adjust("Attack", &c.Attack, 1, " ms")
		case 4:
			return adjust("Release", &c.Release, 10, " ms")
		case 5:
			return toggle("Smooth", &c.Smooth)
		default:
			return adjust("Makeup", &c.Makeup, 1, " dB")
		}
	default:
		h := &v.Chorus
		switch e.field {
		case 0:
			return toggle("Chorus", &h.Enabled)
		case 1:
			if d != 0 {
				h.Rate = max(.1, (math.Round(h.Rate*10)+float64(d))/10)
			}
			if math.Abs(h.Rate*10-math.Round(h.Rate*10)) > .001 {
				return fmt.Sprintf("Rate  %.2f Hz", h.Rate)
			}
			return fmt.Sprintf("Rate  %.1f Hz", h.Rate)
		case 2:
			return adjust("Depth", &h.Depth, 1, "%")
		case 3:
			return percent("Mix", &h.Mix)
		default:
			return adjust("Width", &h.Width, 1, "%")
		}
	}
}

func (d *saveChanges) fx(a, b dsp.FX) {
	for i, name := range fxNames {
		d.fxPage(editor{page: delayPage + i}, name, a, b)
	}
}

// A preset compares just one page, so omit the effect prefix. Compare
// stored milliseconds even when Sync overrides the audible delay time.
func (d *saveChanges) fxPage(e editor, name string, a, b dsp.FX) {
	a, b = a.WithDefaults(), b.WithDefaults()
	// At 38×10 both comparison views have room for six changes.
	// Combine switches only when a longer list would clip.
	compact := false
	if e.page == delayPage && name == "" {
		x, y := a.Delay, b.Delay
		changes := 0
		for _, changed := range []bool{x.Enabled != y.Enabled, x.Sync != y.Sync, x.TimeMS != y.TimeMS, x.Feedback != y.Feedback, x.Mix != y.Mix, x.Pre != y.Pre, x.KeepDry != y.KeepDry, x.Trails != y.Trails, x.Damping != y.Damping, x.QuickSwitch != y.QuickSwitch} {
			if changed {
				changes++
			}
		}
		compact = changes > 6
	} else if e.page == compressorPage && name == "" {
		x, y := a.Compressor, b.Compressor
		compact = x.Enabled != y.Enabled && x.Smooth != y.Smooth &&
			x.Threshold != y.Threshold && x.Ratio != y.Ratio && x.Attack != y.Attack &&
			x.Release != y.Release && x.Makeup != y.Makeup
	}
	var switches []string
	for field := range e.fieldCount() {
		e.field = field
		label, x, _ := strings.Cut(e.fxParameter(&a, 0), "  ")
		_, y, _ := strings.Cut(e.fxParameter(&b, 0), "  ")
		if field != 0 && name != "" {
			label = name + " " + label
		} else if e.syncedTime(a) || e.syncedTime(b) {
			label = "Manual time"
		}
		switch {
		case compact && e.page == delayPage && field == 5:
		// Share the final line with Position below.
		case compact && e.page == delayPage && field == 9 && a.Delay.Damping != b.Delay.Damping:
			line := fmt.Sprintf("Damping %d→%d%%", a.Delay.Damping, b.Delay.Damping)
			if x != y {
				line += "  Position " + x + "→" + y
			}
			*d = append(*d, line)
		case compact && (field == 0 || e.page == compressorPage && field == 5 || e.page == delayPage && field >= 6 && field <= 8):
			if x != y {
				change := "0→1"
				if y == "OFF" {
					change = "1→0"
				}
				if e.page == delayPage && a.Delay.QuickSwitch != b.Delay.QuickSwitch {
					label = map[int]string{0: "Dly", 6: "Fast", 7: "Dry", 8: "Tail"}[field]
				}
				switches = append(switches, label+" "+change)
			}
			if field == 8 || e.page == compressorPage && field == 5 {
				sep := "  "
				if len(switches) == 4 {
					sep = " "
				}
				if len(switches) > 0 {
					*d = append(*d, strings.Join(switches, sep))
				}
			}
		case e.page == delayPage && field == 3:
			d.addFXValue(label, float64(a.Delay.Feedback)*100, float64(b.Delay.Feedback)*100, "%", 1)
		case e.page == delayPage && field == 4:
			d.addFXValue(label, float64(a.Delay.Mix)*100, float64(b.Delay.Mix)*100, "%", 1)
		case e.page == tremoloPage && field == 1:
			d.addFXValue(label, a.Tremolo.Rate, b.Tremolo.Rate, " Hz", 2)
		case e.page == chorusPage && field == 1:
			d.addFXValue(label, a.Chorus.Rate, b.Chorus.Rate, " Hz", 2)
		case e.page == chorusPage && field == 3:
			d.addFXValue(label, float64(a.Chorus.Mix)*100, float64(b.Chorus.Mix)*100, "%", 1)
		default:
			d.add(label, x, y)
		}
	}
}

// Exact entry and imported Rigs can differ below the knob's display precision.
// Keep both values on one line even in the 38-column view.
func (d *saveChanges) addFXValue(label string, a, b float64, unit string, digits int) {
	if a == b {
		return
	}
	for ; digits <= 4; digits++ {
		x, y := fmt.Sprintf("%.*f", digits, a), fmt.Sprintf("%.*f", digits, b)
		if x != y {
			d.add(label, x+unit, y+unit)
			return
		}
	}
	*d = append(*d, fmt.Sprintf("%-11s  Δ %+.3g%s", label, b-a, unit))
}
