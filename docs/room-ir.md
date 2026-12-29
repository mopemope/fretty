# Room and reverb IRs

In the [library](rig.md) add a WAV with +, select the stage with ←/→ and press z. Choose 1 Room, 2 Reverb, 3 Cab or 0 unspecified. Esc cancels. New IRs start unspecified. Replacement retains the role.

At 48 kHz, room and reverb allow 96,000 samples per channel. Cab and unspecified allow 4,096. The WAV file limit is 1 MiB. Role selection verifies hash, format and length before committing. Save, preview and apply check placement and total memory. Put stereo WAV last in a serial Rig. For a merged chain use a post stage, for example

```json
{"id":"hall","branch":"post","kind":"ir","role":"room","file":"../irs.local/hall.wav","mix":0.2}
```

## Convolution

Cab and unspecified IRs with at least 384 samples per channel can use the same partitioned FFT as Room and Reverb. The first 128 samples use direct convolution so the FFT adds no delay. Pure delays stay direct to preserve exact silence around the delayed sample. Automatic branch alignment measures the full impulse response before this optimization.

Room and Reverb have first priority within the 8 MiB per-Rig budget for partitioned processing. The Rig then considers Cabs of 512 samples or more, followed by those with 384–511 samples, in stage order within each group. If a Cab stage does not fit, it keeps direct convolution. A mono IR after a stereo merge needs two independent histories.

For Room or Reverb at 16,384 samples or more, late partitions normally use 512-sample hops. With two processing channels and at least 65,536 samples per channel, they use 1,024-sample hops when memory permits. The right channel starts its late FFT with 512 silent samples already in the work buffer. This alternates the late transforms between channels every 512 samples without shifting either output. Reset restores that schedule.

The first 128 samples stay direct. Smaller 128-sample partitions cover the rest of the first late hop. All FFT sums are spread over 64-frame chunks. If the extra storage for the pair does not fit after reserving the original Room and Cab layouts, the stage falls back to 512-sample late hops or uniform 128-sample hops.

On amd64 with AVX2, the FFT tail multiplies and accumulates two complex bins at a time. The portable Go version uses the same partition order. [TestSpectrumSum](../internal/dsp/room_test.go) checks agreement, including the final unpaired bin.

The offline Linux [BenchmarkRoomTiming](../internal/audio/room_linux_test.go) measures elapsed time and thread CPU time on the same blocks during a synthetic stereo overlap. It reports late FFT blocks separately and fails on an unexpected mute or processing error. Run it with a fixed block count to compare trials.

```sh
GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0 go test -cpu=1 -run '^$' -bench '^BenchmarkRoomTiming$' -benchtime=2000x -count=3 -benchmem ./internal/audio
```

See [historical convolution benchmarks](history-room-ir.md).
