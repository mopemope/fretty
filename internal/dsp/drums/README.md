# Rock drum samples

The three embedded hits come from Audizer's [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) packs. Each archive includes the licence in `LICENSE.txt`. Only the selected mono hits ship with FretTTY.

| Embedded file | Audizer pack and original hit | Original WAV SHA-256 |
|---|---|---|
| kick.wav, 460 ms | [Acoustic Kicks](https://audizer.com/free-drum-kits/acoustic-kicks/) · Dirtiest 20 (hard) | `f22a2981ff574d2e71e4e6b7bced30e1fdcaaa04e8026c8bd791d9317ebe5eb3` |
| snare.wav, 480 ms | [Acoustic Snares](https://audizer.com/free-drum-kits/acoustic-snares/) · Dirty 14 Rimshot (hard) | `9664901bc5ee9b1f3064f27d1ac65988be6c00cd0fca24775090c760e0190959` |
| hat.wav, 120 ms | [Big Rusty](https://audizer.com/free-drum-kits/big-rusty/) · Closed Hat (medium) | `da7987c20082b8ebd2cbe8a2a19dfe635f11a80f2d31a1f18db7df189c2cf081` |

The two Acoustic packs use Audizer's Album mix. Their licences credit Karoryfer Samples (Big Rusty, Unruly, Swirly and Gogodze Phu Vol II) and Versilian Studios (Virtuosity Drums, performed by Austin McMahon, and the Versilian Community Sample Library) at the pack level. The hat comes from the Punchy mix of [Big Rusty Drums by Karoryfer Samples](https://shop.karoryfer.com/pages/free-big-rusty-drums).

## Source archives

- [Acoustic Kicks](https://audizer.com/sample-packs/acoustic-kicks-wav.zip) · SHA-256 `3a8f6d44a861914c6d9862e560149c1d685aad867c32e9a25d1d359614af7cf1`
- [Acoustic Snares](https://audizer.com/sample-packs/acoustic-snares-wav.zip) · SHA-256 `76f3f68e7458154cdf9b43c3ac646bc468efdba128fb1a79d5d9e91eed4d7474`
- [Big Rusty](https://audizer.com/sample-packs/big-rusty-wav.zip) · SHA-256 `f27eea5295e25bd9ae0bd5895b71514902cd0ba6294f6066951614380705253d`

## Preparation

The 20-inch kick has a strong low end around 60 Hz. The 14-inch rimshot combines a distinct stick attack with a lower body around 160 Hz. Each recording was downmixed to mono at 48 kHz, peak normalized, trimmed with a 20 ms linear fade at the end and saved as 16-bit PCM. Starting 40 ms into the kick, the amplitude envelope halves every 60 ms to limit overlap at fast tempos.

Before playback, FretTTY reinforces the recorded rimshot with a synthesized head that drops from 265 to 185 Hz and two short resonances near 900 Hz. Each of the five [kit voicings](../../../docs/playing.md#choose-a-drum-pattern) cycles through three tunings per instrument (0, −12 and +9 cents). Light and ghost strokes use less drive, less treble and a shorter decay. The [mixer](../drums.go) applies per-instrument levels, stroke dynamics and pattern trims. No runtime downloads are needed.
