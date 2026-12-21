package dsp

import "fmt"

func (b Block) IsCabIR() bool {
	return b.Kind == "ir" && (b.Role == "cab" || b.Role == "" || b.Role == "unknown")
}

// CabinetLabel follows the two signal paths independently. Never infer
// the presence of a cabinet in a NAM from the file name.
func (r Rig) CabinetLabel(e Edit) string {
	path := func(side string) string {
		count := 0
		label := ""
		unknown := false
		for i, b := range r.Blocks {
			if b.Branch != "" && b.Branch != "post" && b.Branch != side {
				continue
			}
			v := e.Blocks[i]
			if v.Bypass || v.Mix == 0 {
				continue
			}
			switch {
			case b.IsCabIR():
				label = fmt.Sprintf("Cab IR %.0f%%", 100*v.Mix)
			case b.Kind == "nam" && (b.Role == "amp_cab" || b.Role == "cab"):
				label = "Cab in NAM"
			case b.Kind == "nam" && (b.Role == "" || b.Role == "unknown"):
				unknown = true
				continue
			default:
				continue
			}
			count++
			if v.Mix < 1 {
				label += " mixed"
			}
		}
		switch {
		case count > 1:
			return "Double Cab"
		case unknown && count == 0:
			return "NAM cab unknown"
		case unknown:
			return label + " + NAM cab?"
		case count == 0:
			return "No active Cab"
		default:
			return label
		}
	}
	left, right := path("left"), path("right")
	if r.Mixer != nil {
		m := r.Mixer
		if l, r := m.gains(m.Right, m.Left.Solo); l == 0 && r == 0 {
			right = "muted"
		}
		if l, r := m.gains(m.Left, m.Right.Solo); l == 0 && r == 0 {
			left = "muted"
		}
	}
	if left == right {
		return left
	}
	return "L " + left + " / R " + right
}
