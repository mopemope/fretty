package audio

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Keep affinity changes local to the offline probe. Never return a thread
// with a restricted mask to the runtime if restoration fails.
func measureDoubleFade(ctx context.Context, run func() (bool, error)) (bool, error) {
	if ctx.Err() != nil {
		return false, nil
	}
	before := cpuTicks()
	if len(before) < 2 {
		return run()
	}
	select {
	case <-ctx.Done():
		return false, nil
	case <-time.After(100 * time.Millisecond):
	}
	idle := idleShares(before, cpuTicks())
	var pass bool
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		release := pinProbe(idle)
		defer release()
		if ctx.Err() == nil {
			pass, err = run()
		}
	}()
	<-done
	return pass, err
}

// Run on a dedicated goroutine. If the old mask becomes unavailable
// (e.g. CPU hotplug), exit locked so Go discards the OS thread.
func pinProbe(idle map[int]float64) func() {
	runtime.LockOSThread()
	var original unix.CPUSet
	if unix.SchedGetaffinity(0, &original) != nil || original.Count() < 2 {
		return runtime.UnlockOSThread
	}
	target := probeCPUs(idle, original, coreID)
	if target == original {
		return runtime.UnlockOSThread
	}
	if unix.SchedSetaffinity(0, &target) != nil {
		return runtime.UnlockOSThread
	}
	return func() {
		// Linux can silently intersect the requested mask with a
		// changed cpuset. Verify the effective mask before reuse.
		var restored unix.CPUSet
		if unix.SchedSetaffinity(0, &original) == nil &&
			unix.SchedGetaffinity(0, &restored) == nil && restored == original {
			runtime.UnlockOSThread()
		}
	}
}

type probeTicks struct{ idle, total uint64 }

func cpuTicks() map[int]probeTicks {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return nil
	}
	return parseTicks(string(b))
}

func parseTicks(data string) map[int]probeTicks {
	out := make(map[int]probeTicks)
	for line := range strings.SplitSeq(data, "\n") {
		if !strings.HasPrefix(line, "cpu") {
			break
		}
		f := strings.Fields(line)
		if len(f) < 9 {
			continue
		}
		id, err := strconv.Atoi(f[0][3:])
		if err != nil || id < 0 {
			continue
		}
		// Guest time is already included in user and nice.
		var t probeTicks
		for i, field := range f[1:9] {
			v, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return nil
			}
			t.total += v
			if i == 3 {
				t.idle = v
			}
		}
		out[id] = t
	}
	return out
}

func idleShares(before, after map[int]probeTicks) map[int]float64 {
	idle := make(map[int]float64)
	for id, a := range after {
		b, ok := before[id]
		if !ok || a.total <= b.total || a.idle < b.idle {
			continue
		}
		total, free := a.total-b.total, a.idle-b.idle
		if free <= total {
			idle[id] = float64(free) / float64(total)
		}
	}
	return idle
}

func coreID(cpu int) string {
	b, _ := os.ReadFile("/sys/devices/system/cpu/cpu" + strconv.Itoa(cpu) + "/topology/thread_siblings_list")
	return strings.TrimSpace(string(b))
}

// Prefer CPUs with at least half their time idle during the sample.
// A saturated SMT sibling can still compete outside our allowed mask.
// This hint never decides admission. The full wall-time test still runs.
func probeCPUs(idle map[int]float64, allowed unix.CPUSet, core func(int) string) unix.CPUSet {
	group := make(map[int]string)
	saturated := make(map[string]bool)
	for cpu, share := range idle {
		id := core(cpu)
		if id == "" {
			return allowed
		}
		group[cpu] = id
		if share == 0 {
			saturated[id] = true
		}
	}
	// Keep a second physical core available for migration when the
	// sample would otherwise pin the entire probe to one busy core.
	var candidates, available unix.CPUSet
	first := ""
	multiple := false
	for cpu, share := range idle {
		id := group[cpu]
		if !allowed.IsSet(cpu) || saturated[id] {
			continue
		}
		available.Set(cpu)
		if share >= .5 {
			candidates.Set(cpu)
			if first == "" {
				first = id
			}
			if id != first {
				multiple = true
			}
		}
	}
	if multiple {
		return candidates
	}
	if available.Count() != 0 {
		return available
	}
	return allowed
}
