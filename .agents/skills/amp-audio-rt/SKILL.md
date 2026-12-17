---
name: amp-audio-rt
description: Callback buffers, mute, meters, tuner, click, device lifetime, riff playback and live or stopped Rig changes. Exclude static display and saved reports.
---

## Trace ownership

Follow [route.process](../../../internal/audio/route.go) through [Mono](../../../internal/dsp/mono.go) to output under the [audio contract](../../../docs/architecture.md#audio-contract). Prepare and allocate on the control side. Processing owns history and scratch. Borrow buffers only during calls. No allocation, waits, locks, I/O, logs, UI updates or device operations in application callbacks.

Start muted. Mute before stop, wait for callbacks before release. Advance NAM with zeros while muted. Measure PRE before processing even muted and POST at final output. Copy generation-tagged PRE before overwrite for analysis. Tuner dry retains gain and wet history without click.

## Regression checks

- TestRoute and TestNAMRoute cover tails, stereo equality, sanitizing nonfinite input and latched full-block stereo silence on inference faults. Check TestRouteMeters, TestNAMMeterTaps, TestTuner and TestClickRoute.
- [TestPanel](../../../internal/tui/panel_test.go) protects against unmuting on focus return. Check TestTUIInputEOF, TestRouteConcurrentStop and TestNAMConcurrentStop.
- [Riff comparison](../../../internal/audio/compare_linux.go) precomputes both signals with shared attenuation only above unity. No callback inference. --riff --compare opens real output and requires approval. Exclude diagnostics. TestComparison and TestNullComparison cover sync, reversal and rewind after mute.
- [Rig swaps](../../../internal/audio/transition.go) use separate probes and playback instances. Publish at boundaries and retain both generations until acknowledgement. Reject DSP faults. Fall back to stopped swaps for missing or insufficient budget. Short blocks and overruns during transition require mute and restart. Never auto-resume after mute or focus loss.
- TestTransition covers mixing, faults, allocation and generations. TestLibraryLive covers cancellation and return. Linux+cgo TestNullLibraryRestart and TestNullLibraryLive can succeed via restart. Check verbose streams and acknowledged before claiming a single stream.

AllocsPerRun reports a warmed integer average. Inspect callees for rare allocations and I/O. Report races separately. Use [diagnostics](../amp-audio-diagnostics/SKILL.md) for timing.

Follow [verification](../../../AGENTS.md#verification). Separate synthetic results, external comparisons and hardware observations.
