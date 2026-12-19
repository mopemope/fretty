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

func (l *threadLoad) observe(start, end, elapsed, peak, period time.Duration) {
	if elapsed > peak {
		l.Peak = peakThread{}
	}
	if start < 0 || end < start || end-start > elapsed {
		return
	}
	cpu := end - start
	l.Samples++
	if elapsed > period/2 {
		l.OverHalf++
	}
	if elapsed > period && cpu < period/2 {
		l.LowCPUOver++
	}
	if elapsed > peak {
		l.Peak.CPU = cpu
		l.Peak.Policy, l.Peak.Priority = threadPolicy()
	}
}
