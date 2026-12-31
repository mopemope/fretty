# Diagnostics and benchmarks

## Saved diagnostics

For an approved [hardware run](../README.md#play-through-your-own-hardware), append `--diagnostics PATH` last and choose a fresh path outside the library. Record which mode you used. Diagnostics disable model changes in the regular Amp chooser. Use Library mode to measure switching.

During capture, press **Ctrl+O** in the TUI or enter **mark** in line mode when you hear a dropout. A marker includes reaction and input delay. It leaves mute and playback unchanged. The report contains timings and categories only. It excludes audio, device names, paths and song titles.

In a diagnostic session, search for `gap`, `mark` or `dropout` in Help (**?** then **/**) or **Ctrl+K** on Amp. Use **Ctrl+O** directly during playback. Rhythm confirms the marker in its title.

Read completed files offline with the updated binary.

| Command | Accepted reports |
|---|---|
| `bin/fretty diagnostics compare a.json b.json` | Two or more fixed sessions, v1–v3 and v5 |
| `bin/fretty diagnostics summary session.json` | One fixed v5 or Library v4/v6 session |
| `bin/fretty diagnostics summary session.json --nodes nodes.json` | Same summary with separately collected node samples |
| `bin/fretty diagnostics summary session.json --before-ms 750` | Look back 750 ms per key press. If using `--nodes FILE`, put it first. |

### Duplex buffer trial

When available, the summary shows PulseAudio capture and playback buffer attributes at initialization in bytes. Read `fragsize` for capture and `tlength`, `prebuf` and `minreq` for playback. A dash means unspecified. These values describe buffering and cannot establish round-trip latency.

For an approved diagnostic run in line mode only, `FRETTY_VARIABLE_CALLBACK=1` lets the backend deliver variable blocks without the fixed-size adapter. Compare against an otherwise identical run with the variable unset. Look for `input/variable` in compare, and check actual frame ranges and overruns. The request stays unchanged. Each callback has one timing observation and one output gate. Blocks above 2048 frames silence output and latch a buffer fault. The default, TUI, Library and riff modes keep fixed callbacks. Use the updated reader for reports with these optional fields.

New line diagnostics include an optional v5 `frame_loads` table for both fixed and variable callbacks. Summary and compare group successful callbacks by their exact observed frame count and actual output mute state. Each row shows the sample count, p99 and maximum elapsed Go time as percentages of that block's duration at 48 kHz, and the number and percentage strictly over budget. Compare rows with the same size and state. No rows means the breakdown is unavailable.

The p99 estimate uses upper bounds one percentage point apart through 100% and five points apart through 200%, capped at the observed maximum. Above that range it reports the maximum. Fewer than 100 observations also give the maximum. CPU times remain separate. A processing overrun alone does not establish an XRUN or measure round-trip latency.

### Reading a dropout

For each retained marker in v5/v6, the summary lists candidate incidents on the same stream, nearest first. The window includes both endpoints and defaults to 2000 ms (1–60000 ms). A marker timestamps the key press. Histories that overlap can show the same incident more than once. Use the session tables for totals.

- `processing_overrun` flags work longer than the observed block budget. `long_interval` flags a start interval at least twice the previous block duration. Check whether the output was muted or switching. The follow-up hint considers unmuted incidents only.
- An incomplete window may have lost earlier incidents. An empty complete window means no retained incident met those thresholds. Neither result rules out an audible gap.
- With node samples, each marker shows the entire sampling interval containing the key press and its ERR change. The interval may extend outside the lookback. Missing coverage or a reset gives a dash.

- Compare requested frames, negotiated IN/OUT periods and observed frame ranges separately. The overall p99 includes successful muted blocks. v5 and v6 split steady load by the actual output mute state. v6 also splits pending transitions, including the final fade block and muted aborts. These rows describe the same callbacks as the aggregate rows. A dash means unavailable. Legacy reports keep their original aggregates.
- `Go_over` counts processing beyond the observed block duration at 48 kHz. `gap_over` counts starts more than the **previous** block duration apart, attributed to the arriving block. Empty or failed blocks and restarts break the interval chain. Neither count measures XRUNs or latency.
- In Library mode, compare the admission decision, actual transition load and restart result separately. `to_fade_ms` and `to_applied_ms` estimate times from request to fade start and completion at block resolution. `restart_ms` measures a stopped restart.
- v5 and v6 retain the last 64 blocks with a processing overrun or start interval at least twice the previous block duration. `between_ms` runs from the previous processing end to this start. The last 64 audible markers are retained independently. Overwrite counts cover the whole session, including restarts. All times use the same origin at `started_at`.

### Optional node samples

After playback, supply an anonymized JSON array of 1–4096 samples, up to 1 MiB. Use only integer fields. Assign each node a local alias from 1 to 64. Convert timestamps to nonnegative milliseconds from the report's `started_at`, strictly increasing for each alias. Use cumulative nonnegative ERR counts. FretTTY does not run pw-top or store node data in the capture.

```json
[
  {"at_ms": 0, "node": 1, "err": 7},
  {"at_ms": 1000, "node": 1, "err": 8}
]
```

For each node the table covers `(from_ms, to_ms]`. Compare `ERR_delta`, retained incident starts and audible marks independently. The first sample and counter resets have unknown deltas. Counts are unknown for missing or overwritten history and intervals extending beyond capture. [PipeWire pw-top](https://docs.pipewire.org/page_man_pw-top_1.html) combines XRUNs and other errors in ERR. A matching time alone cannot establish a cause.

### CPU time and scheduling

With `--diagnostics`, each successful nonempty callback also samples the Linux thread CPU clock. The fixed-session comparison and the library summary show these measurements separately for each group.

- `CPU_samples` counts valid pairs. `over_half` counts those taking more than half the observed block duration in wall time, including overruns. `low_CPU_over` counts wall-time overruns that used less than half the block duration on CPU.
- `CPU_at_max_ms` and `off_CPU_at_max_ms` split the **same** longest wall-time block into CPU and remaining time. Remaining time includes measurement overhead and possible scheduling delays. It cannot identify the cause or establish an XRUN.
- `scheduler` shows the policy observed at that peak, with nice or real-time priority where applicable. Missing data is shown as a dash. Older reports remain readable. Use the updated reader for files with the optional `thread` object.

The default Linux scheduler request is unchanged. For an explicitly configured real-time audio system only, `FRETTY_AUDIO_RT=1` asks miniaudio for real-time priority on the live duplex worker. It does not change the device period. The pinned backend requests the maximum FIFO priority by default, which can starve other work, including the audio server. It retries with normal scheduling on permission denial. Check the actual policy in diagnostics. Leave the variable unset for ordinary playback. Do not run FretTTY as root.

## Synthetic tests

Run from the source root on the same host with fixed Go version, block size and iterations. Avoid race instrumentation for timing.

```sh
export GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0
go test -v -count=1 -run '^Test(NAM|Rig|RigEffects)Budget$' ./internal/audio
go test -run '^$' -bench 'Benchmark(SwitchGapless|TransitionAdmission)$' -benchmem ./internal/audio
go test -v -count=1 -cpu=1 -run '^TestXSTDWaveNet$' -bench '^BenchmarkXSTD128$' ./internal/wavenet
```

The xSTD test compares the mixed 6/15-tap layout against the pinned Go engine on AVX2 systems. Its benchmark uses synthetic weights and measures 128 frames of inference after prewarming. It excludes callback processing and oversampling. The AVX2 benchmark skips when unavailable.

Use FRETTY_LONG_BUDGET=1 for the longest IR. Report p99, maximum, overruns and allocations. Admission counts measure acceptance, not callback cost. See [historical measurements](records.md).

## Optional comparisons

Use only authorized local files with [the pinned oracle](architecture.md#reference-waveforms). Supply absolute paths. Core and its example model are MIT upstream materials. The separate optilude AmpSim Princeton Deluxe V10 T9 B2 full rig is from an MIT repository. Neither external model is bundled.

```sh
make check-nam-core NAM_RENDER="$render" NAM_CORE="$core"
make check-nam-rig NAM_RENDER="$render" NAM_RIG="$rig"
```

`check-nam-rig` requires the [pinned Princeton capture](history-architecture.md#キャビネット込みの実モデル) and the Core v0.6.2 `render` executable. It runs two independent comparisons on the same synthetic DI. Check for both passing subtests and their error measurements.

| Subtest | Core argument | Go size |
|---|---|---|
| `TestFullRig/smallest` | `--slim 0` | `smallest` |
| `TestFullRig/full` | `--slim 1` | `full` |

Without the external files, normal tests skip `TestFullRig`. The offline `TestRigSizeSelection` checks the size mapping using bundled fixtures. The tagged SIMD tests in `make check-a2` also run independently of the external comparison.

To compare 1×, 2× and 4× without a Core install, run the following with the same authorized Princeton capture. Omit `-args -rig "$rig"` to use the bundled synthetic model. The test checks the model hash, aligns fixed delays and reports loudness, true peak, recommended attenuation and the untrimmed relative RMS difference on the extended riff. Separate steady tones measure the folded third harmonic after 1,024 warmup samples.

```sh
export GOWORK=off GOTOOLCHAIN=local
CGO_ENABLED=0 go test -count=1 -v ./internal/nam -run '^TestNAMFactors$' -args -rig "$rig"
```

## A2 SIMD setup

The Linux+cgo A2 targets use [nam-a2-engine 2.1.0](https://github.com/tone-3000/nam-a2-engine/tree/69e58b70d9c1bbc76befe88be1ecf23bf3603db3) under `third_party/nam-a2-engine`. `make install` requires this engine. `make install-go`, `make install-offline`, `make build`, `make build-audio` and CI work without it. No Make target downloads the engine.

A full upstream checkout includes example captures and reference audio. To fetch only the SIMD sources and licensing files in a fresh checkout, use Git with `clone --revision` support from the FretTTY root.

```sh
engine=third_party/nam-a2-engine
git submodule init -- "$engine"
git clone --no-checkout --filter=blob:none --depth=1 --revision="$(git rev-parse ":$engine")" \
  "$(git config --get "submodule.$engine.url")" "$engine"
git -C "$engine" sparse-checkout set --no-cone /LICENSE /NOTICE /VERSION /engines/simd/
git -C "$engine" checkout --detach HEAD
git submodule absorbgitdirs -- "$engine"
```

For a full checkout including the upstream fixtures, use `git submodule update --init -- third_party/nam-a2-engine` instead. To use an existing local checkout, set `NAM_A2` to its absolute root path. After setup, run `make install` or use these development targets.

```sh
make check-a2
make bench-a2
make build-a2
```

Each target checks [the pinned hashes](../internal/nam/testdata/a2-simd.sha256) before compilation. The benchmark compares Go and SIMD using synthetic models. It requires a supported SIMD instruction set. Independent Core verification is separate. The build writes `bin/fretty-a2` with the upstream LICENSE and NOTICE alongside it and leaves `bin/fretty` unchanged.

Both A2 variants process up to 256 frames per C kernel call. Short blocks run immediately, and larger blocks split inside the same cgo call. This does not change the device period or add buffering latency. Compared with the upstream 64-frame setting, each instance reserves an extra 55.5 KiB (Lite) or 145.5 KiB (Full) for history and scratch space.

To compare A2 revisions, run the following from each checkout with the same engine, CPU and toolchain. Compare the SIMD rows across revisions. The Go rows in `make bench-a2` measure a separate backend.

```sh
export GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=1
make verify-a2
CGO_CPPFLAGS="-I$PWD/third_party/nam-a2-engine/engines/simd" \
  go test -tags a2simd -run '^$' -bench '^BenchmarkA2$/././^SIMD$' \
  -benchmem -benchtime=4000x -cpu=1 -count=8 ./internal/nam
```
