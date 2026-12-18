package library

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
)

func TestTonePackFoldersAndPinnedStageEdit(t *testing.T) {
	dir, p := fixture(t)
	for _, folder := range []string{"A", "B"} {
		path := filepath.Join(dir, folder)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "Mid.nam"), []byte(model), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "test.nam"), filepath.Join(dir, "A", "linked.nam")); err != nil {
		t.Fatal(err)
	}
	c, err := ScanWithDirs(dir, config.AssetDirs{ModelDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	entries := slices.Clone(c.Entries)
	packs := c.TonePacks("nam")
	if len(packs) != 3 || packs[1].Folder != "A" || packs[2].Folder != "B" || packs[1].Skipped != 1 ||
		len(packs[1].Entries) != 1 || packs[1].Entries[0].Hash != packs[2].Entries[0].Hash ||
		len(c.TonePacks("ir")) != 0 || !reflect.DeepEqual(entries, c.Entries) {
		t.Fatal(packs, c.Entries)
	}
	p.Rig.Blocks = append(p.Rig.Blocks, p.Rig.Blocks[0], p.Rig.Blocks[0])
	p.Rig.Blocks[1].ID, p.Rig.Blocks[2].ID = "middle", "last"
	p.Rig.Blocks[1].Role, p.Rig.Blocks[1].Size = "amp_head", "full"
	draft := Draft{Preset: p}
	edit := PackEdit{Entry: packs[1].Entries[0], StageID: "middle"}
	next, err := draft.PackCandidate(edit)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Rig.Blocks[0], p.Rig.Blocks[0]) || !reflect.DeepEqual(next.Rig.Blocks[2], p.Rig.Blocks[2]) {
		t.Fatal("changed the wrong stage")
	}
	stage := next.Rig.Blocks[1]
	if stage.ID != "middle" || stage.File != edit.Entry.Path || stage.Role != "" || stage.Size != "" {
		t.Fatal(stage)
	}
	edit.Add = true
	added, err := draft.PackCandidate(edit)
	if err != nil || len(added.Rig.Blocks) != 4 || !reflect.DeepEqual(p.Rig.Blocks, added.Rig.Blocks[:3]) {
		t.Fatal(added, err)
	}
	edit.Add = false
	if err := os.WriteFile(edit.Entry.Path, append([]byte(model), ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := draft.PackCandidate(edit); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatal(err)
	}
	if err := os.Remove(edit.Entry.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := draft.PackCandidate(edit); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatal(err)
	}
	if err := os.Symlink(p.Rig.Blocks[0].File, edit.Entry.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := draft.PackCandidate(edit); err == nil {
		t.Fatal("symbolic link accepted")
	}
	if draft.Preset.Rig != p.Rig || len(draft.undo) != 0 {
		t.Fatal("preparation changed the draft")
	}
}

func TestTonePackCorrectionUsesPlaybackLimits(t *testing.T) {
	dir, q := fixture(t)
	for i, tc := range []struct {
		meta, want string
		device     *float64
	}{
		{`"loudness":-20,"input_level_dbu":0,`, "", new(5.)},
		{"", "Missing input_level_dbu", new(5.)},
		{`"loudness":-18,"input_level_dbu":0,`, "--full-scale-dbu", nil},
		{`"loudness":-26,"input_level_dbu":0,`, "Correction boost exceeds +12 dB", new(5.)},
	} {
		q := Clone(q)
		q.Rig.FullScale = tc.device
		q.Rig.Blocks[0].Normalize, q.Rig.Blocks[0].Calibrate = true, true
		name := filepath.Join(dir, "candidate.nam")
		data := strings.Replace(model, `"metadata":{`, `"metadata":{`+tc.meta, 1)
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		e := Entry{Path: name, Kind: "nam"}
		if err := e.inspect(); err != nil {
			t.Fatal(err)
		}
		edit := PackEdit{Entry: e, StageID: "amp"}
		next, err := (Draft{Preset: q}).PackCandidate(edit)
		var correction *PackCorrectionError
		if tc.want != "" {
			if !errors.As(err, &correction) || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(i, err)
			}
			edit.WithoutCorrection = true
			next, err = (Draft{Preset: q}).PackCandidate(edit)
		}
		if err != nil {
			t.Fatal(i, err)
		}
		b := next.Rig.Blocks[0]
		if b.Normalize != (tc.want == "") || b.Calibrate != (tc.want == "") {
			t.Fatal(i, b)
		}
		if _, err := next.Rig.Prepare(); err != nil {
			t.Fatal(i, err)
		}
		if !q.Rig.Blocks[0].Normalize || !q.Rig.Blocks[0].Calibrate {
			t.Fatal("original correction changed")
		}
	}
}
