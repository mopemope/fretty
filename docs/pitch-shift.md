# Pitch shift

## Tone Down

On **Amp** or **F12 Play** with a NAM or Rig, tap `j` to shift all strings together. The header shows the **current** setting. On a small screen, ↓ means lower pitch. Press only `j`.

| From Off | Header | Compact header | Standard E string |
|---|---|---|---|
| One tap | `j Tone Down  Half step` | `j↓Half` | E♭ (−1 semitone) |
| Two taps | `j Tone Down  Full step` | `j↓Full` | D (−2 semitones) |
| Three taps | `j Tone Down  Off` | `j↓Off` | E |

Press `?` for the sequence and Esc to close Help. Use Ctrl+Z / Ctrl+Y to undo or redo and save the Rig to keep the setting. The rhythm stays unchanged.

Both presets use 100% shifted guitar. Global bypass and the tuner give you dry sound. Press `b` to leave Dry BYPASS before editing. For a different active interval or a partial mix, use the Library editor below. This keeps `j` from replacing a custom harmony.

Switching between −1 and −2 keeps the current sound in the delay line and changes its playback rate at the next block. Turning the effect on from dry fills 96 samples and fades in over 5 ms (7 ms total). Turning it off fades back to dry over 5 ms.

The processor tries short waveform periods first. For a repeating chord it can analyze a longer period without delaying playback by that whole period. It tracks up to 32 partials, compensating for phase changes as the read position jumps forward. If no common period fits, Tone Down tries to follow several low-frequency peaks independently. This helps low triads and open chords once the strings are ringing. Pick noise and other unmatched components still follow the short delay line. The correction fades out when the chord changes or the signal falls quiet.

A sudden increase in input slope triggers a 40-sample crossfade to a shorter delay so a strong pick can come through over a ringing chord. The two read positions start together after 50 ms below −80 dBFS. Soft attacks can take longer and complex or changing chords may still waver.

## Other intervals and mixes

In the [library](rig.md) press j and enter, for example, `-7 0.75`. Enter commits both values together and Esc cancels. Integer semitones range from −24 to +24 and mix runs from dry (0) to fully shifted (1). Zero or missing values disable the effect.

Processing runs once after the gate before the first stage. When switching live from dry to a custom interval outside Tone Down, the dry path stays up for 32–94 ms to fill both read positions before the fade. The tuner still reads PRE. Dry sound has no latency compensation so attacks may double. See [offline measurements](history-pitch-shift.md).

## Offline Tone Down measurements

### Low triads and open chords

The [peak tracker](../internal/dsp/chord_peaks.go) normally starts with a zero-padded 5,120-sample Hamming window (107 ms at 48 kHz). At the first forced jump, rising energy without a comparable rise in high frequencies can indicate a late bass string. In that case it uses the most recent 4,864 samples (101 ms) and adjusts the phase and amplitude estimates for the shorter window. Later scans use a Hann window over 8,192 samples (171 ms). Playback continues while this history fills.

For a late bass string, the tracker checks how much of the latest input energy the first estimate explains. At 95% or more it trusts the estimate even when the waveform match has no corresponding low peak. Below 75%, if the prediction also undershoots the level or lacks bass support, it halves the adaptation step for 80 ms. Other estimates without bass support learn at two thirds of the normal rate for 8,192 samples.

An estimate explaining less than half the recent energy loses all its amplitudes. A poor waveform match can still justify tracking the detected frequencies from silence until the first full scan. For a jump shorter than half the travel limit, the squared mismatch must exceed the signal energy. For longer jumps it must exceed 125%, with two missing low notes supported by second and third harmonics in the 5,120-sample scan. The tracker keeps looking for a shared period on the usual schedule. On reacquisition it checks the new amplitudes independently and compensates the output phase for all intervening jumps.

When a late bass enters with only one or two cycles in the first scan, the estimate can be several bins off. Below 75% fit, the tracker looks for strong second and third harmonics of the waveform match. If a lower note also has a clear octave and fifth, it retunes a nearby weak peak to that note and uses a spare voice for the matched fundamental if missing. The inferred bass remains provisional until the next scan. A dominant bass still triggers reacquisition.

