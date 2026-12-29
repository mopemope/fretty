package diagnostics

import (
	"fmt"
	"io"
	"math"
	"strconv"
)

// MaxVariableFrames bounds both live scratch and reports from the line-mode trial.
const MaxVariableFrames = 2048

// BufferAttributes holds pa_buffer_attr in bytes. UINT32_MAX means unspecified.
type BufferAttributes struct {
	MaxLength uint32 `json:"maxlength"`
	TLength   uint32 `json:"tlength"`
	Prebuf    uint32 `json:"prebuf"`
	MinReq    uint32 `json:"minreq"`
	FragSize  uint32 `json:"fragsize"`
}

func (a *BufferAttributes) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{
		"maxlength": &a.MaxLength, "tlength": &a.TLength, "prebuf": &a.Prebuf,
		"minreq": &a.MinReq, "fragsize": &a.FragSize,
	})
}

func (a *BufferAttributes) render(w io.Writer, direction string) {
	if a == nil {
		return
	}
	size := func(n uint32) string {
		if n == math.MaxUint32 {
			return "—"
		}
		return strconv.FormatUint(uint64(n), 10)
	}
	fmt.Fprintf(w, "Pulse %s bytes maxlength=%s tlength=%s prebuf=%s minreq=%s fragsize=%s\n",
		direction, size(a.MaxLength), size(a.TLength), size(a.Prebuf), size(a.MinReq), size(a.FragSize))
}
