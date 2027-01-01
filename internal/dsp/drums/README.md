# Rock drum samples

The three embedded hits come from Audizer's [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) packs. Each archive includes the licence in `LICENSE.txt`. Only the selected mono hits ship with FretTTY.

| Embedded file | Audizer pack and original hit | Original WAV SHA-256 |
|---|---|---|
| kick.wav, 460 ms | [Acoustic Kicks](https://audizer.com/free-drum-kits/acoustic-kicks/) · Dirtiest 20 (hard) | `f22a2981ff574d2e71e4e6b7bced30e1fdcaaa04e8026c8bd791d9317ebe5eb3` |
| snare.wav, 480 ms | [Acoustic Snares](https://audizer.com/free-drum-kits/acoustic-snares/) · Dirty 14 (hard) | `074d5a562e1c19d9bf7c7a58faa5e1c10c34ae483953962b124ed08f5ae8393c` |
| hat.wav, 120 ms | [Acoustic Hi-Hats](https://audizer.com/free-drum-kits/acoustic-hats/) · Seventies Closed (hard) | `ad25edb33216d0506597e56930f92db89316e555d90257d16d70ea5a88880c77` |

All three packs use Audizer's Album mix. The pack licences credit Karoryfer Samples (Big Rusty, Unruly, Swirly and Gogodze Phu Vol II) and Versilian Studios (Virtuosity Drums, performed by Austin McMahon). The kick and snare packs also credit the Versilian Community Sample Library.

## Source archives

- [Acoustic Kicks](https://audizer.com/sample-packs/acoustic-kicks-wav.zip) · SHA-256 `3a8f6d44a861914c6d9862e560149c1d685aad867c32e9a25d1d359614af7cf1`
- [Acoustic Snares](https://audizer.com/sample-packs/acoustic-snares-wav.zip) · SHA-256 `76f3f68e7458154cdf9b43c3ac646bc468efdba128fb1a79d5d9e91eed4d7474`
- [Acoustic Hi-Hats](https://audizer.com/sample-packs/acoustic-hats-wav.zip) · SHA-256 `8422dfb8e7ea3dd26856a5cf07e6e95beb2cb23fb8cec9e5ef09179b3b3e90d5`

## Preparation

The 20-inch kick has a strong low end around 60 Hz. Each recording was downmixed to mono at 48 kHz, peak normalized, trimmed with a 20 ms linear fade at the end and saved as 16-bit PCM. Starting 40 ms into the kick, the amplitude envelope halves every 60 ms to limit overlap at fast tempos.

Rock lowers the regular 14-inch snare hit by two semitones to emphasize the body around 140 Hz. The closed hi-hat has a sustained attack, so the mixer uses a lower peak level to keep fast patterns balanced.

Each of the five [kit voicings](../../../docs/playing.md#choose-a-drum-pattern) cycles through three tunings per instrument (0, −12 and +9 cents). Light and ghost strokes use less drive, less treble and a shorter decay. The [mixer](../drums.go) applies per-instrument levels, stroke dynamics and pattern trims. No runtime downloads are needed.
