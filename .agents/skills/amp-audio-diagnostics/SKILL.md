---
name: amp-audio-diagnostics
description: Dropouts, XRUNs, diagnostics JSON, callback load and Gapless budget. Exclude static displays and waveform-only checks.
---

## Choose evidence

Use [saved diagnostics](../../../docs/bench.md#saved-diagnostics) first. Compare two or more fixed v1–v3 reports separately from v4 library summaries. Keep missing data distinct from zero and omit identifiers, private paths and assets. Separate admission, actual transition and restart. For [hardware](../../../README.md#play-through-your-own-hardware) stop at planning without fresh permission. Hold route, input gain and performance fixed. Vary one condition and log changes in unmuted per-node pw-top ERR separately from audible gaps.

Distinguish [capture](../../../internal/audio/diagnostics_linux.go) and [comparison](../../../internal/diagnostics/compare.go). Separate requested frames, effective periods and observed blocks. Approximate Go p99 includes muted successful blocks. Start intervals and processing overruns measure neither XRUNs nor latency. Do not infer b/t segments from aggregate or incomplete history.

## Checks

Use TestCompare for display. Add Linux+cgo TestDiagnosticsCompare round trips for formats and compatibility, TestDiagnosticsClock and TestDiagnosticsAllocs for collection. Follow [synthetic tests](../../../docs/bench.md#synthetic-tests) with identical environment, no race timing. BenchmarkSwitch measures manual bypass. BenchmarkSwitchGapless measures single and dual load. BenchmarkTransitionAdmission counts accepted probes. Use TestTransitionBudget for deterministic boundaries. Never gate CI on load or extrapolate zero allocations or Null results to hardware.

Follow [verification](../../../AGENTS.md#verification). Separate synthetic results, external comparisons and hardware observations.