If a new bass below 200 Hz becomes dominant during the first 8,192 samples of tracking, the other strings can still need correction across the jump. A primed strum holds for four hops (21.3 ms), three for a weak rising estimate with bass support, or four and a half after provisional bass inference. With the normal first window the hold uses the time left to 6,144 samples of tracking, bounded to one to seven hops. It lasts at least three hops when both scans support the second and third harmonics. A one-hop fade fits before the next scan. A drop in level can still end the hold early. Playback timing is unchanged.

After releasing a provisional bass or extending a late hold on harmonic evidence, the tracker can seed the new voices from the next full scan. It checks the most recent 1,024 samples again, uses 75% of the fitted amplitude and starts at zero if the prediction fails. When the original bank survives the first full scan after bass inference, the second full scan also checks weak peaks once. Strong peaks keep priority. A weak peak within two bins of an available voice can update its frequency without resetting its phase. The update retains a quarter of the prior frequency estimate to reduce sensitivity to nearby partials.

For one scan interval after the weak-peak update, the tracker reduces the adaptation step by 10%. If two voices bracket a weak peak within three bins and even the nearer one is more than 1.5 bins away, the tracker clears its frequency error and waits that interval before moving it. A stronger match can supersede the pending change.

The tracker averages groups of 16 samples and finds local peaks below 1.5 kHz. A 1,648 Hz partial, for example, appears near 1,352 Hz at this analysis rate. The same FFT also measures the difference between the two halves of each group. Normally, after 8,192 samples of tracking, a stronger difference than sum lets a spare voice follow the upper frequency.

A 2,220 Hz partial can fold onto a genuine peak near 784 Hz and lose that comparison. For strums with inferred bass, the tracker combines the half-group spectra with their relative phase to separate overlapping peaks during acquisition. After a weak-peak update or reacquisition across a jump it can also search this upper spectrum independently. Input above 3 kHz remains ambiguous. Low peaks retain priority, with at most 32 voices and one scan per eight hops. A new dominant peak outside the tracked bins triggers reacquisition. Diffuse spectra and too many peaks prevent acquisition.

Waveform matching uses 32 ms throughout. At −2 the first forced jump can coincide with the first usable chord estimate, leaving no time to learn phases before the jump. In that case [initialization](../internal/dsp/chord_start.go) uses one cycle at the old read position for a shared period, or the complex spectrum of the first scan for independent peaks. The latter estimate must fit the most recent 1,024 samples and can only be scaled down. A drop of at least 24 dB below the decaying peak for 128 samples releases the correction even if the strings are still making quiet noise. The 696-sample read lag limit is unchanged.

The [short chord test](../internal/dsp/voicing_test.go) checks the first 250 ms, the next 250 ms and the following half-second separately. It covers simultaneous starts and open chords strummed with 10 ms between strings, plus E7 and Dmaj7 at 5, 15 and 20 ms. For E7 at −2 with 20 ms spacing, the second window's residual fell from 11.50% on d0ebe89 to 2.58% on b35009d and 2.30% with upper partial tracking.

The [acquisition tests](../internal/dsp/chord_start_test.go) cover two distinct regressions. Changing only the first waveform match from 32 to 30 ms moved the first Cmaj7 jump from 583 to 291 samples and reproduced the attack regression. Shortening only the first analysis window from 5,120 to 4,864 samples lost a weak D7 peak near 1,098 Hz that later scans did not restore. Keeping the longer window recovered it with either Hann or Hamming weights.

| Synthetic chord | Shift | String spacing | Interval | Residual on d0ebe89 | On a9f2de6 | On b35009d |
|---|---:|---:|---|---:|---:|---:|
| Cmaj7 | −2 | 0 ms | 0–250 ms | 8.39% | 10.03% | 4.23% |
| F | −2 | 10 ms | 0–250 ms | 19.53% | 20.41% | 16.20% |
| E7 | −2 | 10 ms | 0–250 ms | 23.61% | 19.83% | 14.40% |
| D7 | −1 | 10 ms | 1–3 s | 2.93% | 3.86% | 2.93% |
| E7 | −2 | 0 ms | 1–3 s | 3.51% | 3.98% | 3.51% |

