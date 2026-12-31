package toneplan

import (
	"crypto/rand"
	"errors"
	"os"
	"reflect"
	"regexp"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/privatedata"
)

const EditIDPattern = "^[A-Z2-7]{12}$"

var editID = regexp.MustCompile(EditIDPattern)

type sharedEdit struct {
	ID    string
	Until int64
	Plan  PlanSpec
}

func editRoot(create bool) (*os.Root, error) {
	path, err := privatedata.Path("feedback")
	if err != nil {
		return nil, err
	}
	return privatedata.Open(path, create)
}

// ShareEdit snapshots the loaded AI sound, never the highlighted row. Allow
// only edits that can be reproduced by a custom plan on the same assets.
func ShareEdit(base PlanSpec, original, current dsp.Edit) (string, error) {
	if current.Gate.Enabled && current.Gate.Threshold == 0 {
		return "", errors.New("0 dB Gate cannot be shared")
	}
	fx := base.effects()
	fx.FX = dsp.FX{}
	if current.FX.Drive.Enabled {
		fx.Drive = current.FX.Drive
	}
	if current.FX.Tremolo.Enabled {
		fx.Tremolo = current.FX.Tremolo
	}
	if current.FX.Delay.Enabled {
		fx.Delay = current.FX.Delay
	}
	if current.FX.Compressor.Enabled {
		fx.Compressor = current.FX.Compressor
	}
	if current.FX.Chorus.Enabled {
		fx.Chorus = current.FX.Chorus
	}
	original.FX = current.FX
	original.Master.Bass, original.Master.Middle, original.Master.Treble = current.Master.Bass, current.Master.Middle, current.Master.Treble
	original.Gate.Enabled, original.Gate.Threshold = current.Gate.Enabled, current.Gate.Threshold
	if fx.Room != (RoomIR{}) {
		i := 1
		if base.Cab != nil {
			i++
		}
		fx.Room.Mix = current.Blocks[i].Mix
		original.Blocks[i].Mix = fx.Room.Mix
	}
	amp := current.Blocks[0]
	// Keep IN independent so GAIN cannot change Auto NAM eligibility.
	// The inactive A/B slot has no effect on this sound.
	original.Blocks[0].InDB, original.Blocks[0].AmpGain = amp.InDB, amp.AmpGain
	original.Blocks[0].AmpTone = amp.AmpTone
	if current != original {
		return "", errors.New("Unsupported stage, EQ, pitch or Gate edit")
	}
	controls := AmpControls{GainDB: amp.AmpGain.DB, LevelTrim: amp.AmpGain.Compensate, Presence: amp.AmpTone.Presence, Resonance: amp.AmpTone.Resonance}
	plan := toneSettings(current.Master, amp.InDB, current.Gate, fx, controls).snapshot(base)
	if _, err := plan.annotated(); err != nil {
		return "", errors.New("Gain or FX outside plan range")
	}
	root, err := editRoot(true)
	if err == nil {
		defer root.Close()
		v := sharedEdit{rand.Text()[:12], time.Now().Add(30 * time.Minute).Unix(), plan}
		if writeSelection(root, v) == nil {
			return v.ID, nil
		}
	}
	return "", errors.New("Cannot store private edit")
}

func ClearEdit() error {
	root, err := editRoot(false)
	if err == nil {
		defer root.Close()
		err = root.Remove(selectedFile)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func selectedEdit(id string) (sharedEdit, bool) {
	root, err := editRoot(false)
	if err != nil {
		return sharedEdit{}, false
	}
	defer root.Close()
	var v sharedEdit
	if _, err := readSelection(root, &v); err != nil || v.ID != id || !editID.MatchString(id) {
		return sharedEdit{}, false
	}
	left := v.Until - time.Now().Unix()
	return v, left > 0 && left <= 1800
}

func editUnavailable() Result {
	return Result{Version: 1, Code: "edit_unavailable", Hints: []string{"Ask the player to share the loaded AI sound again and provide its new edit_id. Never substitute a staged slot."}}
}

// CheckEdit rechecks the selected snapshot at delivery, including after
// queued MCP traffic. Do not return results from a replaced selection.
func (r Result) CheckEdit() Result {
	if r.edit != nil {
		if v, ok := selectedEdit(r.edit.ID); !ok || !reflect.DeepEqual(v, *r.edit) {
			return editUnavailable()
		}
	}
	return r
}
