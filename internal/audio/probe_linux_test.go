package audio

import (
	"context"
	"errors"
	"maps"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"
)

func TestProbeIdleShares(t *testing.T) {
	const start = "cpu  9 1 2 4 9 0 0 0\ncpu0 3 2 1 10 0 0 0 0 2 1\ncpu4 0 0 0 2 0 0 0 0\n"
	const end = "cpu0 4 3 2 12 0 0 0 0 3 2\ncpu4 8 0 0 1 0 0 0 0\ncpu5 1 2 3 4 0 0 0 0\nintr 17\n"
	before := parseTicks(start)
	got := idleShares(before, parseTicks(end))
	if !maps.Equal(got, map[int]float64{0: .4}) {
		t.Fatalf("guest time, reset counters or hotplug affected idle shares: %v", got)
	}
	for _, data := range []string{"", start, "cpu0 1 2 3", "cpu0 1 2 3 bad 0 0 0 0"} {
		if got := idleShares(before, parseTicks(data)); len(got) != 0 {
			t.Fatal(got)
		}
	}
}

func TestProbeCPUs(t *testing.T) {
	var allowed, seven unix.CPUSet
	allowed.Set(2)
	allowed.Set(7)
	seven.Set(7)
	// A sibling outside our mask can still compete for the same core.
	core := func(cpu int) string { return map[int]string{1: "a", 2: "a", 7: "b", 9: "c"}[cpu] }
	for _, tc := range []struct {
		idle map[int]float64
		want unix.CPUSet
	}{
		{map[int]float64{1: 0, 2: 1, 7: .9, 9: 1}, seven},
		// If only one core clears the threshold, keep other partial
		// cores available without reintroducing saturated siblings.
		{map[int]float64{2: .49, 7: .5}, allowed},
		{map[int]float64{1: 0, 2: .8, 7: .4}, seven},
		{map[int]float64{1: 1, 2: 1, 7: 1}, allowed},
		{map[int]float64{2: 0, 7: 0}, allowed},
		{map[int]float64{9: 1}, allowed},
		{map[int]float64{3: 1, 7: 1}, allowed},
		{nil, allowed},
	} {
		if got := probeCPUs(tc.idle, allowed, core); got != tc.want {
			t.Fatalf("idle=%v got=%v want=%v", tc.idle, got, tc.want)
		}
	}
}

func TestProbePhysicalCores(t *testing.T) {
	// Two eligible CPUs on the same core do not give the scheduler
	// a second physical core. A saturated sibling is still excluded.
	var allowed, siblings, available unix.CPUSet
	for _, cpu := range []int{1, 2, 7, 9} {
		allowed.Set(cpu)
	}
	siblings.Set(1)
	siblings.Set(2)
	available = siblings
	available.Set(7)
	core := func(cpu int) string { return map[int]string{1: "a", 2: "a", 7: "b", 9: "c", 10: "c"}[cpu] }
	idle := map[int]float64{1: .9, 2: .8, 7: .4, 9: 1, 10: 0}
	if got := probeCPUs(idle, allowed, core); got != available {
		t.Fatalf("expected a second physical core, got %v", got)
	}
	// Once a second core qualifies, exclude the slower fallback CPU.
	idle[10] = .5
	want := siblings
	want.Set(9)
	if got := probeCPUs(idle, allowed, core); got != want {
		t.Fatalf("expected only half-idle CPUs, got %v", got)
	}
}

func TestMeasureDoubleFade(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	pass, err := measureDoubleFade(ctx, func() (bool, error) {
		t.Error("ran canceled probe")
		return true, nil
	})
	if pass || err != nil {
		t.Fatal(pass, err)
	}
	fault := errors.New("probe fault")
	for _, tc := range []struct {
		pass bool
		err  error
	}{{true, nil}, {false, nil}, {false, fault}} {
		calls := 0
		pass, err := measureDoubleFade(t.Context(), func() (bool, error) {
			calls++
			return tc.pass, tc.err
		})
		if calls != 1 || pass != tc.pass || err != tc.err {
			t.Fatalf("calls=%d pass=%t err=%v", calls, pass, err)
		}
	}
}

// Hold an outer lock so all three queries observe the same test thread.
func TestProbeThreadAffinity(t *testing.T) {
	runtime.LockOSThread()
	var before, during, after unix.CPUSet
	if unix.SchedGetaffinity(0, &before) != nil || before.Count() < 2 {
		runtime.UnlockOSThread()
		t.Skip("requires two allowed CPUs and affinity support")
	}
	cpu := 0
	for !before.IsSet(cpu) {
		cpu++
	}
	release := pinProbe(map[int]float64{cpu: 1})
	err := unix.SchedGetaffinity(0, &during)
	release()
	if unix.SchedGetaffinity(0, &after) != nil || after != before {
		t.Fatal("probe did not restore the original affinity")
	}
	runtime.UnlockOSThread()
	if err != nil {
		t.Fatal(err)
	}
	if during == before {
		t.Skip("affinity or topology unavailable")
	}
	if during.Count() != 1 || !during.IsSet(cpu) {
		t.Fatal("unexpected probe affinity", during)
	}
}
