package dsp

import "testing"

func TestPeakIntervals(t *testing.T) {
	var controls Controls
	controls.PublishPeaks(Peaks{Input: 1, Output: .25})
	controls.PublishPeaks(Peaks{Input: .5, Output: .75})
	if got := controls.TakePeaks(); got != (Peaks{Input: 1, Output: .75}) {
		t.Fatal(got)
	}

	// Every pair has the same ratio, including across concurrent resets.
	// A single full-scale sample must appear in exactly one interval.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 10000 {
			x := float32(.25)
			if i == 5000 {
				x = 1
			}
			controls.PublishPeaks(Peaks{Input: x, Output: x / 2})
		}
	}()
	clips := 0
	read := func() {
		p := controls.TakePeaks()
		if p.Output != p.Input/2 {
			t.Fatalf("split peak pair: %+v", p)
		}
		if p.Input >= 1 {
			clips++
		}
	}
	for {
		select {
		case <-done:
			read()
			if clips != 1 {
				t.Fatalf("clip observed %d times", clips)
			}
			return
		default:
			read()
		}
	}
}
