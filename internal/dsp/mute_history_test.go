package dsp

import (
	"math"
	"testing"
)

func TestMuteDiscardsEQAndRoom(t *testing.T) {
	taps := make([]float32, 9601)
	taps[0], taps[9600] = 1, .1
	room := cabWave(t, "room", "room", taps)
	room.Branch = "post"
	for _, where := range []string{"pre", "post", "upstream", "master"} {
		t.Run(where, func(t *testing.T) {
			rig := identityRig(t, "left", "right")
			rig.Blocks = append(rig.Blocks, room)
			eq := DefaultEQ()
			eq.Bands[0].Enabled = true
			switch where {
			case "upstream":
				rig.Blocks[1].EQ = eq
			case "master":
				rig.Master.Bass = 6
			default:
				eq.Position = where
				rig.Blocks[2].EQ = eq
			}
			for _, n := range []int{37, 512} {
				m, err := rig.Prepare()
				if err != nil {
					t.Fatal(err)
				}
				play := func(frames int, signal bool) {
					var l, r [512]float32
					for start := 0; start < frames; start += n {
						k := min(n, frames-start)
						clear(l[:k])
						if signal {
							for i := range k {
								l[i] = .2 * float32(math.Cos(2*math.Pi*100*float64(start+i)/48000))
							}
						}
						if ok, _ := m.ProcessStereoGeneration(l[:k], r[:k], l[:k], 0); !ok {
							t.Fatal("fault")
						}
						for j := range k {
							if !signal && (l[j] != 0 || r[j] != 0) {
								t.Fatal("stale sample", start+j, l[j], r[j])
							}
						}
					}
				}
				m.SetMuted(false)
				play(9600, true)
				m.SetMuted(true)
				play(128, false)
				m.SetMuted(false)
				play(12000, false)
			}
		})
	}
}

func TestEQSilenceSettles(t *testing.T) {
	var f filters
	for _, band := range DefaultEQ().Bands {
		band.Enabled = true
		band.DB = 3
		if err := f.add(band); err != nil {
			t.Fatal(err)
		}
	}
	b := bank{filters: f}
	first := b.tick(1)
	for range 120000 {
		b.tick(0)
	}
	if !b.silent || b.z != [6][2]float64{} {
		t.Fatal("remaining filter history", b.z)
	}
	if b.tick(1) != first || b.silent {
		t.Fatal("did not resume after silence")
	}
}
