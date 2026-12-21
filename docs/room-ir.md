# Room and reverb IRs

In the [library](rig.md) add a WAV with +, select the stage with ←/→ and press z. Choose 1 Room, 2 Reverb, 3 Cab or 0 unspecified. Esc cancels. New IRs start unspecified. Replacement retains the role.

At 48 kHz, room and reverb allow 96,000 samples per channel. Cab and unspecified allow 4,096. The WAV file limit is 1 MiB. Role selection verifies hash, format and length before committing. Save, preview and apply check placement and total memory. Put stereo WAV last in a serial Rig. For a merged chain use a post stage, for example

```json
{"id":"hall","branch":"post","kind":"ir","role":"room","file":"../irs.local/hall.wav","mix":0.2}
```

## Convolution

Cab and unspecified IRs with at least 384 samples per channel can use the same partitioned FFT as Room and Reverb. The first 128 samples use direct convolution so the FFT adds no delay. Pure delays stay direct to preserve exact silence around the delayed sample. Automatic branch alignment measures the full impulse response before this optimization.

Room and Reverb have first priority within the 8 MiB per-Rig budget for partitioned processing. The Rig then considers Cabs of 512 samples or more, followed by those with 384–511 samples, in stage order within each group. If a Cab stage does not fit, it keeps direct convolution. A mono IR after a stereo merge needs two independent histories.

See [historical convolution benchmarks](history-room-ir.md).
