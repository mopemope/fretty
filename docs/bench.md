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

For optional Linux+cgo A2 use `make bench-a2 NAM_A2="$engine"` with a local nam-a2-engine directory matching [these hashes](../internal/nam/testdata/a2-simd.sha256). Use check-a2 before build-a2. The latter writes a separate fretty-a2 binary and copies upstream LICENSE and NOTICE. SIMD comparison is distinct from independent Core verification.
