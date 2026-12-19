# Diagnostics and benchmarks

## Saved diagnostics

Use `bin/fretty diagnostics compare a.json b.json` for two or more fixed sessions (v1–v3). Use `bin/fretty diagnostics summary session.json` for a v4 live library session. Append `--diagnostics PATH` last to a [hardware run](../README.md#play-through-your-own-hardware) using a fresh path outside the library.

Separate requested frames, negotiated periods and observed sizes. Approximate Go p99 includes muted successful blocks. Execution overruns and late starts are separate signals. Neither counts XRUNs. Treat missing measurements as unknown. For v4 inspect normal load, admission, transitions and restart outcomes separately. Compare audible gaps with changes in per-node pw-top ERR over the unmuted interval. ERR includes other errors too.

## Synthetic tests

Run from the source root on the same host with fixed Go version, block size and iterations. Avoid race instrumentation for timing.

```sh
export GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0
go test -v -count=1 -run '^Test(NAM|Rig|RigEffects)Budget$' ./internal/audio
go test -run '^$' -bench 'Benchmark(SwitchGapless|TransitionAdmission)$' -benchmem ./internal/audio
```

Use FRETTY_LONG_BUDGET=1 for the longest IR. Report p99, maximum, overruns and allocations. Admission counts measure acceptance, not callback cost. See [historical measurements](records.md).

## Optional comparisons

Use only authorized local files with [the pinned oracle](architecture.md#reference-waveforms). Supply absolute paths. Core and its example model are MIT upstream materials. The separate optilude AmpSim Princeton Deluxe V10 T9 B2 full rig is from an MIT repository. Neither external model is bundled.

```sh
make check-nam-core NAM_RENDER="$render" NAM_CORE="$core"
make check-nam-rig NAM_RENDER="$render" NAM_RIG="$rig"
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
