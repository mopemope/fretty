package toneplan

import (
	"strings"

	"github.com/mopemope/fretty/internal/dsp"
)

// A preview only describes the groups to change. A room mix cannot
// become a plan until the player supplies a confirmed local reference.
type FXSuggestion struct {
	Reason   string   `json:"reason"`
	RoomRole string   `json:"room_role,omitempty"`
	Subtle   FXChange `json:"subtle"`
	Stronger FXChange `json:"stronger"`
}

type FXChange struct {
	dsp.FX
	RoomMix float32 `json:"room_mix,omitzero"`
}

const fxLabels = "Use drive, tremolo, delay, chorus, compressor and at most one of room or reverb. For other effects discuss manual settings."

// Only structured traits and exact effect labels drive the presets.
// The host interprets names and sections. No equipment attribution here.
func (t Target) suggestFX() (*FXSuggestion, string) {
	var delay, chorus, comp, drive, tremolo bool
	s := new(FXSuggestion)
	if len(t.Effects) == 0 {
		switch {
		case t.Dynamics == "compressed":
			comp = true
			s.Reason = "Try compression to reduce the difference between soft and hard picking."
		case t.Sustain == "long":
			delay = true
			s.Reason = "Try quiet repeats to extend the tail while keeping the initial note clear."
		case t.Style == "funk" && t.Dynamics != "responsive":
			comp = true
			s.Reason = "Try gentle compression to even out rhythmic picking."
		case t.Style == "bright" || t.Style == "clean":
			chorus = true
			s.Reason = "Try light stereo modulation for clean or bright parts."
		case t.Style == "blues" || t.Style == "crunch" || t.Style == "rock":
			delay = true
			s.Reason = "Try a repeat for depth between notes."
		default:
			return nil, "Keep the base unchanged. Specify effects to compare FX settings."
		}
	}
	for _, label := range t.Effects {
		switch strings.ToLower(label) {
		case "drive", "overdrive", "ドライブ", "オーバードライブ":
			drive = true
		case "tremolo", "トレモロ":
			tremolo = true
		case "delay", "echo", "ディレイ", "エコー":
			delay = true
		case "chorus", "コーラス":
			chorus = true
		case "compressor", "compression", "comp", "コンプレッサー", "コンプ":
			comp = true
		case "room", "ルーム", "reverb", "リバーブ":
			role := "room"
			if strings.EqualFold(label, "reverb") || label == "リバーブ" {
				role = "reverb"
			}
			if s.RoomRole != "" && s.RoomRole != role {
				return nil, fxLabels
			}
			s.RoomRole = role
		case "dry", "none", "ドライ", "なし":
			if len(t.Effects) == 1 {
				return nil, "No FX suggested. To clear existing effects use a manual empty replacement."
			}
			return nil, fxLabels
		default:
			return nil, fxLabels
		}
	}
	a, b := &s.Subtle, &s.Stronger
	if drive {
		// Offset gain on the wet path. Different captures still need metering.
		d := dsp.Drive{Enabled: true, GainDB: 6, LevelDB: -6, ToneHz: 5500, Mix: 45}
		if t.Treble == "smooth" {
			d.ToneHz = 3800
		}
		if t.Bass == "tight" {
			d.TightHz = 100
		}
		a.Drive, b.Drive = d, d
		b.Drive.GainDB, b.Drive.LevelDB, b.Drive.Mix = 12, -12, 70
		s.Reason += " Compare light and stronger soft clipping before the amp. Check the level separately."
	}
	if tremolo {
		a.Tremolo = dsp.Tremolo{Enabled: true, Rate: 4, Depth: 15}
		b.Tremolo = dsp.Tremolo{Enabled: true, Rate: 4, Depth: 35, Shape: 20}
		s.Reason += " A deeper shared envelope makes both channels pulse more strongly."
	}
	if comp {
		c := dsp.Compressor{Enabled: true, Threshold: -22, Ratio: 2, Attack: 12, Release: 130, Smooth: true}
		switch t.Attack {
		case "sharp":
			c.Attack = 28
		case "soft":
			c.Attack = 4
		}
		if t.Sustain == "long" {
			c.Release = 210
		}
		if t.Attack == "sharp" {
			s.Reason += " A slower compressor attack leaves the pick transient clearer."
		} else {
			s.Reason += " Lowering the threshold and raising the ratio evens out peaks."
		}
		a.Compressor, b.Compressor = c, c
		b.Compressor.Threshold, b.Compressor.Ratio = -28, 4
		if t.Dynamics == "responsive" {
			b.Compressor.Threshold, b.Compressor.Ratio = -24, 3
		}
	}
	if chorus {
		h := dsp.Chorus{Enabled: true, Rate: .8, Depth: 20, Width: 55, Mix: .10}
		if t.Treble == "smooth" {
			h.Rate = .5
		}
		s.Reason += " More chorus depth and width make the stereo movement more pronounced."
		a.Chorus, b.Chorus = h, h
		b.Chorus.Depth, b.Chorus.Width, b.Chorus.Mix = 35, 75, .19
	}
	if delay {
		d := dsp.Delay{Enabled: true, TimeMS: 285, Mix: .10, Feedback: .16, KeepDry: true}
		strongMix, strongFeedback := float32(.17), float32(.24)
		switch {
		case t.Sustain == "long":
			d.TimeMS, d.Feedback, strongFeedback = 380, .22, .30
		case t.Sustain == "short" || (t.Sustain == "" && (t.Style == "blues" || t.Style == "crunch" || t.Style == "rock")):
			d.TimeMS, d.Feedback, strongFeedback = 95, .06, .14
		}
		if t.Gain == "high" {
			d.Mix, strongMix = .08, .15
		}
		s.Reason += " More feedback extends the repeats while the dry signal stays at its original level."
		a.Delay, b.Delay = d, d
		b.Delay.Feedback, b.Delay.Mix = strongFeedback, strongMix
	}
	if s.RoomRole != "" {
		s.Reason += " A low IR mix keeps the direct sound up front."
		a.RoomMix, b.RoomMix = .06, .12
		if s.RoomRole == "reverb" {
			a.RoomMix, b.RoomMix = .09, .17
		}
	}
	s.Reason = strings.TrimSpace(s.Reason)
	return s, ""
}

func (x FXChange) apply(base Effects, room *Ref) Effects {
	if x.Drive.Enabled {
		base.Drive = x.Drive
	}
	if x.Tremolo.Enabled {
		base.Tremolo = x.Tremolo
	}
	if x.Compressor.Enabled {
		base.Compressor = x.Compressor
	}
	if x.Chorus.Enabled {
		base.Chorus = x.Chorus
	}
	if x.Delay.Enabled {
		base.Delay = x.Delay
	}
	if room != nil {
		base.Room = RoomIR{ID: room.ID, SHA: room.SHA, Role: room.Role, Mix: x.RoomMix}
	}
	return base
}
