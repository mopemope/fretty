package tone3000

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"
)

type RateLimitError struct{ Until time.Time }

func (e *RateLimitError) Error() string {
	if e.Until.IsZero() {
		return "TONE3000 rate limited"
	}
	return fmt.Sprintf("Rate limited • Retry in %s", max(0, time.Until(e.Until).Round(time.Second)))
}

func (*RateLimitError) Unwrap() error { return errRateLimit }

func retryAfter(value string, now time.Time) time.Time {
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil {
		return now.Add(time.Duration(min(seconds, math.MaxInt64/uint64(time.Second))) * time.Second)
	}
	if date, err := http.ParseTime(value); err == nil && date.After(now) {
		return date
	}
	return time.Time{}
}
