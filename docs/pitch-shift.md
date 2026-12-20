# Pitch shift

## Tone Down

With a NAM or Rig on Amp or Play, press `j` to cycle through **−1 semitone → −2 semitones → off**. The header shows the active interval. Standard E becomes E♭ or D on every E string. All strings shift together and the rhythm stays unchanged. Use Ctrl+Z / Ctrl+Y to undo or redo and save the Rig to keep the setting.

Both presets use 100% shifted guitar. Global bypass and the tuner give you dry sound. Leave bypass to edit. For a different active interval or a partial mix, use the Library editor below. This keeps `j` from replacing a custom harmony.

Switching between −1 and −2 keeps the current sound in the delay line and changes its playback rate at the next block. Turning the effect on from dry fills 96 samples and fades in over 5 ms (7 ms total). Turning it off fades back to dry over 5 ms.

The processor tries short waveform periods first. For a repeating chord it can analyze a longer period without delaying playback by that whole period. It tracks up to 32 harmonics, compensating for phase changes as the read position jumps forward. Pick noise and other unmatched components still follow the short delay line. The correction fades out when the chord changes or the signal falls quiet.

A sudden increase in input slope triggers a 40-sample crossfade to a shorter delay so a strong pick can come through over a ringing chord. The two read positions start together after 50 ms below −80 dBFS. Soft attacks can take longer and complex or changing chords may still waver.

## Other intervals and mixes

In the [library](rig.md) press j and enter, for example, `-7 0.75`. Enter commits both values together and Esc cancels. Integer semitones range from −24 to +24 and mix runs from dry (0) to fully shifted (1). Zero or missing values disable the effect.

Processing runs once after the gate before the first stage. The tuner still reads PRE. Dry sound has no latency compensation so attacks may double. See [offline measurements](history-pitch-shift.md).

## Offline Tone Down measurements

### Continuous playing and attacks

At 48 kHz the conservative upper bound on read position lag fell from 38.7 to **14.5 ms**. The minimum delay is 56 samples. Once drift reaches 584 samples, the next join advances by at least 119.5 samples. Each 256-sample hop adds less than 28 samples, so including one final overlap the bound is 56 + 584 + 2 × 28 = 696 samples. The analysis can compare periods up to 1,746 samples. This history is independent of the playback delay.

The table gives **mean / p99 / maximum** in milliseconds over two seconds after one second of warmup. Each sample uses the older read position even when its weight is small. These figures exclude tracking response, interface buffers and other effects. The notes include six harmonics each.

| Input | −1 before (e30b0ce) | −1 now | −2 before | −2 now |
|---|---:|---:|---:|---:|
| E2 B2 E3 | 14.11 / 25.63 / 25.95 | 6.57 / 9.58 / 9.75 | 14.18 / 26.08 / 26.58 | 6.94 / 10.04 / 10.32 |
| A2 C♯3 E3 | 19.88 / 37.57 / 38.08 | 6.17 / 9.55 / 9.76 | 20.29 / 38.05 / 38.65 | 6.61 / 10.06 / 10.30 |

Single-note means stayed at 3.76 / 4.18 ms on E4 and 7.78 / 8.16 ms on E2. A separate test measures the actual shifter output as the input chord fades to silence over 2 ms. Across 17 release positions on A major, the longest time from fade start until 5 ms RMS windows stayed below −60 dBFS fell from 40 to 13 ms for both intervals (1 ms resolution).

An isolated impulse after silence peaked at 59 and 63 samples (1.23 and 1.31 ms) across 16 onset positions per shift. Energy outside ±0.5 ms of the strongest peak stayed below 0.001%. A strong impulse over three sustained A major sine tones peaked within the same delays across 17 positions per shift. Real picking may trigger the detector later or miss it entirely.

### Pitch and modulation

On a low E sine (82.407 Hz), complete cycles over one second after warmup gave 77.781 Hz (−0.02 cents) and 73.416 Hz (within 0.01 cents). All three peaks of a 200/250/300 Hz chord matched their targets on a 0.5 Hz grid.

For sustained notes, the test synthesizes the first six harmonics at amplitudes proportional to 1/harmonic number. The table gives residual energy after subtracting the target partials over one second, comparing e30b0ce with the revised version. Closely spaced partials and the finite measurement window also affect the result. In a separate −1 to −2 switch test, each shifted A major fundamental stayed within 0.5 dB of its input amplitude after settling. Rendering the same switch in 37- and 512-frame blocks gave identical samples.

| Synthetic input | −1 before → after | −2 before → after |
|---|---:|---:|
| E2 | 0.0011% → 0.0011% | 0.0004% → 0.0004% |
| E2 B2 E3 | 1.06% → 1.01% | 1.12% → 0.98% |
| A2 C♯3 E3 | 3.33% → 2.98% | 7.27% → 3.98% |

### Processing cost

The table shows median p99 processing time as a percentage of each block period over three runs of 2,000 blocks. Each cell gives **single / dual** for one synthetic NAM with a 256-tap IR and for two such paths mixed together. Input was a repeating 110 / 138.5 / 165 Hz chord with six harmonics per note on Linux amd64, Ryzen 9 4900HS, Go 1.27.5, without race instrumentation.

| Frames | Off | −1 | −2 |
|---:|---:|---:|---:|
| 64 | 2.11 / 3.79 | 4.03 / 8.00 | 4.24 / 8.56 |
| 128 | 1.70 / 3.10 | 3.27 / 7.09 | 3.52 / 7.22 |
| 256 | 1.47 / 3.26 | 2.98 / 6.03 | 3.09 / 6.21 |
| 512 | 1.61 / 3.10 | 2.58 / 4.96 | 2.56 / 5.05 |

At 128 frames the median single-path means were 36.6, 56.4 and 61.9 µs per block. With the same chord benchmark on e30b0ce, both shifted paths measured 43.2 µs each. All runs reported 0 allocs/op after warmup. One of 144,000 blocks exceeded its deadline (−2, single, 128 frames, 3.98 ms vs 2.67 ms). Three further runs of 10,000 blocks each in that configuration had no misses. The cause is unknown. Timing varies and these results cannot predict device XRUNs or the cost of a particular capture.

The search rejects candidates once their partial squared error reaches the best complete error. Identical read positions share one 32-tap interpolation. A new shift prepares about 68 KiB of history and coefficients off the audio thread. Only one shifter runs per Rig during an edit.

```sh
export GOWORK=off GOTOOLCHAIN=local
CGO_ENABLED=0 go test -v -count=1 -run 'PitchChord|ToneDown|TestChord' ./internal/dsp ./internal/tui
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkPitchMatch$' -benchtime=300ms -count=3 ./internal/dsp
CGO_ENABLED=1 go test -run '^$' -bench '^BenchmarkPitchChord$' -benchtime=2000x -benchmem -count=3 ./internal/audio
```
