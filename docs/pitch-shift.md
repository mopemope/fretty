# Pitch shift

## Tone Down

With a NAM or Rig on Amp or Play, press `j` to cycle through **−1 semitone → −2 semitones → off**. The header shows the active interval. Standard E becomes E♭ or D on every E string. All strings shift together and the rhythm stays unchanged. Use Ctrl+Z / Ctrl+Y to undo or redo and save the Rig to keep the setting.

Both presets use 100% shifted guitar. Global bypass and the tuner give you dry sound. Leave bypass to edit. For a different active interval or a partial mix, use the Library editor below. This keeps `j` from replacing a custom harmony.

Live changes fade the previous effect to dry over 5 ms, fill the new history for 512 samples and fade in over 5 ms. Enabling from dry takes about 16 ms and switching between shifts takes about 21 ms at 48 kHz. You may hear the original pitch briefly. Pick attacks can repeat or soften and chords can waver.

## Other intervals and mixes

In the [library](rig.md) press j and enter, for example, `-7 0.75`. Enter commits both values together and Esc cancels. Integer semitones range from −24 to +24 and mix runs from dry (0) to fully shifted (1). Zero or missing values disable the effect.

Processing runs once after the gate before the first stage. The tuner still reads PRE. Dry sound has no latency compensation so attacks may double. See [offline measurements](history-pitch-shift.md).

## Offline Tone Down measurements

On a 48 kHz low E sine (82.407 Hz), complete cycles over one second after warmup gave 77.789 Hz (+0.17 cents) and 73.393 Hz (−0.55 cents). All three peaks of a 200/250/300 Hz chord matched their targets on a 0.5 Hz grid. Residual energy was 0.40% and 1.55% respectively. A startup impulse peaked at 363 and 475 samples (7.56 and 9.90 ms). Grain positions vary with the input. These peaks exclude interface buffers and other effects.

The table shows median p99 processing time as a percentage of each block period over three runs of 2,000 blocks. Each cell gives **single / dual** for one synthetic NAM with a 256-tap IR and for two such paths mixed together. Input was a repeating 750 Hz sine on Linux amd64, Ryzen 9 4900HS, Go 1.27.5, without race instrumentation.

| Frames | Off | −1 | −2 |
|---:|---:|---:|---:|
| 64 | 4.57 / 8.01 | 2.29 / 4.95 | 2.47 / 9.75 |
| 128 | 3.35 / 3.35 | 2.08 / 3.89 | 4.84 / 6.63 |
| 256 | 1.65 / 6.78 | 2.06 / 3.30 | 3.15 / 7.17 |
| 512 | 1.63 / 6.60 | 4.15 / 4.85 | 3.14 / 5.80 |

At 128 frames the median single-path means were 35.9, 46.0 and 52.4 µs per block. All runs reported 0 allocs/op after warmup. One of 144,000 blocks exceeded its deadline (−2, single, 256 frames, 8.50 ms vs 5.33 ms). The cause is unknown. Timing varied enough that some shifted runs beat the off baseline. These measurements cannot predict device XRUNs or the cost of a particular capture.

The search now rejects a candidate once its partial squared error reaches the best complete error. A perfect match stops the scan. This preserves the earliest minimum. With just these shortcuts disabled and then enabled, median search time over three runs changed from 34.05 to 16.86 µs for an E power chord, 31.66 to 28.74 µs for seeded noise and 31.79 to 0.16 µs for silence. This search runs every 1,536 samples for both down shifts. Interpolation still uses 32 taps per head. A new shift prepares about 64 KiB of history and coefficients off the audio thread. Only one shifter runs per Rig during an edit.

```sh
export GOWORK=off GOTOOLCHAIN=local
CGO_ENABLED=0 go test -v -count=1 -run 'PitchChord|ToneDown' ./internal/dsp ./internal/tui
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkPitchMatch$' -benchtime=300ms -count=3 ./internal/dsp
CGO_ENABLED=1 go test -run '^$' -bench '^BenchmarkPitch$/^(0|-1|-2)$' -benchtime=2000x -benchmem -count=3 ./internal/audio
```