Across 24 synthetic chords, both shifts and both spacings above, mean attack residual fell from 8.09% on a9f2de6 to 6.49% on b35009d. With upper partial tracking it stayed at 6.49% and the 1–3 s mean fell from 2.72% to 2.34%. The [regression cases](../internal/dsp/chord_start_test.go) include five sustained chords and strums with varied phases, amplitudes and up to 30 samples of onset jitter.

| Chord | Shift | Spacing | Interval | On b35009d | With upper partials and adaptive first window (f366957) |
|---|---:|---:|---|---:|---:|
| C | −2 | 0 ms | 1–3 s | 3.620% | 3.215% |
| G | −2 | 0 ms | 1–3 s | 2.813% | 2.423% |
| Em | −2 | 10 ms | 1–3 s | 2.676% | 2.040% |
| Cmaj7 | −2 | 10 ms | 1–3 s | 3.040% | 2.593% |
| B7 | −1 | 10 ms | 1–3 s | 3.041% | 2.245% |
| Gmaj7 | −2 | 18 ms | 0–250 ms | 38.443% | 35.724% |
| C7 | −2 | 18 ms | 0–250 ms | 13.125% | 11.823% |

When all 32 independent peak slots are in use, the [oscillators](../internal/dsp/chord.go) reduce their adaptation step by 20%. If three or more upper partials fill the remaining slots together after initial adaptation, the tracker initializes their phases and amplitudes from the half-group difference spectrum and reduces the step by 25% in total. This avoids learning all the new components from silence at once. Discarding weak upper partials increased the Aadd9 sustain residual from 3.47% to 3.92%.

The following full-step-down strums start on the high strings. Four intervals had regressed by at least 0.1 percentage point on f366957. The 18 ms Gmaj7 was a separate case with a large attack residual.

| Chord | Spacing | Interval | b35009d | f366957 | bbe97e3 | 330e750 |
|---|---:|---|---:|---:|---:|---:|
| Gmaj7 | 20 ms | 0–250 ms | 38.141% | 38.529% | 33.215% | 30.444% |
| Esus4 | 20 ms | 0–250 ms | 23.508% | 23.723% | 23.483% | 23.434% |
| Bm7 | 16 ms | 250–500 ms | 2.307% | 2.592% | 2.087% | 2.087% |
| C7 | 20 ms | 500–1,000 ms | 4.833% | 4.956% | 4.501% | 4.213% |
| Gmaj7 | 18 ms | 0–250 ms | 38.443% | 35.724% | 27.059% | 25.796% |

Six smaller increases on bbe97e3 came from 20 ms strums. Dm7 returned to its f366957 values in all three intervals. In the second 250 ms, Gmaj7 fell from 2.8092% to 2.8053%, Esus4 from 1.5090% to 1.4702% and C7 from 2.0039% to 1.9444%.

The development sweep included 512 synthetic cases plus 192 more for Dm7, Gmaj7, Esus4 and C7 with varied phases and 16, 18, 19 and 20 ms spacing. From bbe97e3 to 330e750, 27 of the 2,112 measured intervals improved. Relative to 330e750 the bass tracking on cea891f improved 39 attacks, six second windows and one sustain. The rest were unchanged at 12 decimal places.

For the Gmaj7 regression cases below, the first jump occurs at 112 ms. At 20 ms spacing, the lowest string enters around 100 ms and its weak peak initially appears at 80.5 Hz. The octave at 196.5 Hz and fifth at 146.8 Hz support a bass near 98 Hz. The last column uses the same string onsets and phases synthesized directly at the target frequencies. It illustrates how much the changing levels alone can affect this measurement.

