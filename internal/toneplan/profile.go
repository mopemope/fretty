package toneplan

import (
	"math"

	"github.com/mopemope/fretty/internal/library"
)

// BlindVote describes A relative to B in the final, randomized order.
// The two stereo loops already contain the fades and listening trims.
func BlindVote(tracks [2][2][]float32) library.ToneVote {
	var result library.ToneVote
	var levels, crest [2]float64
	var bands [2][3]float64
	for i, track := range tracks {
		var stat stereoStats
		var state [2]bandState
		var section sectionStats
		n := len(track[0])
		if n == 0 || len(track[1]) != n {
			return result
		}
		stat.add(track[0], track[1])
		m := stat.result()
		if m.Code != "ok" {
			return result
		}
		levels[i] = m.level()
		crest[i] = 20 * math.Log10(max(m.Left.Peak, m.Right.Peak)/levels[i])
		for j, x := range track[0] {
			section.add(x, track[1][j], n, &state)
		}
		if section.ac <= 0 {
			return result
		}
		bands[i] = section.bands
	}
	d := relativeEnergy(levels[0], levels[1], bands[0], bands[1], 2)
	for i, delta := range []*float64{d.Low, d.Mid, d.High, new(crest[0] - crest[1])} {
		if delta == nil {
			continue
		}
		if *delta >= .5 {
			result[i] = 1
		} else if *delta <= -.5 {
			result[i] = -1
		}
	}
	return result
}

// ProfileResult is available only from the dedicated CLI and opt-in MCP tool.
func ProfileResult(data []byte) Result {
	if Decode(data, &struct{}{}) != nil {
		return Failure(Invalid)
	}
	p, err := library.ReadToneProfile()
	if err != nil {
		return Result{Version: 1, Code: "profile_unavailable"}
	}
	r := Result{Version: 1, Code: "ok", Count: p.Count, Profile: &p}
	for i, pref := range []library.Preference{p.Low, p.Middle, p.High} {
		field := []string{"bass_db", "middle_db", "treble_db"}[i]
		switch pref.Trend {
		case "higher":
			r.Hints = append(r.Hints, "Try "+field+" +1 dB on its own.")
		case "lower":
			r.Hints = append(r.Hints, "Try "+field+" -1 dB on its own.")
		}
	}
	switch p.Crest.Trend {
	case "higher":
		r.Hints = append(r.Hints, "Compare a more pronounced peak relative to RMS.")
	case "lower":
		r.Hints = append(r.Hints, "Compare a smaller peak relative to RMS.")
	}
	if len(r.Hints) == 0 {
		r.Hints = []string{"No clear trend yet. Save choices before reveal in --blind --match-loudness comparisons."}
	}
	return r
}
