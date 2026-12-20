# Pitch shift

## Tone Down

With a NAM or Rig on Amp or Play, press `j` to cycle through **−1 semitone → −2 semitones → off**. The header shows the active interval. Standard E becomes E♭ or D on every E string. All strings shift together and the rhythm stays unchanged. Use Ctrl+Z / Ctrl+Y to undo or redo and save the Rig to keep the setting.

Both presets use 100% shifted guitar. Global bypass and the tuner give you dry sound. Leave bypass to edit. For a different active interval or a partial mix, use the Library editor below. This keeps `j` from replacing a custom harmony.

Switching between −1 and −2 keeps the current sound in the delay line and changes its playback rate at the next block. Turning the effect on from dry fills 96 samples and fades in over 5 ms (7 ms total). Turning it off fades back to dry over 5 ms.

The processor tries short waveform periods first. It waits longer only when it finds a close match in earlier input, such as a sustained chord. A sudden increase in input slope triggers a 40-sample crossfade to a shorter delay so a strong pick can come through over a ringing chord. Soft attacks can still follow the longer delay. The two read positions start together after 50 ms below −80 dBFS.

## Other intervals and mixes

In the [library](rig.md) press j and enter, for example, `-7 0.75`. Enter commits both values together and Esc cancels. Integer semitones range from −24 to +24 and mix runs from dry (0) to fully shifted (1). Zero or missing values disable the effect.

Processing runs once after the gate before the first stage. The tuner still reads PRE. Dry sound has no latency compensation so attacks may double. See [offline measurements](history-pitch-shift.md).

## Offline Tone Down measurements

### Continuous playing and attacks

At 48 kHz the conservative upper bound on read position lag fell from 48.8 to **38.7 ms**. The minimum delay is 56 samples. Once drift reaches 1,746 samples the next join must advance by at least 119.5 samples. Each 256-sample hop adds less than 28 samples, so including one final overlap the bound is 56 + 1,746 + 2 × 28 = 1,858 samples. The short attack read stays inside that bound.

The table gives **mean / p99 / maximum** in milliseconds over two seconds after one second of warmup. Each sample uses the older read position even when its weight is small. This measures internal lag and excludes interface buffers and other effects. The notes include six harmonics each. Noise uses a fixed seed.

| Input | −1 before (5b49efe) | −1 now | −2 before | −2 now |
|---|---:|---:|---:|---:|
| E4 | 16.40 / 20.61 / 20.97 | 3.76 / 5.29 / 5.42 | 19.84 / 23.94 / 24.55 | 4.18 / 5.80 / 5.98 |
| E2 | 14.15 / 20.44 / 20.97 | 7.78 / 13.65 / 13.92 | 16.85 / 23.70 / 24.48 | 8.16 / 14.13 / 14.49 |
| E2 B2 E3 | 20.54 / 32.55 / 33.14 | 14.11 / 25.63 / 25.95 | 22.43 / 34.45 / 35.21 | 14.18 / 26.08 / 26.58 |
| A2 C♯3 E3 | 25.98 / 43.73 / 44.48 | 19.88 / 37.57 / 38.08 | 29.31 / 47.51 / 48.68 | 20.29 / 38.05 / 38.65 |
| Noise | 28.60 / 44.48 / 45.37 | 9.58 / 13.70 / 13.92 | 34.57 / 48.03 / 48.77 | 9.82 / 14.17 / 14.47 |

An isolated impulse after silence peaked at 59 and 63 samples (1.23 and 1.31 ms) across 16 onset positions per shift. Energy outside ±0.5 ms of the strongest peak stayed below 0.001%. A strong impulse over three sustained A major sine tones peaked within the same delays across 17 positions per shift. Real picking may trigger the detector later or miss it entirely.

### Pitch and modulation

On a low E sine (82.407 Hz), complete cycles over one second after warmup gave 77.781 Hz (−0.02 cents) and 73.416 Hz (within 0.01 cents). All three peaks of a 200/250/300 Hz chord matched their targets on a 0.5 Hz grid.

For sustained notes, the test synthesizes the first six harmonics at amplitudes proportional to 1/harmonic number. The table gives residual energy after subtracting the target partials over one second, comparing 5b49efe with the revised version. Closely spaced partials and the finite measurement window also affect the result. The shorter crossfades slightly increased residuals on A major.

| Synthetic input | −1 before → after | −2 before → after |
|---|---:|---:|
| E2 | 0.0002% → 0.0011% | 0.0003% → 0.0004% |
| E2 B2 E3 | 1.25% → 1.06% | 1.11% → 1.12% |
| A2 C♯3 E3 | 3.32% → 3.33% | 7.01% → 7.27% |

### Processing cost

The table shows median p99 processing time as a percentage of each block period over three runs of 2,000 blocks. Each cell gives **single / dual** for one synthetic NAM with a 256-tap IR and for two such paths mixed together. Input was a repeating 750 Hz sine on Linux amd64, Ryzen 9 4900HS, Go 1.27.5, without race instrumentation.

| Frames | Off | −1 | −2 |
|---:|---:|---:|---:|
| 64 | 3.35 / 4.44 | 3.01 / 4.44 | 3.28 / 4.67 |
| 128 | 2.29 / 3.93 | 2.52 / 4.12 | 3.94 / 4.96 |
| 256 | 1.92 / 3.84 | 4.01 / 6.03 | 2.03 / 4.16 |
| 512 | 1.94 / 2.96 | 3.25 / 3.64 | 1.83 / 3.83 |

At 128 frames the median single-path means were 39.5, 45.2 and 47.8 µs per block. All runs reported 0 allocs/op after warmup. No deadline misses occurred in 144,000 blocks. Timing varies and these results cannot predict device XRUNs or the cost of a particular capture.

The search rejects candidates once their partial squared error reaches the best complete error. Identical read positions share one 32-tap interpolation. A new shift prepares about 64 KiB of history and coefficients off the audio thread. Only one shifter runs per Rig during an edit.

```sh
export GOWORK=off GOTOOLCHAIN=local
CGO_ENABLED=0 go test -v -count=1 -run 'PitchChord|ToneDown' ./internal/dsp ./internal/tui
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkPitchMatch$' -benchtime=300ms -count=3 ./internal/dsp
CGO_ENABLED=1 go test -run '^$' -bench '^BenchmarkPitch$/^(0|-1|-2)$' -benchtime=2000x -benchmem -count=3 ./internal/audio
```
