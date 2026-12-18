package tone3000

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

const namPin = "0ce6d9fa40ee63a53aff48a14161397cc3eb8346405ba2bbd7b468ac622af1ff"

func syntheticNAM(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type downloadMock struct {
	ir                     bool
	updateTone             func(string) string
	updateModel            func(string) string
	send                   http.HandlerFunc
	details, models, files atomic.Int32
}

// Select the second of two identically named candidates, never the first row.
func (m *downloadMock) view(t *testing.T) *toneView {
	t.Helper()
	detail, page, arch := publicTone, strings.ReplaceAll(firstPage, `"2"`, `"1"`), "1"
	row := `{"id":13,"tone_id":42,"name":"Two","architecture_version":"1","content_hash":"not-a-file-digest","model_url":"http://%s/files/13"}`
	if m.ir {
		detail = strings.Replace(detail, `"nam"`, `"ir"`, 1)
		page = strings.ReplaceAll(page, `"1"`, "null")
		row = strings.Replace(row, `"1"`, "null", 1)
		arch = ""
	}
	s := mockSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/tones/42":
			if m.details.Add(1) > 1 && m.updateTone != nil {
				io.WriteString(w, m.updateTone(detail))
				return
			}
			io.WriteString(w, detail)
		case "/api/v1/models":
			io.WriteString(w, page)
		case "/api/v1/models/13":
			m.models.Add(1)
			data := fmt.Sprintf(row, r.Host)
			if m.updateModel != nil {
				data = m.updateModel(data)
			}
			io.WriteString(w, data)
		case "/files/13":
			m.files.Add(1)
			if m.send == nil || r.URL.RawQuery != "" {
				t.Error("unexpected download")
				w.WriteHeader(400)
				return
			}
			m.send(w, r)
		default:
			t.Error("unexpected path")
			w.WriteHeader(404)
		}
	})
	ctx := t.Context()
	v, err := s.details(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.loadPage(ctx, 1, arch); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDownloadChosen(t *testing.T) {
	data := syntheticNAM(t)
	m := downloadMock{send: func(w http.ResponseWriter, r *http.Request) { w.Write(data) }}
	v := m.view(t)
	ctx := t.Context()
	if _, err := v.downloadChosen(ctx, 13, namPin); err != errRequest {
		t.Fatal("implicit download")
	}
	if err := v.choose(13); err != nil {
		t.Fatal(err)
	}
	if _, err := v.downloadChosen(ctx, 12, namPin); err != errRequest {
		t.Fatal("wrong confirmation")
	}
	if m.details.Load() != 1 || m.models.Load() != 0 || m.files.Load() != 0 {
		t.Fatal("request before confirmation")
	}
	got, err := v.downloadChosen(ctx, 13, namPin)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%#v", got) != "[verified download]" {
		t.Fatal("download contents visible in diagnostic output")
	}
	if !bytes.Equal(data, got.data) || got.sha256 != namPin || got.modelID != 13 || got.name != "Two" || got.architecture != "1" ||
		got.source.ID != 42 || got.source.UserID != 71 || got.source.User.ID != 71 ||
		got.source.User.Username != "tester" || got.source.License != "cc-by" || got.source.URL != "https://example.invalid/tone/42" {
		t.Fatal("wrong file or provenance")
	}
	if _, err := v.downloadChosen(ctx, 13, namPin); err != errRequest {
		t.Fatal("repeat download")
	}
	if m.details.Load() != 2 || m.models.Load() != 1 || m.files.Load() != 1 {
		t.Fatal("unexpected requests")
	}
}

func TestDownloadIR(t *testing.T) {
	// One 48 kHz PCM16 sample.
	data, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff7f")
	if err != nil {
		t.Fatal(err)
	}
	m := downloadMock{ir: true, send: func(w http.ResponseWriter, r *http.Request) { w.Write(data) }}
	v := m.view(t)
	if err := v.choose(13); err != nil {
		t.Fatal(err)
	}
	got, err := v.downloadChosen(t.Context(), 13, fmt.Sprintf("%x", sha256.Sum256(data)))
	if err != nil || got.source.Format != "ir" || !bytes.Equal(data, got.data) {
		t.Fatal("IR download", err)
	}
}

func replaceValue(from, to string) func(string) string {
	return func(s string) string { return strings.Replace(s, from, to, 1) }
}

func TestDownloadRevalidation(t *testing.T) {
	for _, tc := range []struct {
		name        string
		tone, model func(string) string
		want        error
	}{
		{"private", replaceValue("true", "false"), nil, errForbidden},
		{"license", replaceValue("cc-by", "other"), nil, errChanged},
		{"same name different creator", func(s string) string { return strings.ReplaceAll(s, "71", "72") }, nil, errChanged},
		{"creator", replaceValue("tester", "another"), nil, errChanged},
		{"source", replaceValue("tone/42", "tone/changed"), nil, errChanged},
		{"model", nil, replaceValue(`"id":13`, `"id":12`), errChanged},
		{"tone", nil, replaceValue("42", "41"), errChanged},
		{"empty error with model", nil, replaceValue("{", `{"error":"",`), errChanged},
		{"renamed", nil, replaceValue("Two", "Three"), errChanged},
		{"architecture", nil, replaceValue(`"1"`, `"2"`), errChanged},
		{"destination", nil, replaceValue("/files/13", "/files/12"), errResponse},
		{"other origin", nil, replaceValue("127.0.0.1", "example.invalid"), errResponse},
		{"query", nil, replaceValue("/files/13", "/files/13?token=hidden"), errResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := downloadMock{updateTone: tc.tone, updateModel: tc.model}
			v := m.view(t)
			if err := v.choose(13); err != nil {
				t.Fatal(err)
			}
			got, err := v.downloadChosen(t.Context(), 13, namPin)
			if got != nil || err != tc.want || m.files.Load() != 0 || tc.tone != nil && m.models.Load() != 0 {
				t.Fatal("unexpected download", err)
			}
		})
	}
}

