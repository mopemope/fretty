package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/assetcredit"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tone3000"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

// The only Get NAM publisher lives in a test binary, with a caller-owned
// temporary model_dir and an independent digest for the synthetic fixture.
const fixtureDigest = "0ce6d9fa40ee63a53aff48a14161397cc3eb8346405ba2bbd7b468ac622af1ff"

func fixturePublisher(dir, scratch string) func(context.Context, tone3000.Artifact) (library.Entry, error) {
	return func(ctx context.Context, a tone3000.Artifact) (library.Entry, error) {
		var cfg config.Config
		cfg.ModelDir = dir
		if a.ToneID != 42 || a.ModelID != 9 || a.Kind != "nam" || a.SHA256 != fixtureDigest {
			return library.Entry{}, errors.New("unexpected fixture")
		}
		if err := ctx.Err(); err != nil {
			return library.Entry{}, err
		}
		// A canceled attempt can still be cleaning up when the next starts.
		work, err := os.MkdirTemp(scratch, "attempt-*")
		if err != nil {
			return library.Entry{}, err
		}
		defer os.Remove(work)
		path := filepath.Join(work, "42-9.nam")
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return library.Entry{}, err
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			return library.Entry{}, err
		}
		defer func() {
			if current, err := os.Lstat(path); err == nil && os.SameFile(info, current) {
				os.Remove(path)
			}
		}()
		_, err = f.Write(a.Data)
		if err = errors.Join(err, f.Close()); err != nil {
			return library.Entry{}, err
		}
		return toneplan.KeepNAM(ctx, cfg, path, filepath.Join(dir, filepath.Base(path)), a.SHA256, toneplan.Credit{Author: a.Author, Source: a.Source, License: a.License}, "")
	}
}

