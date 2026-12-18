package tone3000

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestTone3000TransportGateAndTLS(t *testing.T) {
	if c, err := officialClient(); c != nil || !errors.Is(err, ErrUnavailable) {
		t.Fatal("official connection enabled")
	}
	var requests atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	}))
	defer s.Close()
	if resp, err := boundClient(s.URL).Get(s.URL); err == nil {
		resp.Body.Close()
		t.Fatal("accepted untrusted TLS certificate")
	}
	if resp, err := boundClient(officialOrigin).Get(s.URL); !errors.Is(err, errOrigin) {
		if resp != nil {
			resp.Body.Close()
		}
		t.Fatal("allowed unapproved origin", err)
	}
	if requests.Load() != 0 {
		t.Fatal("made an HTTP request")
	}
}

func TestTone3000RetryAfterBlocksBeforeSending(t *testing.T) {
	var requests atomic.Int32
	s := mockSession(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	s.retryUntil = new(time.Time)
	for range 2 {
		_, err := s.details(t.Context())
		var rate *RateLimitError
		if !errors.As(err, &rate) || time.Until(rate.Until) < 119*time.Second {
			t.Fatal(err)
		}
	}
	if requests.Load() != 1 {
		t.Fatal("request sent during cooldown")
	}
	now := time.Now().UTC().Truncate(time.Second)
	until := now.Add(12 * time.Second)
	if got := retryAfter(until.Format(http.TimeFormat), now); !got.Equal(until) {
		t.Fatal("did not honor HTTP-date Retry-After", got)
	}
}
