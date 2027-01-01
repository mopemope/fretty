# Rock drum samples

[Big Rusty Drums by Karoryfer Samples](https://shop.karoryfer.com/pages/free-big-rusty-drums), [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/). We used the [Audizer Big Rusty](https://audizer.com/free-drum-kits/big-rusty/) Punchy mix for its acoustic rock sound and separate stick hits. The [download](https://audizer.com/sample-packs/big-rusty-wav.zip) includes a LICENSE.txt confirming CC0 for the samples.

Archive SHA-256 `f27eea5295e25bd9ae0bd5895b71514902cd0ba6294f6066951614380705253d`

| Original Big Rusty hit | Original WAV SHA-256 | Embedded mono WAV |
|---|---|---|
| Kick (hard) | `3a1b796a1e1bd24c5e2500a12b6216885a8660ebaf164a81a6cf74f0366a52c1` | kick.wav, 460 ms |
| Snare (hard) | `a7fabfb4bb6e1bff494be4d6cb3a81559de3473fc340b3f013854c9aec7e3ffa` | snare.wav, 480 ms |
| Closed Hat (medium) | `da7987c20082b8ebd2cbe8a2a19dfe635f11a80f2d31a1f18db7df189c2cf081` | hat.wav, 120 ms |

Each recording was downmixed to mono at 48 kHz, peak normalized, shortened with a 20 ms linear fade at the end and saved as 16-bit PCM. FretTTY prepares five [kit voicings](../../../docs/playing.md#choose-a-drum-pattern) from these three hits. Each instrument cycles through three tunings (0, −12 and +9 cents relative to the kit). FretTTY prepares accented, light and ghost strokes from each tuning before playback. Softer strokes use less drive, less treble and a shorter decay. Blending some of the clean attack into the soft-clipped signal preserves detail at the same peak. The [mixer](../drums.go) applies per-instrument levels, stroke dynamics and pattern trims. The WAV files stay unchanged. No runtime downloads are needed.