func TestDownloadFailure(t *testing.T) {
	data := syntheticNAM(t)
	broken := []byte("not a model")
	brokenPin := fmt.Sprintf("%x", sha256.Sum256(broken))
	for _, tc := range []struct {
		name, pin string
		ir        bool
		send      http.HandlerFunc
		want      error
	}{
		{"digest", namPin, false, func(w http.ResponseWriter, r *http.Request) { w.Write(append(bytes.Clone(data), ' ')) }, errDigest},
		{"invalid NAM", brokenPin, false, func(w http.ResponseWriter, r *http.Request) { w.Write(broken) }, errFormat},
		{"invalid IR", brokenPin, true, func(w http.ResponseWriter, r *http.Request) { w.Write(broken) }, errFormat},
		{"incomplete", namPin, false, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)+1))
			w.Write(data)
		}, errResponse},
		{"oversize", namPin, false, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", fmt.Sprint((16<<20)+1))
			w.WriteHeader(200)
		}, errResponse},
		{"chunked NAM oversize", namPin, false, func(w http.ResponseWriter, r *http.Request) {
			http.NewResponseController(w).Flush()
			block := make([]byte, 64<<10)
			for range 256 {
				if _, err := w.Write(block); err != nil {
					return
				}
			}
			w.Write([]byte{1})
		}, errResponse},
		{"chunked oversize", namPin, true, func(w http.ResponseWriter, r *http.Request) {
			http.NewResponseController(w).Flush()
			w.Write(make([]byte, (1<<20)+1))
		}, errResponse},
		{"redirect", namPin, false, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/unexpected", 307) }, errResponse},
		{"access revoked", namPin, false, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }, errForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := downloadMock{ir: tc.ir, send: tc.send}
			v := m.view(t)
			if err := v.choose(13); err != nil {
				t.Fatal(err)
			}
			got, err := v.downloadChosen(t.Context(), 13, tc.pin)
			if got != nil || err != tc.want || m.files.Load() != 1 || v.chosen.ID != 0 {
				t.Fatal("unexpected failure result", err)
			}
		})
	}
}

func TestDownloadCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m := downloadMock{send: func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "partial")
		http.NewResponseController(w).Flush()
		cancel()
	}}
	v := m.view(t)
	if err := v.choose(13); err != nil {
		t.Fatal(err)
	}
	if got, err := v.downloadChosen(ctx, 13, namPin); got != nil || err != context.Canceled {
		t.Fatal("cancel", err)
	}
	if _, err := v.downloadChosen(t.Context(), 13, namPin); err != errRequest || m.files.Load() != 1 {
		t.Fatal("retried after cancel")
	}
}

func TestDownloadRequiresApproval(t *testing.T) {
	m := downloadMock{}
	v := m.view(t)
	v.pendingReplacement = true
	if got, err := v.downloadChosen(t.Context(), 13, namPin); got != nil || err != errReplacement || m.details.Load() != 1 {
		t.Fatal("unconfirmed replacement", err)
	}
}

func TestDownloadInvalidPin(t *testing.T) {
	m := downloadMock{}
	v := m.view(t)
	for _, pin := range []string{"", strings.Repeat("x", 64)} {
		if err := v.choose(13); err != nil {
			t.Fatal(err)
		}
		if got, err := v.downloadChosen(t.Context(), 13, pin); got != nil || err != errRequest {
			t.Fatal("invalid pin", err)
		}
	}
	if m.details.Load() != 1 || m.models.Load() != 0 || m.files.Load() != 0 {
		t.Fatal("requested with invalid digest")
	}
}

func TestDownloadRetryAfterInterruption(t *testing.T) {
	data := syntheticNAM(t)
	m := downloadMock{}
	m.send = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		if m.files.Load() == 1 {
			w.Write(data[:20])
			return
		}
		w.Write(data)
	}
	v := m.view(t)
	ctx := t.Context()
	if err := v.choose(13); err != nil {
		t.Fatal(err)
	}
	if got, err := v.downloadChosen(ctx, 13, namPin); got != nil || err != errResponse {
		t.Fatal("partial response", err)
	}
	if _, err := v.downloadChosen(ctx, 13, namPin); err != errRequest || m.files.Load() != 1 {
		t.Fatal("retry without selection")
	}
	if err := v.choose(13); err != nil {
		t.Fatal(err)
	}
	got, err := v.downloadChosen(ctx, 13, namPin)
	if err != nil || m.files.Load() != 2 || !bytes.Equal(got.data, data) {
		t.Fatal("retry failed", err)
	}
}
