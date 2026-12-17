---
name: amp-nam-oracle
description: NAM loading, size selection, inference, compatibility and reference waveforms. Exclude documentation and static screens.
---

## Independent reference

Start with [nam.go](../../../internal/dsp/nam.go) and [oracle tests](../../../internal/nam/oracle_test.go). Use bundled synthetic DI, model and independent render by default. No Core installation or downloads.

- [TestSizes](../../../internal/dsp/nam_test.go) and [TestCheckNAM](../../../internal/dsp/nam_file_test.go) construct default, smallest and full separately. Reject smallest on fixed models. Distinguish zero from missing metadata. Synthetic success cannot establish real A2 support.
- Verify [conditions](../../../docs/architecture.md#reference-waveforms), Core version, provenance, terms, hashes, activation, rate, reset, gain, block sizes and preset error bounds. Compare length, finiteness, maximum absolute error, RMSE and split invariance including tails. Only independent official Core renders are reference waveforms. Never generate expectations from Go or tune limits to pass.
- Only for compatibility or tolerance changes use authorized local assets with [check-nam-core and check-nam-rig](../../../docs/bench.md#optional-comparisons). Never silently convert unsupported formats or rates. Report skipped external checks and limit claims to tested formats.

Follow [verification](../../../AGENTS.md#verification). Separate synthetic results, external comparisons and hardware observations.
