---
name: amp-dsp-regression
description: Serial Rig, Cab IR, WAV, FIR, Gate, EQ, Mix and gain correction waveform and history regressions. Exclude isolated NAM compatibility.
---

## Define the expected signal

Inspect [chain](../../../internal/dsp/chain.go) and [signal chain](../../../docs/architecture.md#signal-chain). Start with a failing synthetic input and justify tolerance before measuring. Never loosen it to fit results.

- [TestFIR and TestWave](../../../internal/dsp/ir_test.go) check taps, delay and decay using impulse then silence. Check WAV length boundaries, padding, nonfinite values, format and rate rejection.
- [TestGateEnvelope and TestEQResponse](../../../internal/dsp/effects_test.go) use stepped input for hysteresis, hold and release and steady sine RMS ratios in dB after transients. Check finite updates and run TestConcurrentEffects with race detection.
- TestRigMixAndPosition and TestCorrection distinguish PRE and POST across nonlinear processing. Test Mix 0, intermediate and 1. Zero still applies output gain. Stage bypass skips it. Check calibration signs, missing metadata and output calibration versus normalization exclusion.
- Compare independent identical states whole and split including tails. Align edits by sample. Stage bypass clears FIR and EQ tails and advances NAM with silence. Distinguish global dry. Check [TestRigBypassDoesNotReplayDelayedAudio and TestRigRoute](../../../internal/audio/rig_test.go) for return and fault behavior.

Iterate with `CGO_ENABLED=0 go test -count=1 ./internal/dsp ./internal/audio`. Report input, splits, maximum error or response and unverified listening results.

Follow [verification](../../../AGENTS.md#verification). Separate synthetic results, external comparisons and hardware observations.
