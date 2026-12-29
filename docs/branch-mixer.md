# Branch mixer

Assign both branches in the [library](rig.md), then press c. Select rows with ↑/↓, switch sides with Tab and edit with ←/→. Use −/+ for steps of ten or 48 delay samples. Press 0 to reset all, Esc to cancel or Enter to commit one undoable change.

Delay the earlier side by 0–4800 samples (48 per ms). Solo isolates a branch unless both are soloed. Invert flips polarity. Linear pan runs from −100 to 100 with half amplitude per side at center. Spread scales the difference signal from zero to double while preserving the mean. Positive balance attenuates left and negative attenuates right. Check for increased peaks.

Auto Align estimates delay at preparation. Manual delay and single solo take priority. Weak or ambiguous correlation, long tails and Room/Reverb can skip correction. Inspect added delays with rig check. Estimates are recomputed on load. See [measurement conditions](history-branch-mixer.md).

## Check mono compatibility

In the mixer, choose L or R with **Tab**. Press **c** for the built-in riff or **d** for a DI previously chosen with `fretty recording select-di`. Mute first in a live session. This local check opens no device. The selection lasts 30 minutes and is shared with [MCP sessions that have DI access](tone.md#compare-on-my-playing). Use `fretty recording clear-di` to revoke it.

The first row is your current edit. The next three toggle Auto Align, the selected side's polarity, then both. All rows use the same input, the whole draft at 1× and the displayed delay tempo. Compare LUFS, L/R correlation and **Mono dB**, the RMS of (L+R)/2 relative to stereo RMS. Identical channels give 0 dB. Exact cancellation gives −Inf. A dash means the value is unavailable. Check the added L/R samples and clip count below the selected row. Zero added samples can also mean alignment was skipped.

Press **b** to inspect six frequency bands for the selected row. Use ↑/↓ to compare the same bands across candidates and **b** to return. The deepest loss is marked when it rounds to at least 0.1 dB. For example, a 12-sample difference can cancel a 2 kHz tone even when strong bass keeps the overall loss small.

The check groups 2048-point Hann spectra at 50% overlap by bin frequency. Each band compares the power of the mono fold with the mean power of the two channels in that band. A dash excludes bands more than 60 dB below the total stereo power, or silence. These are band averages over the take. A narrow notch can be deeper.

Use ↑/↓ to inspect a row. **Enter** copies its controls to the mixer. Press **Enter** again to commit one undoable change. **Esc** leaves the check without adopting a row, even while measuring. No polarity or delay is chosen automatically.
