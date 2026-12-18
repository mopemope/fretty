package tone3000

import (
	"context"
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
	publicTone = `{"id":42,"is_public":true,"title":"Demo","gear":"amp","format":"nam",
 "description":"Synthetic","license":"cc-by","user_id":71,"user":{"id":71,"username":"tester"},"url":"https://example.invalid/tone/42"}`
	firstPage = `{"page":1,"page_size":3,"total":4,"total_pages":2,"data":[
 {"id":11,"tone_id":42,"name":"One","architecture_version":"2","model_url":"/never-fetch"},
 {"id":12,"tone_id":42,"name":"Two","architecture_version":"2"},
 {"id":13,"tone_id":42,"name":"Two","architecture_version":"2"}]}`
	lastPage = `{"page":2,"page_size":3,"total":4,"total_pages":2,"data":[
 {"id":14,"tone_id":42,"name":"Four","architecture_version":2}]}`
	emptyPage = `{"page":1,"page_size":3,"total":0,"total_pages":0,"data":[]}`
)

func mockSession(t *testing.T, handle http.HandlerFunc) selection {
	t.Helper()
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer mock-access" {
			t.Error("expected authorized GET")
		}
		handle(w, r)
	}))
	t.Cleanup(mock.Close)
	return selection{origin: mock.URL, accessToken: "mock-access", toneID: 42, expiresAt: time.Now().Add(time.Minute)}
}

func TestTonePages(t *testing.T) {
	var pages atomic.Int32
	s := mockSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/api/v1/tones/42":
			io.WriteString(w, publicTone)
		case "/api/v1/models?architecture=2&page=1&page_size=3&tone_id=42":
			pages.Add(1)
			io.WriteString(w, firstPage)
		case "/api/v1/models?architecture=2&page=2&page_size=3&tone_id=42":
			pages.Add(1)
			io.WriteString(w, lastPage)
		case "/api/v1/models?architecture=1&page=1&page_size=3&tone_id=42":
			pages.Add(1)
			io.WriteString(w, emptyPage)
		default:
			t.Error("unexpected request")
			w.WriteHeader(404)
		}
	})
	ctx := t.Context()
	v, err := s.details(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v.detail.Title != "Demo" || v.detail.User.Username != "tester" || v.detail.Description != "Synthetic" || v.detail.License != "cc-by" || v.detail.Gear != "amp" || pages.Load() != 0 {
		t.Fatal("details incomplete or paged without request")
	}
	if strings.Contains(fmt.Sprintf("%#v", v), "mock-access") {
		t.Fatal("token in formatted view")
	}
	if v.loadPage(ctx, 0, "2") != errRequest || v.loadPage(ctx, 2, "2") != errRequest || v.loadPage(ctx, 1, "") != errRequest {
		t.Fatal("invalid first page")
	}
	if err := v.loadPage(ctx, 1, "2"); err != nil {
		t.Fatal(err)
	}
	if v.chosen.ID != 0 || v.page.Pages != 2 || len(v.page.Data) != 3 || pages.Load() != 1 {
		t.Fatal("first page or implicit selection")
	}
	if v.choose(13) != nil || v.chosen.ID != 13 || v.chosen.Name != "Two" {
		t.Fatal("choice by ID")
	}
	if err := v.loadPage(ctx, 2, "2"); err != nil {
		t.Fatal(err)
	}
	if v.chosen.ID != 0 || v.choose(13) != errRequest || v.choose(14) != nil {
		t.Fatal("stale choice or last page")
	}
	if v.loadPage(ctx, 3, "2") != errRequest || v.loadPage(ctx, 2, "1") != errRequest {
		t.Fatal("page boundary")
	}
	if err := v.loadPage(ctx, 1, "1"); err != nil {
		t.Fatal(err)
	}
	if v.chosen.ID != 0 || v.choose(14) != errRequest || len(v.page.Data) != 0 || pages.Load() != 3 {
		t.Fatal("empty page or unexpected fetch")
	}
}

func TestSelectAndLoadTone(t *testing.T) {
	for _, tc := range []struct {
		name      string
		requested int64
		cancel    bool
	}{
		{"select", 0, false},
		{"same", 42, false},
		{"replacement", 99, false},
		{"cancel", 99, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pages atomic.Int32
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/oauth/authorize":
					q := r.URL.Query()
					if q.Get("architecture") != "1" || q.Get("code_challenge_method") != "S256" {
						t.Error("wrong browser filter or PKCE method")
					}
					if tc.requested == 0 {
						if q.Get("prompt") != "select_tone" || q.Has("tone_id") {
							t.Error("select parameters")
						}
					} else if q.Get("prompt") != "load_tone" || q.Get("tone_id") != fmt.Sprint(tc.requested) {
						t.Error("load parameters")
					}
					result := url.Values{"state": {q.Get("state")}, "code": {code}}
					if tc.cancel {
						result.Set("canceled", "true")
					} else {
						result.Set("tone_id", "42")
					}
					http.Redirect(w, r, q.Get("redirect_uri")+"?"+result.Encode(), 302)
				case "/api/v1/oauth/token":
					if tc.cancel {
						t.Error("exchange after cancellation")
					}
					io.WriteString(w, success)
				case "/api/v1/tones/42":
					if r.Header.Get("Authorization") != "Bearer mock-access" {
						t.Error("missing bearer")
					}
					io.WriteString(w, publicTone)
				case "/api/v1/models":
					pages.Add(1)
					if r.URL.Query().Get("tone_id") != "42" || r.URL.Query().Get("architecture") != "1" {
						t.Error("wrong model query")
					}
					io.WriteString(w, strings.ReplaceAll(firstPage, `"2"`, `"1"`))
				default:
					t.Error("unexpected endpoint")
					w.WriteHeader(404)
				}
			}))
			defer mock.Close()
			ctx := t.Context()
			s, err := selectTone(ctx, mock.URL, clientID, toneRequest{toneID: tc.requested, architecture: "1"}, func(ctx context.Context, raw string) error {
				u, _ := url.Parse(raw)
				redirect := u.Query().Get("redirect_uri")
				client := mock.Client()
				client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
					if len(via) != 1 || !strings.HasPrefix(req.URL.String(), redirect+"?") {
						return errCallback
					}
					return nil
				}
				req, _ := http.NewRequestWithContext(ctx, "GET", raw, nil)
				resp, err := client.Do(req)
				if err != nil {
					return err
				}
				resp.Body.Close()
				return nil
			})
			if tc.cancel {
				if err != context.Canceled || s != (selection{}) {
					t.Fatal("load cancel")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			v, err := s.details(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if tc.requested != 0 && tc.requested != 42 {
				if v.confirmReplacement(tc.requested) != errRequest || v.loadPage(ctx, 1, "1") != errReplacement || pages.Load() != 0 {
					t.Fatal("implicit replacement")
				}
				if v.confirmReplacement(42) != nil {
					t.Fatal("confirmation failed")
				}
			}
			if v.loadPage(ctx, 1, "1") != nil || v.chosen.ID != 0 || pages.Load() != 1 || v.choose(12) != nil {
				t.Fatal("load choice")
			}
		})
	}
}

