//go:build cgo

package audio

import (
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// malgo calls Data from native code, pinned to that thread for the
// callback. The thread clock excludes time spent off CPU.
func threadCPU() time.Duration {
	var ts unix.Timespec
	if unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &ts) != nil {
		return -1
	}
	return time.Duration(ts.Nano())
}

// Only query the scheduler when a block establishes a new wall-time
// maximum. Use caller-owned storage instead of allocating a SchedAttr.
func threadPolicy() (string, int32) {
	var attr unix.SchedAttr
	_, _, err := unix.RawSyscall6(unix.SYS_SCHED_GETATTR, 0, uintptr(unsafe.Pointer(&attr)), unix.SizeofSchedAttr, 0, 0, 0)
	if err == 0 {
		switch attr.Policy {
		case unix.SCHED_NORMAL:
			return "other", attr.Nice
		case unix.SCHED_BATCH:
			return "batch", attr.Nice
		case unix.SCHED_IDLE:
			return "idle", 0
		case unix.SCHED_FIFO:
			return "fifo", int32(attr.Priority)
		case unix.SCHED_RR:
			return "rr", int32(attr.Priority)
		case unix.SCHED_DEADLINE:
			return "deadline", 0
		}
	}
	return "unknown", 0
}

// A block can set both a state peak and a session or transition peak.
// Validate its CPU pair once and query the scheduler at most once.
type threadSample struct {
	elapsed, period time.Duration
	peak            peakThread
}

func sampleThread(start, end, elapsed, period time.Duration) threadSample {
	cpu := time.Duration(-1)
	if start >= 0 && end >= start && end-start <= elapsed {
		cpu = end - start
	}
	return threadSample{elapsed, period, peakThread{CPU: cpu}}
}

func (l *threadLoad) observe(sample *threadSample, peak time.Duration) {
	if sample.elapsed > peak {
		l.Peak = peakThread{}
	}
	if sample.peak.CPU < 0 {
		return
	}
	l.Samples++
	if sample.elapsed > sample.period/2 {
		l.OverHalf++
	}
	if sample.elapsed > sample.period && sample.peak.CPU < sample.period/2 {
		l.LowCPUOver++
	}
	if sample.elapsed > peak {
		if sample.peak.Policy == "" {
			sample.peak.Policy, sample.peak.Priority = threadPolicy()
		}
		l.Peak = sample.peak
	}
}
