//go:build cgo

package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type ampFrames chan string

func (f ampFrames) Write(b []byte) (int, error) {
	select {
	case f <- string(b):
	default:
	}
	return len(b), nil
}

func TestAmpRestart(t *testing.T) {
	for _, mode := range []string{"load", "cab", "tone", "pedal", "rig", "replace", "restore", "both fail", "changed", "invalid", "fault", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			if mode == "load" {
				if err := (library.ClickSettings{BPM: 119, GainDB: -1, DrumGainDB: -9}).Save(); err != nil {
					t.Fatal(err)
				}
			}
			dir := t.TempDir()
			file := filepath.Join(dir, "Clean amp.nam")
			write := func(path, data string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(file, doubleGainModel)
			if mode == "invalid" {
				write(file, "{}")
			}
			cfg := config.Config{Audio: config.Audio{InputDevice: "input", OutputDevice: "output", BlockFrames: 128, SampleRateHz: 48000}}
			cfg.ModelDir = dir
			rollback := mode == "restore" || mode == "both fail"
			if mode == "cab" || mode == "tone" {
				cfg.ModelFile = file
				cfg.RigDir = t.TempDir()
				cfg.IRDir = filepath.Dir(stereoRig(t, .5, -.25).Blocks[0].File)
			}
			if mode == "pedal" {
				// Exercise the exact demo-guitar preset with an isolated synthetic NAM.
				root := t.TempDir()
				for _, sub := range []string{"presets", "models.local"} {
					if err := os.Mkdir(filepath.Join(root, sub), 0700); err != nil {
						t.Fatal(err)
					}
				}
				raw, err := os.ReadFile("../../presets/demo.json")
				if err != nil {
					t.Fatal(err)
				}
				preset := filepath.Join(root, "presets", "demo.json")
				write(preset, string(raw))
				write(filepath.Join(root, "models.local", "jcm800-sc20.nam"), doubleGainModel)
				cfg.Preset, err = cfg.LoadPreset(preset)
				if err != nil {
					t.Fatal(err)
				}
				cfg.RigDir = t.TempDir()
			}
			if mode == "rig" {
				cfg.Audio.MatchRigLevels = true
				cfg.RigDir = t.TempDir()
				f := filepath.Join(cfg.RigDir, "first.json")
				write(f, `{"schema_version":1,"name":"First","input_db":0,"output_db":0,"blocks":[{"id":"a","kind":"nam","file":"Clean amp.nam"}]}`)
				var err error
				cfg.Preset, err = cfg.LoadRig("first.json")
				if err != nil {
					t.Fatal(err)
				}
			}
			if rollback || mode == "replace" {
				cfg.ModelFile = filepath.Join(t.TempDir(), "previous.nam")
				write(cfg.ModelFile, doubleGainModel)
			}
			in, keys, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			defer keys.Close()
			timeout := 6 * time.Second
			if mode == "cab" || mode == "tone" {
				// Nine stream opens, including two rollbacks and repeated discard prompts.
				timeout = 15 * time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			frames := make(ampFrames, 128)
			done := make(chan struct{})
			var result error
			var last *route
			var first weak.Pointer[dsp.Mono]
			attempts := 0
			candidateErr, restoreErr := errors.New("candidate open"), errors.New("restore open")
			start := func(a config.Audio, m *dsp.Mono, _ io.Writer, d *diagnostics, source riffSource, an *analysis, rec *recorder) (*stream, error) {
				attempts++
				if a != cfg.Audio || rec == nil || an == nil || source != nil || d != nil || !m.Muted() || last != nil && !last.closing.Load() {
					return nil, errors.New("stream contract")
				}
				if attempts == 1 {
					first = weak.Make(m)
					if mode == "rig" {
						if db, ok := m.RigTrimDB(); !ok || db >= 0 {
							return nil, errors.New("missing startup level match")
						}
					}
				} else {
					input, output := 3, -18
					if mode == "tone" {
						switch attempts {
						case 3, 6:
							return nil, candidateErr
						case 5, 7:
							input, output = 0, 0
							if m.HasStereoIR() || m.Settings().Master.Bass != 0 {
								return nil, errors.New("wrong reference tone")
							}
						case 4, 8:
							if !m.HasStereoIR() || filepath.Base(m.SessionCabFile()) != "cab.wav" || m.Settings().Master.Bass != 1 {
								return nil, errors.New("wrong edited tone")
							}
						}
					}
					if mode == "cab" && attempts == 4 {
						input = 2
					}
					if i, o := m.GainTargets(); i != input || o != output || m == first.Value() {
						return nil, fmt.Errorf("gains %d/%d or reused processor", i, o)
					}
					if mode == "cab" && attempts == 2 && (!m.HasStereoIR() || filepath.Base(m.SessionCabFile()) != "cab.wav") {
						return nil, errors.New("missing stereo Cab IR")
					}
					if mode == "cab" {
						switch attempts {
						case 3, 6:
							return nil, candidateErr
						case 4, 7:
							if !m.HasStereoIR() || m.Settings().Master.Bass != 2 {
								return nil, errors.New("lost edits on rollback")
							}
						case 5:
							if !m.HasStereoIR() || m.Settings().Master.Bass != 1 {
								return nil, errors.New("lost Rig edits")
							}
						case 8:
							if m.HasStereoIR() || m.Settings().Master.Bass != 0 {
								return nil, errors.New("Rig leaked into NAM")
							}
						}
					}
					if attempts == 2 && rollback {
						return nil, candidateErr
					}
					if attempts == 3 && rollback {
						if !m.Bypassed() {
							return nil, errors.New("lost bypass")
						}
						if mode == "both fail" {
							return nil, restoreErr
						}
					}
					if mode == "cancel" {
						cancel()
						return nil, candidateErr
					}
				}
				r, err := newRoute(2, 0, a.BlockFrames, m)
				if err != nil {
					return nil, err
				}
				r.recording, r.analysis = rec, an
				out := pcm(1, 1)
				r.data(out, pcm(.25, .5), 1)
				if !bytes.Equal(out, pcm(0, 0)) {
					return nil, errors.New("audible before u")
				}
				// Inject callbacks synchronously. No device is enumerated or opened.
				backend, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
				if err != nil {
					return nil, err
				}
				last = r
				if mode == "fault" && attempts == 2 {
					r.fault.Store(faultStopped)
				}
				return &stream{ctx: backend, route: r}, nil
			}
			go func() {
				defer close(done)
				var initial *dsp.Mono
				if mode == "replace" {
					initial, result = PrepareNAM(cfg.Preset, true)
					if result != nil {
						return
					}
				}
				result = runWith(ctx, cfg, in, frames, true, "", initial, start)
			}()
			defer func() { cancel(); <-done }()
			send := func(s string) {
				t.Helper()
				if _, err := keys.WriteString(s); err != nil {
					t.Fatal(err)
				}
			}
			// These writes are terminal diffs. The Save dialog may reuse “Enter”
			// from Enter Chain or the first letter of Saved from the previous row.
			// Wait for the new prompt and the filename with its completion status.
			wait := func(want string) string {
				t.Helper()
				for {
					select {
					case f := <-frames:
						if strings.Contains(f, want) {
							return f
						}
					case <-done:
						t.Fatalf("before %s: %v", want, result)
					case <-ctx.Done():
						t.Fatal("timeout before " + want)
					}
				}
			}
			discard := func() {
				t.Helper()
				wait("d Discard edits")
				send("d")
			}
			firstFrame := wait("o Tones")
			if mode == "load" {
				for _, label := range []string{"Muted", "k Click/d Drums 119 BPM", "-1dB", "[] BPM", ",. Vol"} {
					if !strings.Contains(firstFrame, label) {
						t.Fatalf("missing %s %q", label, firstFrame)
					}
				}
				send("].")
			}
			if rollback {
				write(cfg.ModelFile, "broken")
				send("b")
			}
			send("uk],," + strings.Repeat("\x1b[C", 3) + "\t" + strings.Repeat("\x1b[D", 18))
			if mode == "cab" || mode == "tone" {
				send("a\x1b[Dac") // Edit B, return to A, then add a cabinet.
				wait("cab.wav")
			} else if mode == "pedal" {
				send("p")
				wait("Clean amp.nam")
			} else {
				send("o")
				if mode == "rig" {
					// The active Rig already shows Clean amp.nam while changing
					// gains. Wait for the scanned chooser before sending Enter.
					wait("Enter Load muted")
				} else {
					wait("Clean amp.nam")
				}
			}
			if mode == "changed" {
				write(file, doubleGainModel+" ")
			}
			send("\r\r")
			if rollback || mode == "rig" || mode == "replace" {
				discard()
			}
			want := 2
			switch mode {
			case "both fail":
				want = 3
			case "cancel", "fault":
			case "changed", "invalid":
				want = 1
				wait("F5 Rescan ·")
				send("q")
			default:
				frame := wait("o Tones")
				if strings.Contains(frame, "Unsaved") != (rollback || mode == "cab" || mode == "tone" || mode == "pedal") {
					t.Fatalf("wrong edit state after switch: %q", frame)
				}
				for _, label := range []string{"Muted", "u Unmute", "+3 dB", "-18 dB", "121 BPM", "-2dB"} {
					if !strings.Contains(frame, label) {
						t.Fatalf("missing %s %q", label, frame)
					}
				}
				want = 3
				if rollback {
					if strings.Contains(frame, "Loaded NAM") || !strings.Contains(frame, "restored muted") || !strings.Contains(frame, "Dry") {
						t.Fatal(frame)
					}
				} else {
					if mode == "load" && !strings.Contains(frame, "Loaded NAM · Clean amp.nam") {
						t.Fatal(frame)
					}
					if mode == "pedal" {
						send("\r \x1b[A\t\x1b[B\t\x1b[Bs")
						wait("New file only")
						send("Drive\r")
						wait("Drive.json · New Rig")
						saved, err := config.LoadRig(filepath.Join(cfg.RigDir, "Drive.json"))
						if err != nil || len(saved.Rig.Blocks) != 2 || saved.Rig.Blocks[0].Role != "pedal" || !saved.Rig.Blocks[0].Bypass || filepath.Clean(saved.Rig.Blocks[1].File) != filepath.Clean(cfg.ModelFile) {
							t.Fatal(saved, err)
						}
						send("n")
						wait("Enter Replace muted")
						send("\r")
						wait("o Tones")
						send("s")
						wait("Overwrite Rig?")
						send("y")
						wait("Drive.json · Updated")
						swapped, err := cfg.LoadRig("Drive.json")
						if err != nil || len(swapped.Rig.Blocks) != 2 || swapped.Rig.Blocks[0].Role != "pedal" || !swapped.Rig.Blocks[0].Bypass || filepath.Clean(swapped.Rig.Blocks[1].File) != file {
							t.Fatal(swapped, err)
						}
						if pedal := swapped.Rig.Blocks[0]; pedal.InDB != 1 || pedal.OutDB != -1 || pedal.Mix != .99 {
							t.Fatal("lost pedal settings", pedal)
						}
						send("p")
						wait("Remove Pedal NAM")
						send("]")
						wait("o Tones")
						send("p")
						wait("Remove Pedal NAM")
						send("2\r")
						wait("o Tones")
						send("s")
						wait("Overwrite Rig?")
						send("y")
						wait("Drive.json · Updated")
						post, err := cfg.LoadRig("Drive.json")
						if err != nil || len(post.Rig.Blocks) != 3 {
							t.Fatal(post, err)
						}
						blocks := post.Rig.Blocks
						if blocks[0].ID != swapped.Rig.Blocks[1].ID || blocks[1].ID != swapped.Rig.Blocks[0].ID || blocks[1].Mix != .99 || !blocks[1].Bypass || blocks[2].Role != "pedal" || blocks[2].Bypass {
							t.Fatal("post-amp order or settings", blocks)
						}
						send("p")
						wait("Remove Pedal NAM")
						send("\x1b[F\r")
						wait("o Tones")
						want = 7
					} else if !strings.Contains(frame, "Clean amp.nam") {
						t.Fatal(frame)
					}
					if mode == "cab" {
						send("3\x1b[Cs")
						wait("New file only")
						send("Club\r")
						wait("Club.json · New Rig")
						saved, err := config.LoadRig(filepath.Join(cfg.RigDir, "Club.json"))
						wantMemory := config.GainMemory{Active: "A", OtherInput: 0, OtherOutput: -1}
						if err != nil || saved.GainMemory != wantMemory || saved.InputDB != 3 || saved.OutputDB != -18 || len(saved.Rig.Blocks) != 2 || saved.Rig.Master.Bass != 1 {
							t.Fatal(saved, err)
						}
						// Change both the EQ and the gain before loading the saved Rig.
						// The first failed open must restore these unsaved edits.
						send("3\x1b[C\x1b[A\x1b[D" + "a\x1b[Dao")
						wait("Club · ")
						send("r\r") // Jump to the Rig even when the cursor was restored.
						discard()
						if frame := wait("restored muted"); !strings.Contains(frame, "Unsaved") || !strings.Contains(frame, "[A  +2 dB]  B  -1 dB") {
							t.Fatal(frame)
						}
						send("o")
						wait("Club · ")
						send("r\r") // Jump to the Rig even when the cursor was restored.
						discard()
						wait("Club / RIG")
						send("S")
						wait("Save Rig As")
						send("Encore\r")
						wait("Encore.json · New Rig")
						// Switching back to NAM also restores the current Rig on failure.
						// A monochrome terminal diff can reuse the RIG prefix.
						send("3\x1b[Co")
						wait("Club · ")
						send("\x1b[H\r") // Select the first NAM explicitly.
						discard()
						wait("restored muted")
						send("s")
						wait("Overwrite Rig?")
						send("y")
						wait("Encore.json · Updated")
						edited, err := config.LoadRig(filepath.Join(cfg.RigDir, "Encore.json"))
						if err != nil || edited.GainMemory != wantMemory || edited.Rig.Master.Bass != 2 {
							t.Fatal(edited, err)
						}
						send("o")
						wait("Club · ")
						send("\x1b[H\r") // Select the first NAM explicitly.
						wait("s Save Rig")
						want = 9
					}
					if mode == "tone" {
						send("3\x1b[Cz")
						wait("restored muted") // A failed, B is still editable.
						send("z")
						wait("Tone A · Loaded")
						send("z")
						wait("restored muted") // B failed, A remains muted.
						send("z")
						wait("Tone B · Edited")
						send("\x1b")
						if f := wait("o Tones"); !strings.Contains(f, "Unsaved") {
							t.Fatal(f)
						}
						want = 9
					}
					// The replacement is running and the previous stream has
					// joined. No rollback reference should pin the old model.
					for deadline := time.Now().Add(2 * time.Second); ; {
						runtime.GC()
						if first.Value() == nil {
							break
						}
						if time.Now().After(deadline) {
							t.Fatal("previous Amp processor still retained")
						}
						time.Sleep(20 * time.Millisecond)
					}
					send("o")
					wait("Rescan")
					send("\x1b[F\r")
					if mode == "pedal" || mode == "tone" {
						discard()
					}
					if f := wait("o Tones"); !strings.Contains(f, "Dry") {
						t.Fatal(f)
					}
				}
				send("q")
				if rollback {
					discard()
				}
			}
			<-done
			if mode == "load" {
				if got, err := library.LoadClick(-18); err != nil || got != (library.ClickSettings{BPM: 121, GainDB: -2, DrumGainDB: -9}) {
					t.Fatal(got, err)
				}
			}
			if attempts != want || !last.closing.Load() || !last.active.Load().Muted() {
				t.Fatal(attempts, result)
			}
			switch mode {
			case "both fail":
				if !errors.Is(result, candidateErr) || !errors.Is(result, restoreErr) {
					t.Fatal(result)
				}
			case "fault":
				if !errors.Is(result, errStopped) {
					t.Fatal(result)
				}
			case "cancel":
				if !errors.Is(result, candidateErr) {
					t.Fatal(result)
				}
			default:
				if result != nil || ctx.Err() != nil {
					t.Fatal(result, ctx.Err())
				}
			}
		})
	}
}
