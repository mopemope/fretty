package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestMixerSave(t *testing.T) {
	dir, _ := fixture(t)
	const spec = `{"schema_version":1,"name":"mix","input_db":0,"output_db":0,"mixer":{"spread":-30,"auto_align":true,"balance":50,"left":{"delay_samples":513,"invert":true},"right":{"solo":true,"pan":0}},"blocks":[{"id":"l","branch":"left","kind":"nam","file":"test.nam"},{"id":"r","branch":"right","kind":"nam","file":"test.nam"}]}`
	load := func(data string) (config.Preset, error) {
		path := filepath.Join(dir, "test.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return config.LoadRig(path)
	}
	p, err := load(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveAs(dir, "saved.json", p); err != nil {
		t.Fatal(err)
	}
	saved, err := config.LoadRig(filepath.Join(dir, "saved.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := dsp.Mixer{Spread: -30, AutoAlign: true, Balance: 50, Left: dsp.Lane{Pan: -100, DelaySamples: 513, Invert: true}, Right: dsp.Lane{Solo: true}}
	if saved.Rig.Mixer == nil || *saved.Rig.Mixer != want {
		t.Fatal(saved.Rig.Mixer)
	}
	for _, bad := range []string{"-1", "4801", "null", "1.5"} {
		if _, err := load(strings.Replace(spec, "513", bad, 1)); err == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{`"balance":-101`, `"pan":0`, `"left":{"pan":101}`} {
		if _, err := load(strings.Replace(spec, `"balance":50`, bad, 1)); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := load(strings.NewReplacer(`"branch":"left",`, "", `"branch":"right",`, "").Replace(spec)); err == nil {
		t.Fatal("serial")
	}
}

func TestMixerToSerial(t *testing.T) {
	dir, p := fixture(t)
	mix := dsp.Mixer{Left: dsp.Lane{Pan: -70}, Right: dsp.Lane{Pan: 80}}
	p.Rig.Mixer = &mix
	for _, side := range []string{"left", "right"} {
		b := p.Rig.Blocks[0]
		b.ID, b.Branch = side, side
		p.Rig.Blocks = append(p.Rig.Blocks, b)
	}
	for _, key := range []string{"x", "w"} {
		d := Draft{Preset: p}
		for i := 2; i >= 1; i-- {
			d.Index = i
			for d.Preset.Rig.Blocks[i].Branch != "" {
				if d.Preset.Rig.Mixer == nil {
					t.Fatal("mixer lost during edit")
				}
				if err := d.Apply(key, Entry{}); err != nil {
					t.Fatal(err)
				}
				if key == "x" {
					break
				}
			}
		}
		if err := SaveAs(dir, key+".json", d.Preset); err != nil {
			t.Fatal(err)
		}
		d.Undo(false)
		if m := d.Preset.Rig.Mixer; m == nil || *m != mix {
			t.Fatal("undo", m)
		}
		d.Undo(true)
		if d.Preset.Rig.Mixer != nil {
			t.Fatal("redo")
		}
	}
}