func TestGetNAMFixture(t *testing.T) {
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"ok", "unknown", "cancel", "denied", "state", "private", "missing credit", "changed", "changed weights", "missing weights", "changed tags", "foreign", "limit", "bad digest", "collision", "before save", "saving", "late", "reopened", "quit", "blur", "shrink"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			p := ampPanel(dir)
			controls := p.controls
			var exchanges, details, pages, files, foreign atomic.Int32
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { foreign.Add(1) }))
			defer other.Close()
			mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				switch r.URL.Path {
				case "/api/v1/oauth/authorize":
					if q.Get("prompt") != "select_tone" || q.Get("format") != "nam" || q.Get("gears") != "amp-cab" || q.Get("architecture") != "1" || q.Get("code_challenge_method") != "S256" || strings.Contains(r.URL.RawQuery, "Crunch") || strings.Contains(r.URL.RawQuery, "High") || strings.Contains(r.URL.RawQuery, "Clean") {
						t.Error("wrong Select filters")
					}
					u, err := url.Parse(q.Get("redirect_uri"))
					if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/callback" {
						t.Error("bad callback")
						return
					}
					cb := url.Values{"state": {q.Get("state")}, "code": {"fake-code"}, "tone_id": {"42"}}
					switch mode {
					case "state":
						cb.Set("state", "wrong")
					case "cancel":
						cb.Set("canceled", "true")
					case "denied":
						cb.Set("error", "access_denied")
					}
					u.RawQuery = cb.Encode()
					http.Redirect(w, r, u.String(), http.StatusFound)
				case "/api/v1/oauth/token":
					exchanges.Add(1)
					io.WriteString(w, `{"token_type":"Bearer","access_token":"mock-bearer","expires_in":90}`)
				case "/api/v1/tones/42":
					n := details.Add(1)
					tone := `{"id":42,"is_public":true,"title":"Demo","gear":"amp-cab","format":"nam","license":"CC BY","user":{"id":81,"username":"Maker"},"url":"https://tone3000.com/tones/demo","tags":[{"id":1,"name":"Crunch"}]}`
					switch mode {
					case "ok":
						tone = strings.Replace(tone, "Crunch", "High-Gain", 1)
					case "private":
						tone = strings.Replace(tone, "true", "null", 1)
					case "missing credit":
						tone = strings.Replace(tone, "CC BY", "", 1)
					case "changed tags":
						if n == 2 {
							tone = strings.Replace(tone, "Crunch", "Clean", 1)
						}
					case "unknown":
						tone = strings.Replace(tone, "Crunch", "Vintage", 1)
					}
					io.WriteString(w, tone)
				case "/api/v1/models":
					pages.Add(1)
					if q.Get("architecture") != "1" || q.Get("tone_id") != "42" || q.Get("page") != "1" {
						t.Error("unexpected models request")
					}
					io.WriteString(w, `{"page":1,"page_size":3,"total":2,"total_pages":1,"data":[{"id":13,"tone_id":42,"name":"Crunch","architecture_version":1},{"id":9,"tone_id":42,"name":"Crunch","architecture_version":1,"content_hash":"weights-only"}]}`)
				case "/api/v1/models/9":
					if mode == "limit" {
						w.Header().Set("Retry-After", "120")
						w.WriteHeader(429)
						return
					}
					origin, name := "http://"+r.Host, "Crunch"
					if mode == "changed" {
						name = "new"
					}
					if mode == "foreign" {
						origin = other.URL
					}
					weights := "weights-only"
					switch mode {
					case "changed weights":
						weights = "different"
					case "missing weights":
						weights = ""
					}
					fmt.Fprintf(w, `{"id":9,"tone_id":42,"name":%q,"architecture_version":1,"content_hash":%q,"model_url":"%s/files/9"}`, name, weights, origin)
				case "/files/9":
					files.Add(1)
					if mode == "bad digest" {
						w.Write(append(bytes.Clone(data), ' '))
						return
					}
					w.Write(data)
				default:
					t.Error("unexpected request", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer mockServer.Close()
			mock, err := tone3000.NewMock(mockServer.URL, "fixture", func(ctx context.Context, raw string) error {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
				if err != nil {
					return err
				}
				resp, err := mockServer.Client().Do(req)
				if err != nil {
					return err
				}
				return resp.Body.Close()
			})
			if err != nil {
				t.Fatal(err)
			}
			scratch := t.TempDir()
			p.amp.tone3000Fixture = &tone3000Fixture{mock: mock, pin: func(tone, model int64) string {
				if tone != 42 || model != 9 {
					t.Fatal("wrong pin")
				}
				return fixtureDigest
			}, stage: fixturePublisher(dir, scratch)}
			dest := filepath.Join(dir, "42-9.nam")
			if mode == "collision" {
				if err := os.WriteFile(dest, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			defer func() {
				if p.controls != controls || p.amp.Next != nil || !p.muted || foreign.Load() != 0 || files.Load() > 1 || pages.Load() > 1 {
					t.Error("side effect or repeated request")
				}
				if tmp, err := os.ReadDir(scratch); err != nil || len(tmp) != 0 {
					t.Error("left temporary files", tmp, err)
				}
				entries, err := os.ReadDir(dir)
				want := 0
				switch mode {
				case "ok", "unknown":
					want = 2
				case "collision":
					want = 1
					if got, _ := os.ReadFile(dest); string(got) != "original" {
						t.Error("overwritten")
					}
				}
				if err != nil || len(entries) != want {
					t.Error(entries, err)
				}
				if strings.Contains(p.View().Content, "mock-bearer") {
					t.Error("credential exposed")
				}
			}()
			deliverAmp(t, &p, sendLibrary(&p, 'o'))
			sendLibrary(&p, tea.KeyTab)
			sendLibrary(&p, tea.KeyTab)
			checkLibraryView(t, p, "1 Clean", "2 Crunch", "3 High Gain")
			pick, wantTag := '2', "Crunch"
			switch mode {
			case "ok":
				pick, wantTag = '3', "High Gain"
			case "unknown":
				pick = '1'
			}
			deliverAmp(t, &p, sendLibrary(&p, pick))
			if pages.Load() != 0 || files.Load() != 0 {
				t.Fatal("prefetch")
			}
			switch mode {
			case "cancel", "denied", "state":
				if exchanges.Load() != 0 || details.Load() != 0 || p.chooser.get.flow != nil {
					t.Fatal("exchanged rejected callback")
				}
				return
			case "private", "missing credit":
				if p.chooser.get.flow != nil {
					t.Fatal("accepted incomplete detail")
				}
				return
			}
			if mode == "unknown" {
				checkLibraryView(t, p, "Tag Unknown")
			} else {
				checkLibraryView(t, p, "Tag match", wantTag)
			}
			deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
			if sendLibrary(&p, tea.KeyEnter) != nil {
				t.Fatal("default selection")
			}
			sendLibrary(&p, tea.KeyDown)
			sendLibrary(&p, tea.KeyDown)
			checkLibraryView(t, p, "› #9 Crunch", "Maker")
			sendLibrary(&p, tea.KeyEnter)
			checkLibraryView(t, p, "Tone #42", "Model #9", "Terms", "Download & Add")
			applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyEnter, IsRepeat: true})
			if files.Load() != 0 || details.Load() != 1 {
				t.Fatal("fetched before approval")
			}
			cmd := sendLibrary(&p, 'y')
			if cmd == nil || sendLibrary(&p, 'y') != nil || sendLibrary(&p, tea.KeyEnter) != nil {
				t.Fatal("duplicate confirmation")
			}
			result := cmd()
			switch mode {
			case "reopened":
				sendLibrary(&p, tea.KeyEsc)
				if sendLibrary(&p, '1') == nil {
					t.Fatal("new request missing")
				}
			case "late":
				sendLibrary(&p, tea.KeyEsc)
			case "quit":
				sendLibrary(&p, 'q')
			case "blur":
				applyPackMessage(&p, tea.BlurMsg{})
			case "shrink":
				applyPackMessage(&p, tea.WindowSizeMsg{Width: 37, Height: 10})
			}
			started := make(chan struct{})
			resume := make(chan struct{})
			if mode == "saving" {
				publish := p.amp.tone3000Fixture.stage
				p.amp.tone3000Fixture.stage = func(ctx context.Context, asset tone3000.Artifact) (library.Entry, error) {
					close(started)
					<-resume
					return publish(ctx, asset)
				}
			}
			stage := applyPackMessage(&p, result)
			switch mode {
			case "ok", "unknown":
				deliverAmp(t, &p, stage)
				checkLibraryView(t, p, "[My Tones]", "› 42-9.nam", "Enter Load muted")
				e := p.chooser.info[p.chooser.selected]
				if e.CreditState != assetcredit.Verified || e.Author != "Maker" || e.Hash != fixtureDigest || e.Path != dest || files.Load() != 1 {
					t.Fatal(e)
				}
			case "reopened":
				if stage != nil || p.chooser.get.active == nil || p.chooser.get.preference != "Clean" {
					t.Fatal("old result replaced new request")
				}
				sendLibrary(&p, tea.KeyEsc)
			case "saving":
				if stage == nil {
					t.Fatal("missing save worker")
				}
				done := make(chan tea.Msg, 1)
				go func() { done <- stage() }()
				select {
				case <-started:
				case <-done:
					t.Fatal("save worker did not start")
				}
				sendLibrary(&p, 'm')
				close(resume)
				applyPackMessage(&p, <-done)
				if p.chooser.get != nil || p.chooser.tab != tabGet {
					t.Fatal("applied canceled save")
				}
			case "before save":
				sendLibrary(&p, tea.KeyEsc)
				deliverAmp(t, &p, stage)
			case "collision":
				deliverAmp(t, &p, stage)
				checkLibraryView(t, p, "Name changed")
			case "limit":
				checkLibraryView(t, p, "Retry in")
				sendLibrary(&p, tea.KeyEsc)
				if sendLibrary(&p, '1') != nil {
					t.Fatal("retried early")
				}
			case "changed", "changed weights", "missing weights", "changed tags", "foreign":
				if p.chooser.get.flow != nil || len(p.chooser.get.page.Models) != 0 {
					t.Fatal("stale model still selectable")
				}
				if files.Load() != 0 || stage != nil {
					t.Fatal("fetched changed model")
				}
			default:
				if stage != nil || files.Load() != 1 {
					t.Fatal("published stale or invalid response")
				}
			}
		})
	}
}

func TestGetNAMReleaseIsManual(t *testing.T) {
	p := ampPanel(t.TempDir())
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyTab)
	for _, key := range "123" {
		if sendLibrary(&p, key) != nil || p.chooser.get != nil {
			t.Fatal("release entered fixture flow")
		}
	}
	checkLibraryView(t, p, "Open local .nam", "https://www.tone3000.com")
}
