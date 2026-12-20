# Pitch shift

## Tone Down

With a NAM or Rig on Amp or Play, press `j` to cycle through **−1 semitone → −2 semitones → off**. The header shows the active interval. Standard E becomes E♭ or D on every E string. All strings shift together and the rhythm stays unchanged. Use Ctrl+Z / Ctrl+Y to undo or redo and save the Rig to keep the setting.

Both presets use 100% shifted guitar. Global bypass and the tuner give you dry sound. Leave bypass to edit. For a different active interval or a partial mix, use the Library editor below. This keeps `j` from replacing a custom harmony.

Switching between −1 and −2 keeps the current sound in the delay line and changes its playback rate at the next block. Turning the effect on from dry fills 512 samples and fades in over 5 ms (about 16 ms total). Turning it off fades back to dry over 5 ms.

The two read positions start together after a rest of at least 50 ms below −80 dBFS. During sustain the processor looks for a similar waveform ahead of the current position, estimates the match to a fraction of a sample and crossfades. Waiting for a better match reduces beating on chords but increases delay. The read positions can lag by up to 2,342 samples (48.8 ms) during continuous playing. Busy passages can still soften attacks or cause audible modulation.

## Other intervals and mixes

In the [library](rig.md) press j and enter, for example, `-7 0.75`. Enter commits both values together and Esc cancels. Integer semitones range from −24 to +24 and mix runs from dry (0) to fully shifted (1). Zero or missing values disable the effect.

Processing runs once after the gate before the first stage. The tuner still reads PRE. Dry sound has no latency compensation so attacks may double. See [offline measurements](history-pitch-shift.md).

## Offline Tone Down measurements

On a 48 kHz low E sine (82.407 Hz), complete cycles over one second after warmup gave 77.781 Hz (−0.02 cents) and 73.416 Hz (within 0.01 cents). All three peaks of a 200/250/300 Hz chord matched their targets on a 0.5 Hz grid. An isolated impulse after silence peaked at 271 and 287 samples (5.65 and 5.98 ms) across 16 onset positions per shift. Energy outside ±0.5 ms of the strongest peak fell from a worst case of 48.8% and 52.8% to below 0.001% in both tests. This excludes interface buffers and other effects.

For sustained notes, the test synthesizes the first six harmonics at amplitudes proportional to 1/harmonic number. The table gives residual energy after subtracting the target partials over one second, comparing the initial implementation (0c0e4b5) with the revised one. This measures tuning and modulation on these signals only. Closely spaced partials and the finite measurement window also affect the result.

| Synthetic input | −1 before → after | −2 before → after |
|---|---:|---:|
| E2 | 0.0773% → 0.0002% | 0.7375% → 0.0003% |
| E2 B2 E3 | 2.03% → 1.25% | 2.97% → 1.11% |
| A2 C♯3 E3 | 31.63% → 3.32% | 76.32% → 7.01% |

### Processing cost

The table shows median p99 processing time as a percentage of each block period over three runs of 2,000 blocks. Each cell gives **single / dual** for one synthetic NAM with a 256-tap IR and for two such paths mixed together. Input was a repeating 750 Hz sine on Linux amd64, Ryzen 9 4900HS, Go 1.27.5, without race instrumentation.

| Frames | Off | −1 | −2 |
|---:|---:|---:|---:|
| 64 | 4.08 / 7.57 | 4.68 / 8.96 | 5.15 / 7.88 |
| 128 | 2.01 / 4.05 | 4.41 / 4.78 | 3.15 / 8.41 |
| 256 | 3.49 / 6.86 | 2.57 / 7.57 | 2.65 / 4.52 |
| 512 | 2.72 / 5.13 | 2.10 / 3.93 | 3.67 / 3.61 |

At 128 frames the median single-path means were 42.2, 53.1 and 44.1 µs per block. All runs reported 0 allocs/op after warmup. No deadline misses occurred in 144,000 blocks. The earlier run on 0c0e4b5 had one miss at −2 and 256 frames, of unknown cause. Timing varies and these results cannot predict device XRUNs or the cost of a particular capture.

The search rejects candidates once their partial squared error reaches the best complete error. Identical read positions share one 32-tap interpolation. A new shift prepares about 64 KiB of history and coefficients off the audio thread. Only one shifter runs per Rig during an edit.

```sh
export GOWORK=off GOTOOLCHAIN=local
CGO_ENABLED=0 go test -v -count=1 -run 'PitchChord|ToneDown' ./internal/dsp ./internal/tui
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkPitchMatch$' -benchtime=300ms -count=3 ./internal/dsp
CGO_ENABLED=1 go test -run '^$' -bench '^BenchmarkPitch$/^(0|-1|-2)$' -benchtime=2000x -benchmem -count=3 ./internal/audio
```
