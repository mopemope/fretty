# Branch mixer

Assign both branches in the [library](rig.md), then press c. Select rows with ↑/↓, switch sides with Tab and edit with ←/→. Use −/+ for steps of ten or 48 delay samples. Press 0 to reset all, Esc to cancel or Enter to commit one undoable change.

Delay the earlier side by 0–4800 samples (48 per ms). Solo isolates a branch unless both are soloed. Invert flips polarity. Linear pan runs from −100 to 100 with half amplitude per side at center. Spread scales the difference signal from zero to double while preserving the mean. Positive balance attenuates left and negative attenuates right. Check for increased peaks.

Auto Align estimates delay at preparation. Manual delay and single solo take priority. Weak or ambiguous correlation, long tails and Room/Reverb can skip correction. Inspect added delays with rig check. Estimates are recomputed on load. See [measurement conditions](history-branch-mixer.md).