| Gmaj7 spacing | First window | 0–250 ms on 330e750 | On cea891f | On 70af5dd | With peak separation | Direct synthesis 0–250 ms |
|---|---|---:|---:|---:|---:|---:|
| 18 ms | Short | 25.796% | 23.889% | 23.677% | 23.496% | 15.480% |
| 18 ms | Normal | 40.872% | 34.132% | 34.132% | 34.132% | 22.441% |
| 19 ms | Short | 35.442% | 31.571% | 26.485% | 26.446% | 18.506% |
| 20 ms | Short | 30.444% | 25.927% | 25.275% | 25.262% | 17.690% |

Of 1,024 different synthetic strums, 19 had higher residuals in 20 intervals on cea891f than on 330e750. The [regression test](../internal/dsp/chord_start_test.go) replays these inputs and two further attacks. In case 485 a strong bass appeared at 197 ms. Holding the other strings through the jump lowered the first 250 ms from 54.02% to 38.06%. In case 375 the bank survived the first full scan with a displaced weak partial near 302 Hz. Revisiting weak peaks lowered the 500–1,000 ms residual from 3.31% to 1.97%.

All 20 selected intervals improved relative to cea891f, with 15 at or below their 330e750 values. The mean over the four affected 125–250 ms intervals fell from 21.04% to 15.08%, the next six 250–500 ms intervals from 2.58% to 1.70% and the ten 500–1,000 ms intervals from 2.63% to 2.12%. Across the 1,024 cases, neither attack measure increased, but seven other second windows and nine other sustains rose by up to 0.142 percentage point. These cases were used during development.

Those 16 increases and another 30 in a 2,048-case sweep covered 45 strums. All 46 intervals improved relative to 70af5dd, with 27 back at or below cea891f. Mean residual fell from 1.500% to 1.399% in the 25 second windows and from 2.840% to 2.755% in the 21 sustains. Across these 3,072 development cases the first 250 ms improved in 106 and stayed unchanged in the rest. Other increases affected 12 overlapping 125–250 ms intervals, six second windows and one sustain, by at most 0.029 percentage point. In case 693 of the 1,024-case sweep the first fit explained only 36% of recent energy. Tracking from silence lowered the attack residual from 57.53% to 35.89%.

The [voicing test](../internal/dsp/voicing_test.go) starts all strings together with six harmonics per note at amplitudes 0.05/h. After one second, it measures two seconds of output. The table shows the percentage of energy remaining after two passes subtracting the expected shifted partials, before (4b2a81c) and after adding peak tracking. Nearby partials can inflate this estimate. Smaller values indicate more energy at the targets. They do not measure perceived quality.

| Voicing | Half step | Full step |
|---|---:|---:|
| E2 G♯2 B2 | 78.52 → 1.10 | 83.97 → 1.43 |
| G2 B2 D3 | 80.88 → 1.42 | 94.61 → 1.41 |
| A2 C3 E3 | 78.00 → 1.21 | 90.56 → 3.06 |
| G 320003 | 84.03 → 1.89 | 85.08 → 1.86 |
| Am x02210 | 28.79 → 0.85 | 28.06 → 2.05 |
| Em 022000 | 20.96 → 1.48 | 23.69 → 2.46 |

Each fundamental peaked at its target on a 0.25 Hz grid within ±6 Hz. Maximum read lag including startup was 14.40 ms across these cases. A separate strum with 10 ms between strings, a half-to-full step switch and a G to Am change produced identical samples in 37- and 512-frame blocks. A low E repick over Am peaked after 59 and 63 samples respectively.

For open G rounded to half-Hz spacing, a single synthetic NAM and 256-tap IR at 128 frames, median mean block time rose from 21.8 to 27.5 µs at −1 and 23.0 to 27.9 µs at −2. Median p99 rose from 62.0 to 66.3 µs and 63.1 to 65.9 µs. The maximum after the change was 124.2 µs. Each shift used three runs of 4,000 blocks on Linux amd64, Ryzen 9 4900HS, Go 1.27.5, GOMAXPROCS=1, without race instrumentation. Both versions reported zero overruns and zero allocations per block. These timings exclude device scheduling and round-trip latency.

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

### Chord CPU comparison

