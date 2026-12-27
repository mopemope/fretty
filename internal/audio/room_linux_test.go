package audio

import (
	"runtime"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Measure the same unmuted overlap blocks on both clocks. A slow wall
// sample alone cannot distinguish CPU cost from time off the processor.
// These clocks and the phase accounting belong only to this offline probe.
func BenchmarkRoomTiming(b *testing.B) {
	rig := roomRig(b, 96000, 1)
	for _, n := range []int{64, 128, 256} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			a, next := prepared(b, rig), prepared(b, rig)
			next.SetGains(-3, -6)
			o := overlapFixture(b, a, next, n)
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			cpu := func() time.Duration {
				var ts unix.Timespec
				if err := unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &ts); err != nil {
					b.Fatal(err)
				}
				return time.Duration(ts.Nano())
			}
			for range 32 {
				if !o.process(n) {
					b.Fatal("warmup fault or mute")
				}
			}
			wall, used := make([]time.Duration, b.N), make([]time.Duration, b.N)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range wall {
				before := cpu()
				start := time.Now()
				ok := o.process(n)
				wall[i] = time.Since(start)
				used[i] = cpu() - before
				if !ok {
					b.Fatal("fault or mute", i)
				}
			}
			b.StopTimer()
			period := time.Second * time.Duration(n) / 48000
			for name, samples := range map[string][]time.Duration{"cpu": used, "wall": wall} {
				// Warmup ends exactly at a late FFT boundary.
				var late []time.Duration
				for i, d := range samples {
					if (i+1)*n%512 == 0 {
						late = append(late, d)
					}
				}
				if len(late) > 0 {
					p99, _, _ := overlapStats(late, period)
					b.ReportMetric(float64(p99), "ns/"+name+"-late-p99")
				}
				p99, peak, over := overlapStats(samples, period)
				b.ReportMetric(float64(p99), "ns/"+name+"-p99")
				b.ReportMetric(float64(peak), "ns/"+name+"-max")
				b.ReportMetric(float64(over), name+"-overruns")
			}
		})
	}
}
