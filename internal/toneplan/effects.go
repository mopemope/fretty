package toneplan

import (
	"context"
	"encoding/json/v2"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// Effects is a complete, comparable snapshot. Only enabled groups are
// accepted. The room is a confirmed serial IR after the amp and any cab.
type Effects struct {
	dsp.FX
	Room RoomIR `json:"room,omitzero"`
}

// Only the empty replacement object clears FX. Reject a named but empty
// group instead of treating it as a request to discard the previous sound.
func (f *Effects) UnmarshalJSON(data []byte) error {
	type wire Effects
	var v wire
	if err := json.Unmarshal(data, &v, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	var groups map[string]map[string]any
	if err := json.Unmarshal(data, &groups); err != nil {
		return err
	}
	if (groups["delay"] != nil && (!v.Delay.Enabled || groups["delay"]["sync"] == "")) ||
		(groups["compressor"] != nil && (!v.Compressor.Enabled || groups["compressor"]["threshold_db"] == nil)) ||
		(groups["chorus"] != nil && (!v.Chorus.Enabled || groups["chorus"]["depth_percent"] == nil)) ||
		(groups["room"] != nil && v.Room.Role == "") {
		return Invalid
	}
	*f = Effects(v)
	return nil
}

type RoomIR struct {
	ID   string  `json:"id,omitempty"`
	SHA  string  `json:"sha256,omitempty"`
	Role string  `json:"role"`
	Mix  float32 `json:"mix"`
}

func (s PlanSpec) effects() Effects {
	if s.FX == nil {
		return Effects{}
	}
	return *s.FX
}

func (s PlanSpec) validEffects() bool {
	if s.Version != 4 {
		return s.FX == nil
	}
	f := s.effects()
	if f == (Effects{}) || f.FX.Validate() != nil || s.Style != "" || s.Variant != "" {
		return false
	}
	if c := f.Compressor; c != (dsp.Compressor{}) && !c.Enabled {
		return false
	}
	if h := f.Chorus; h != (dsp.Chorus{}) && (!h.Enabled || h.Mix == 0) {
		return false
	}
	if d := f.Delay; d != (dsp.Delay{}) && (!d.Enabled || d.Mix == 0) {
		return false
	}
	r := f.Room
	return r == (RoomIR{}) || (r.Role == "room" || r.Role == "reverb") && digestPattern.MatchString(r.ID) && digestPattern.MatchString(r.SHA) && r.Mix > 0 && r.Mix <= 1 &&
		(s.Cab == nil || s.Cab.SHA != r.SHA)
}

// Flatten edits for comparison and matching without losing effects.
func (v ToneSettings) snapshot(p PlanSpec) PlanSpec {
	s := PlanSpec{Version: 3, Amp: p.Amp, Cab: p.Cab, Gain: v.Gain, Bass: v.Bass, Middle: v.Middle, Treble: v.Treble, GateDB: v.Gate}
	if v.FX != (Effects{}) {
		s.Version, s.FX = 4, new(v.FX)
	}
	return s
}

// Compare complete replacements against a snapshot of the original. Only
// the FX vary. Empty replacement removes all effects, including a room IR.
type fxRequest struct {
	pick
	Variants []Effects `json:"variants"`
}

func (q fxRequest) plans(ctx context.Context, c *library.Catalog) Result {
	var queue proposalSnapshot
	base, err := queue.selectPlan(q.pick)
	if err != nil {
		return Failure(err)
	}
	if _, err := base.annotated(); err != nil {
		return Failure(err)
	}
	v, err := base.controls()
	if err != nil {
		return Failure(err)
	}
	specs := []PlanSpec{v.snapshot(base)}
	seen := map[Effects]bool{v.FX: true}
	for _, f := range q.Variants {
		if seen[f] {
			return InvalidRequest("fx")
		}
		seen[f] = true
		v.FX = f
		specs = append(specs, v.snapshot(base))
	}
	r, _ := (&Resolver{Catalog: c}).resolvePlans(ctx, specs)
	return r
}
