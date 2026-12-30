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
	// The DSP accepts zero for gain, level and depth. Check presence
	// separately so missing fields cannot silently change a replacement.
	if (groups["drive"] != nil && (!v.Drive.Enabled || groups["drive"]["gain_db"] == nil || groups["drive"]["level_db"] == nil)) ||
		(groups["tremolo"] != nil && !v.Tremolo.Enabled) ||
		(groups["delay"] != nil && (!v.Delay.Enabled || groups["delay"]["sync"] == "")) ||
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
	if s.Version != 4 && (s.Version != 5 || s.FX == nil) {
		return s.FX == nil
	}
	f := s.effects()
	if f == (Effects{}) || f.FX.Validate() != nil || s.Style != "" || s.Variant != "" {
		return false
	}
	if d := f.Drive; d != (dsp.Drive{}) && (!d.Enabled || d.Mix == 0) {
		return false
	}
	if t := f.Tremolo; t != (dsp.Tremolo{}) && (!t.Enabled || t.Depth == 0) {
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
	if v.Controls != (AmpControls{}) {
		s.Version, s.Controls = 5, new(v.Controls)
	}
	return s
}

// Explicit variants replace all FX. A target changes only the suggested
// groups. Both modes compare against a snapshot of the original.
type fxRequest struct {
	Locked Locks `json:"locked,omitempty"`
	pick
	Variants []Effects `json:"variants"`
	Target   *Target   `json:"target"`
	Room     *Ref      `json:"room"`
}

func (q fxRequest) valid() bool {
	if !q.pick.valid() {
		return false
	}
	if q.Target == nil {
		return q.Room == nil && len(q.Variants) >= 1 && len(q.Variants) <= 2
	}
	if q.Variants != nil || !q.Target.valid() {
		return false
	}
	if r := q.Room; r != nil {
		return digestPattern.MatchString(r.ID) && digestPattern.MatchString(r.SHA) && (r.Role == "room" || r.Role == "reverb")
	}
	return true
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
	blocked := ""
	if q.Target != nil {
		t := *q.Target
		t.defaults()
		s, hint := t.suggestFX()
		if s == nil {
			return Result{Version: 1, Code: "no_fx_suggestion", Hints: []string{hint}}
		}
		if s.RoomRole != "" && q.Locked.conflict("room") != "" {
			room := v.FX.Room
			if q.Room != nil && *q.Room != (Ref{ID: room.ID, SHA: room.SHA, Role: room.Role}) {
				return lockedControl("room")
			}
			q.Room = nil
			blocked = "room"
		} else if s.RoomRole != "" && q.Room == nil {
			return Result{Version: 1, Code: "room_required", Hints: []string{"Confirm a local " + s.RoomRole + " IR and pass its id, sha256 and role as room."}}
		}
		if q.Room != nil && q.Room.Role != s.RoomRole {
			return InvalidRequest("fx")
		}
		q.Variants = []Effects{s.Subtle.apply(v.FX, q.Room), s.Stronger.apply(v.FX, q.Room)}
	}
	specs := []PlanSpec{v.snapshot(base)}
	seen := map[Effects]bool{v.FX: true}
	for _, f := range q.Variants {
		if name := q.Locked.preserve(specs[0].effects(), &f); name != "" {
			if q.Target == nil {
				return lockedControl(name)
			}
			blocked = name
		}
		if seen[f] {
			if q.Target != nil {
				continue
			}
			return InvalidRequest("fx")
		}
		seen[f] = true
		v.FX = f
		specs = append(specs, v.snapshot(base))
	}
	if len(specs) == 1 && blocked != "" {
		return lockedControl(blocked)
	}
	r, _ := (&Resolver{Catalog: c}).resolvePlans(ctx, specs)
	return r
}