func TestRejectTone(t *testing.T) {
	for _, tc := range []struct {
		name, from, to string
		want           error
	}{
		{"null error with detail", "{", `{"error":null,`, errResponse},
		{"error with detail", "{", `{"error":"denied",`, errResponse},
		{"private", "true", "false", errForbidden},
		{"unknown", "true", "null", errForbidden},
		{"missing", `"is_public":true,`, "", errForbidden},
		{"share link", "tone/42", "tone/42?token=hidden", errResponse},
		{"mismatched ID", `"id":42`, `"id":43`, errResponse},
		{"no license", `"cc-by"`, "null", errResponse},
		{"inconsistent creator", "71", "72", errResponse},
		{"no creator", "tester", "", errResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := mockSession(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/tones/42" {
					t.Error("unexpected request")
				}
				io.WriteString(w, strings.Replace(publicTone, tc.from, tc.to, 1))
			})
			if v, err := s.details(t.Context()); v != nil || err != tc.want {
				t.Fatal("unexpected details result", err)
			}
		})
	}
}

func TestMetadataErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{401, errUnauthorized}, {403, errForbidden}, {404, errNotFound}, {429, errRateLimit}, {307, errResponse}, {500, errResponse},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			var calls atomic.Int32
			s := mockSession(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", "/other")
				w.WriteHeader(tc.status)
				io.WriteString(w, "sensitive error")
			})
			if v, err := s.details(t.Context()); err != tc.want || v != nil || calls.Load() != 1 {
				t.Fatal("unexpected status, redirect or retry", err)
			}
		})
	}
}

func TestRejectPage(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"empty error with rows", strings.Replace(firstPage, "{", `{"error":"",`, 1)},
		{"error with rows", strings.Replace(firstPage, "{", `{"error":"denied",`, 1)},
		{"missing total", strings.Replace(emptyPage, `"total":0,`, "", 1)},
		{"null page count", strings.Replace(emptyPage, `"total_pages":0`, `"total_pages":null`, 1)},
		{"wrong tone", strings.Replace(firstPage, "42", "43", 1)},
		{"duplicate ID", strings.Replace(firstPage, "11", "12", 1)},
		{"wrong architecture", strings.Replace(firstPage, `"2"`, `"1"`, 1)},
		{"wrong page", lastPage},
		{"missing rows", strings.Replace(emptyPage, `"total":0`, `"total":1`, 1)},
		{"oversize", firstPage + strings.Repeat(" ", 1<<20)},
		{"truncated", firstPage[:20]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pages atomic.Int32
			s := mockSession(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/tones/42" {
					io.WriteString(w, publicTone)
					return
				}
				if pages.Add(1) == 1 {
					io.WriteString(w, firstPage)
					return
				}
				io.WriteString(w, tc.body)
			})
			ctx := t.Context()
			v, err := s.details(ctx)
			if err != nil || v.loadPage(ctx, 1, "2") != nil || v.choose(11) != nil {
				t.Fatal("setup failed", err)
			}
			if v.loadPage(ctx, 1, "2") != errResponse || v.chosen.ID != 0 || v.choose(11) != errRequest {
				t.Fatal("invalid response or stale choice")
			}
		})
	}
}

func TestIRPage(t *testing.T) {
	s := mockSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/tones/42" {
			io.WriteString(w, strings.Replace(publicTone, `"nam"`, `"ir"`, 1))
			return
		}
		if r.URL.Query().Has("architecture") {
			t.Error("architecture on IR")
		}
		io.WriteString(w, strings.ReplaceAll(firstPage, `"2"`, "null"))
	})
	ctx := t.Context()
	v, err := s.details(ctx)
	if err != nil || v.loadPage(ctx, 1, "2") != errRequest || v.loadPage(ctx, 1, "") != nil || v.choose(12) != nil {
		t.Fatal("IR selection failed", err)
	}
}

func TestMetadataLocalOnly(t *testing.T) {
	s := mockSession(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected request") })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.details(ctx); err != context.Canceled {
		t.Fatal(err)
	}
	s.expiresAt = time.Now().Add(-time.Second)
	if _, err := s.details(t.Context()); err != errUnauthorized {
		t.Fatal(err)
	}
	s.origin = "https://example.invalid"
	if _, err := s.details(t.Context()); err != errOrigin {
		t.Fatal(err)
	}
}