The oscillator update now shares the prediction's phase reference and keeps frequently accessed values together. It still processes 32 partials in the same summation order. The phase cache costs 512 extra bytes per shifter. On Linux amd64, 4.8 million float32 output samples matched ddb1428 bit for bit in a local comparison with variable blocks, pitch changes, partial mixes, mutes, impulses, chords and noise. The read positions and test results above were unchanged.

The following timings are medians of five alternating runs on one logical CPU (Ryzen 9 4900HS, Go 1.27.5, no profiler or race detector). The DSP test used the A major chord from the sustain test. The full route used a repeating 110 / 138.5 / 165 Hz chord with a synthetic NAM and 256-tap IR. Both tests used 128 frames at 48 kHz.

| Mean time per block | ddb1428 | Optimized | Reduction |
|---|---:|---:|---:|
| Pitch processing, −1 | 20.83 µs | 16.53 µs | 20.6% |
| Pitch processing, −2 | 22.01 µs | 17.22 µs | 21.8% |
| Full route, −1 | 59.65 µs | 56.06 µs | 6.0% |
| Full route, −2 | 61.45 µs | 56.54 µs | 8.0% |

For the full route (4,000 blocks per run per shift), median p99 fell from 93.0 to 83.0 µs at −1 and from 95.1 to 83.2 µs at −2. Individual maxima varied and did not consistently improve. In a separate fixed-work comparison, median process CPU time (user + system, including setup) fell 19.8% for pitch processing alone (25,000 blocks per shift) and 7.1% for the full route (8,000 blocks per shift). Each version recorded zero overruns across its 120,000 timed route blocks and zero allocations per block. Device latency and XRUNs require hardware measurements.

### Earlier block-size measurements on ddb1428

The table shows median p99 processing time as a percentage of each block period over three runs of 2,000 blocks. Each cell gives **single / dual** for one synthetic NAM with a 256-tap IR and for two such paths mixed together. Input was a repeating 110 / 138.5 / 165 Hz chord with six harmonics per note on Linux amd64, Ryzen 9 4900HS, Go 1.27.5, without race instrumentation.

| Frames | Off | −1 | −2 |
|---:|---:|---:|---:|
| 64 | 2.11 / 3.79 | 4.03 / 8.00 | 4.24 / 8.56 |
| 128 | 1.70 / 3.10 | 3.27 / 7.09 | 3.52 / 7.22 |
| 256 | 1.47 / 3.26 | 2.98 / 6.03 | 3.09 / 6.21 |
| 512 | 1.61 / 3.10 | 2.58 / 4.96 | 2.56 / 5.05 |

At 128 frames the median single-path means were 36.6, 56.4 and 61.9 µs per block. With the same chord benchmark on e30b0ce, both shifted paths measured 43.2 µs each. All runs reported 0 allocs/op after warmup. One of 144,000 blocks exceeded its deadline (−2, single, 128 frames, 3.98 ms vs 2.67 ms). Three further runs of 10,000 blocks each in that configuration had no misses. The cause is unknown. Timing varies and these results cannot predict device XRUNs or the cost of a particular capture.

The search rejects candidates once their partial squared error reaches the best complete error. Identical read positions share one 32-tap interpolation. A new shift prepares about 68 KiB of history and coefficients off the audio thread. Tone Down also reserves 10 KiB of FFT scratch per shifter. Only one shifter runs per Rig during an edit.

### Reproducing the benchmarks

```sh
export GOWORK=off GOTOOLCHAIN=local
CGO_ENABLED=0 go test -v -count=1 -run 'PitchChord|ToneDown|TestChord' ./internal/dsp ./internal/tui
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkChord(Bank|Shift)$' -cpu=1 -benchtime=400ms -benchmem -count=5 ./internal/dsp
CGO_ENABLED=1 go test -run '^$' -bench '^BenchmarkPitch(Chord|OpenG)$/^(-1|-2)$/128/dual=false' -cpu=1 -benchtime=4000x -benchmem -count=5 ./internal/audio
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkPitchMatch$' -benchtime=300ms -count=3 ./internal/dsp
CGO_ENABLED=1 go test -run '^$' -bench '^BenchmarkPitchChord$' -benchtime=2000x -benchmem -count=3 ./internal/audio
```
