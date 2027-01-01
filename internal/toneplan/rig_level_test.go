package toneplan

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestRigLevelTrim(t *testing.T) {
	// No NAM loudness metadata. Include a 3 dB automatic input trim and
	// check the result against the offline stereo renderer to 0.001 LU.
	for _, gain := range []int{0, 2, 16} {
		path := filepath.Join(t.TempDir(), "amp.nam")
		model := fmt.Sprintf(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[%d],"metadata":{"input_level_dbu":5}}`, gain)
		if err := os.WriteFile(path, []byte(model), 0600); err != nil {
			t.Fatal(err)
		}
		p := config.Preset{InputDB: 2, Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}}
		ref := new(8.)
		for _, output := range []int{0, 12} {
			p.OutputDB = output
			db, err := RigLevelTrim(t.Context(), p, ref, 1)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := RenderRig(t.Context(), p, levelPhrase(), ref, 1, 120, 0)
			if err != nil {
				t.Fatal(err)
			}
			if gain == 0 {
				if db != 0 || raw.LUFS != nil {
					t.Fatal("silent probe", db)
				}
				continue
			}
			if raw.LUFS == nil || db >= 0 {
				t.Fatal("unmatched", gain, db)
			}
			loudness := *raw.LUFS + db
			peak := 20*math.Log10(raw.TruePeak) + db
			t.Logf("NAM gain %d, OUTPUT %+d dB: %.3f -> %.3f LUFS, %.3f dBTP", gain, output, *raw.LUFS, loudness, peak)
			if output == 0 && math.Abs(loudness+26) > .001 || output == 12 && math.Abs(peak+3) > .001 {
				t.Fatal("wrong trim", db)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RigLevelTrim(ctx, config.Preset{}, nil, 1); err != context.Canceled {
		t.Fatal(err)
	}
}
