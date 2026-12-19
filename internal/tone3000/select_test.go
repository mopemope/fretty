package tone3000

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	clientID = "mock-client"
	code     = "fake+code&only"
	success  = `{"access_token":"mock-access","token_type":"bearer","expires_in":3600,"refresh_token":"mock-refresh"}`
)

// Exercise both HTTP legs. The provider sees the challenge before the
// browser returns a code, and only learns the verifier on POST.
func TestSelect(t *testing.T) {
	var lastState, lastChallenge string
	for range 2 {
		issued := make(chan url.Values, 1)
		var posts atomic.Int32
		mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/oauth/authorize":
				q := r.URL.Query()
				if r.Method != "GET" || len(q) != 7 || q.Get("prompt") != "select_tone" ||
					q.Get("client_id") != clientID || q.Get("response_type") != "code" ||
					q.Get("code_challenge_method") != "S256" || q.Get("state") == q.Get("code_challenge") {
					t.Error("unexpected authorization parameters")
					w.WriteHeader(400)
					return
				}
				for _, key := range []string{"state", "code_challenge"} {
					if b, err := base64.RawURLEncoding.DecodeString(q.Get(key)); err != nil || len(b) != 32 {
						t.Errorf("invalid %s", key)
					}
				}
				issued <- q
				result := url.Values{"state": {q.Get("state")}, "code": {code}, "tone_id": {"42"}}
				http.Redirect(w, r, q.Get("redirect_uri")+"?"+result.Encode(), http.StatusFound)
			case "/api/v1/oauth/token":
				if posts.Add(1) != 1 {
					t.Error("repeated exchange")
					w.WriteHeader(400)
					return
				}
				q := <-issued
				if r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" ||
					r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ParseForm() != nil {
					t.Error("unexpected token request")
					w.WriteHeader(400)
					return
				}
				f := r.PostForm
				v := f.Get("code_verifier")
				digest := sha256.Sum256([]byte(v))
				if len(f) != 5 || f.Get("grant_type") != "authorization_code" || f.Get("client_id") != clientID ||
					f.Get("code") != code || f.Get("redirect_uri") != q.Get("redirect_uri") ||
					len(v) != 43 || v == q.Get("state") ||
					base64.RawURLEncoding.EncodeToString(digest[:]) != q.Get("code_challenge") {
					t.Error("invalid PKCE or code exchange")
					w.WriteHeader(400)
					return
				}
				io.WriteString(w, success)
			default:
				t.Error("unexpected endpoint")
				w.WriteHeader(404)
			}
		}))
		t.Cleanup(mock.Close)
		var redirect string
		got, err := selectTone(t.Context(), mock.URL, clientID, toneRequest{}, func(ctx context.Context, raw string) error {
			u, _ := url.Parse(raw)
			q := u.Query()
			if lastState == q.Get("state") || lastChallenge == q.Get("code_challenge") {
				t.Fatal("reused state or challenge")
			}
			lastState, lastChallenge = q.Get("state"), q.Get("code_challenge")
			redirect = q.Get("redirect_uri")
			if !strings.HasPrefix(redirect, "http://127.0.0.1:") || !strings.HasSuffix(redirect, "/callback") {
				t.Fatal("unexpected callback")
			}
			browser := mock.Client()
			browser.CheckRedirect = func(req *http.Request, via []*http.Request) error {
				if len(via) != 1 || !strings.HasPrefix(req.URL.String(), redirect+"?") {
					return errors.New("unexpected redirect")
				}
				return nil
			}
			req, _ := http.NewRequestWithContext(ctx, "GET", raw, nil)
			resp, err := browser.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != 200 || string(body) != "Return to FretTTY." || resp.Header.Get("Cache-Control") != "no-store" {
				t.Fatal("callback failed or exposed data")
			}
			replay, err := browser.Get(resp.Request.URL.String())
			if err != nil {
				return err
			}
			replay.Body.Close()
			if replay.StatusCode != 410 {
				t.Fatal("callback accepted twice")
			}
			return nil
		})
		if err != nil || got.toneID != 42 || got.accessToken != "mock-access" || !got.expiresAt.After(time.Now()) || posts.Load() != 1 {
			t.Fatal("select failed", err)
		}
		if strings.Contains(fmt.Sprintf("%v %+v %#v", got, got, got), "mock-access") {
			t.Fatal("token in diagnostic output")
		}
		checkClosed(t, redirect)
	}
}

func checkClosed(t *testing.T, redirect string) {
	t.Helper()
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: time.Second}
	if resp, err := client.Get(redirect); err == nil {
		resp.Body.Close()
		t.Fatal("listener still active")
	}
}

func TestRejectedCallback(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected exchange") }))
	defer mock.Close()
	for _, tc := range []struct {
		name, query string
		want        error
	}{
		{"missing state", "code=fake&tone_id=1", errCallback},
		{"wrong state", "state=wrong&code=fake&tone_id=1", errCallback},
		{"duplicate state", "state=STATE&state=wrong&code=fake&tone_id=1", errCallback},
		{"duplicate code", "state=STATE&code=fake&code=other&tone_id=1", errCallback},
		{"no code", "state=STATE&tone_id=1", errCallback},
		{"no tone", "state=STATE&code=fake", errCallback},
		{"invalid tone", "state=STATE&code=fake&tone_id=-1", errCallback},
		{"ambiguous tone", "state=STATE&code=fake&tone_id=1&tone_id=2", errCallback},
		{"denied", "state=STATE&error=denied&code=fake&tone_id=1", errCallback},
		{"cancel", "state=STATE&canceled=true", context.Canceled},
		{"cancel after login", "state=STATE&canceled=true&code=fake", context.Canceled},
		{"cancel with wrong state", "state=wrong&canceled=true", errCallback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var redirect string
			got, err := selectTone(t.Context(), mock.URL, clientID, toneRequest{}, func(ctx context.Context, raw string) error {
				u, _ := url.Parse(raw)
				redirect = u.Query().Get("redirect_uri")
				resp, err := mock.Client().Get(redirect + "?" + strings.ReplaceAll(tc.query, "STATE", u.Query().Get("state")))
				if err != nil {
					return err
				}
				defer resp.Body.Close()
				if resp.StatusCode != 400 {
					t.Fatal("callback accepted")
				}
				return nil
			})
			if err != tc.want || got != (selection{}) {
				t.Fatal("unexpected result", err)
			}
			checkClosed(t, redirect)
		})
	}
}

