package diagnostics

import (
	"encoding/json"
	"slices"
	"time"
)

// One session clock and two disjoint, preallocated rings. Only the audio
// callback writes Recent. Only the control loop writes Markers. The writer
// reads both after the control loop exits and the last callback has joined.
const historySize = 64

type Timeline struct {
	End                    time.Duration `json:"end_ns"`
	recentNext, markerNext int
	Recent                 []Incident `json:"recent"`
	Overwritten            uint64     `json:"recent_overwritten"`
	Markers                []Marker   `json:"markers"`
	MarkersOverwritten     uint64     `json:"markers_overwritten"`
}

type Marker struct {
	At     time.Duration `json:"at_ns"`
	Stream uint64        `json:"stream"`
}

type Incident struct {
	At         time.Duration `json:"at_ns"`
	Stream     uint64        `json:"stream"`
	Frames     uint32        `json:"frames"`
	Muted      bool          `json:"muted"`
	Transition bool          `json:"transition"`
	Go         time.Duration `json:"go_ns"`
	CPU        time.Duration `json:"cpu_ns"` // -1 when the thread clock was unavailable
	Previous   uint32        `json:"previous_frames"`
	Interval   time.Duration `json:"interval_ns"`
	Between    time.Duration `json:"between_ns"`
}

func NewTimeline() *Timeline {
	return &Timeline{Recent: make([]Incident, 0, historySize), Markers: make([]Marker, 0, historySize)}
}

func retain[T any](ring *[]T, next *int, lost *uint64, v T) {
	if len(*ring) < historySize {
		*ring = append(*ring, v)
		return
	}
	(*ring)[*next] = v
	*next = (*next + 1) % historySize
	*lost++
}

func (t *Timeline) Mark(m Marker)     { retain(&t.Markers, &t.markerNext, &t.MarkersOverwritten, m) }
func (t *Timeline) Record(e Incident) { retain(&t.Recent, &t.recentNext, &t.Overwritten, e) }

// Order copies only at export. This also keeps repeated snapshots stable.
func ordered[T any](ring []T, i int) []T {
	if i == 0 {
		return ring
	}
	return slices.Concat(ring[i:], ring[:i])
}

func (t Timeline) MarshalJSON() ([]byte, error) {
	type wire Timeline
	t.Recent = ordered(t.Recent, t.recentNext)
	t.Markers = ordered(t.Markers, t.markerNext)
	return json.Marshal(wire(t))
}

func (m *Marker) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{"at_ns": &m.At, "stream": &m.Stream})
}

func (e *Incident) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{
		"at_ns": &e.At, "stream": &e.Stream, "frames": &e.Frames,
		"muted": &e.Muted, "transition": &e.Transition, "go_ns": &e.Go,
		"cpu_ns": &e.CPU, "previous_frames": &e.Previous,
		"interval_ns": &e.Interval, "between_ns": &e.Between,
	})
}

func (t *Timeline) UnmarshalJSON(data []byte) error {
	*t = Timeline{}
	if object(data, map[string]any{
		"end_ns": &t.End, "recent": &t.Recent, "recent_overwritten": &t.Overwritten,
		"markers": &t.Markers, "markers_overwritten": &t.MarkersOverwritten,
	}) != nil || t.End < 0 || len(t.Recent) > historySize || len(t.Markers) > historySize ||
		t.Overwritten > 0 && len(t.Recent) != historySize || t.MarkersOverwritten > 0 && len(t.Markers) != historySize {
		return invalid
	}
	return nil
}