func TestLocalOnly(t *testing.T) {
	for _, origin := range []string{"https://example.invalid", "http://localhost:8080", "http://127.0.0.1:80@other.invalid", "http://127.0.0.1:80/path", "http://127.0.0.1:0"} {
		_, err := selectTone(t.Context(), origin, clientID, toneRequest{}, func(context.Context, string) error {
			t.Fatal("opened non-mock URL")
			return nil
		})
		if err != errOrigin {
			t.Fatal("accepted invalid origin")
		}
	}
}

func TestListenerLifetime(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected exchange") }))
	defer mock.Close()
	for _, tc := range []struct {
		name string
		want error
	}{
		{"browser failure", errBrowser}, {"cancel", context.Canceled}, {"timeout", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer cancel()
			var redirect string
			_, err := selectTone(ctx, mock.URL, clientID, toneRequest{}, func(ctx context.Context, raw string) error {
				u, _ := url.Parse(raw)
				redirect = u.Query().Get("redirect_uri")
				if tc.want == errBrowser {
					return errors.New(raw)
				}
				if tc.want == context.Canceled {
					cancel()
					return nil
				}
				// An unrelated request must not complete the pending Select.
				req, _ := http.NewRequestWithContext(ctx, "GET", redirect, nil)
				req.Host = "other.invalid"
				resp, err := mock.Client().Do(req)
				if err != nil {
					return err
				}
				resp.Body.Close()
				if resp.StatusCode != 404 {
					t.Fatal("accepted wrong host")
				}
				return nil
			})
			if redirect == "" || err != tc.want {
				t.Fatal("unexpected callback outcome")
			}
			checkClosed(t, redirect)
		})
	}
}

func acceptSelection(client *http.Client) browserOpener {
	return func(ctx context.Context, raw string) error {
		u, _ := url.Parse(raw)
		q := u.Query()
		req, err := http.NewRequestWithContext(ctx, "GET", q.Get("redirect_uri")+"?state="+q.Get("state")+"&code=fake&tone_id=42", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}
}

func TestExchangeFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"rejected", 400, "mock-sensitive-body"},
		{"redirect", 307, ""},
		{"truncated", 200, `{"access_token":"mock-access"`},
		{"missing token", 200, `{"token_type":"bearer","expires_in":10}`},
		{"empty error with token", 200, strings.Replace(success, "{", `{"error":"",`, 1)},
		{"null error with token", 200, strings.Replace(success, "{", `{"error":null,`, 1)},
		{"error with token", 200, strings.Replace(success, "{", `{"error":"invalid_grant",`, 1)},
		{"embedded space", 200, strings.Replace(success, "mock-access", "mock access", 1)},
		{"line break", 200, strings.Replace(success, "mock-access", `mock\naccess`, 1)},
		{"internal padding", 200, strings.Replace(success, "mock-access", "mock=access", 1)},
		{"expired", 200, strings.Replace(success, "3600", "0", 1)},
		{"wrong type", 200, strings.Replace(success, "bearer", "unknown", 1)},
		{"oversized", 200, success + strings.Repeat(" ", 64<<10)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.status == 307 {
					w.Header().Set("Location", "/unexpected")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer mock.Close()
			got, err := selectTone(t.Context(), mock.URL, clientID, toneRequest{}, acceptSelection(mock.Client()))
			if err != errExchange || got != (selection{}) || calls.Load() != 1 {
				t.Fatalf("expected a rejected response with no result and one request, got err=%v, empty=%t, requests=%d", err, got == (selection{}), calls.Load())
			}
		})
	}
}

func TestCancelExchange(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		io.WriteString(w, success)
	}))
	defer mock.Close()
	got, err := selectTone(ctx, mock.URL, clientID, toneRequest{}, acceptSelection(mock.Client()))
	if err != context.Canceled || got != (selection{}) {
		t.Fatal("returned a canceled result")
	}
}

func TestAsyncCallback(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, success)
	}))
	defer mock.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	opened := make(chan string, 1)
	finished := make(chan error, 1)
	go func() {
		got, err := selectTone(ctx, mock.URL, clientID, toneRequest{}, func(_ context.Context, raw string) error {
			opened <- raw
			return nil
		})
		if err == nil && got.toneID != 42 {
			err = errors.New("wrong tone")
		}
		finished <- err
	}()
	select {
	case err := <-finished:
		t.Fatal("returned before callback", err)
	case raw := <-opened:
		u, _ := url.Parse(raw)
		q := u.Query()
		redirect := q.Get("redirect_uri")
		resp, err := mock.Client().Get(redirect + "?state=" + q.Get("state") + "&code=fake&tone_id=42")
		if err != nil {
			t.Fatal("callback failed")
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || string(body) != "Return to FretTTY." || resp.ContentLength != int64(len(body)) {
			t.Fatalf("incomplete callback response: content length %d, read %d, error %v", resp.ContentLength, len(body), err)
		}
		if err := <-finished; err != nil {
			t.Fatal(err)
		}
		checkClosed(t, redirect)
	}
}
