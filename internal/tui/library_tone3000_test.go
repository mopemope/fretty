package tui

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tone3000"
)

func TestLibraryTone3000DisabledByDefault(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, 'i')
	sendLibrary(&p, tea.KeyF7)
	checkLibraryView(t, p, "TONE3000", "Integration unavailable", "Esc Back")
	if sendLibrary(&p, tea.KeyEnter) != nil {
		t.Fatal("opened a browser from the default config")
	}
}

func TestLibraryTone3000FetchAndAuditionAreSeparate(t *testing.T) {
	p, s := packPanel(t, true)
	sendLibrary(&p, tea.KeyEsc)
	original := p.currentPreset()
	draft := p.browser.draft.Preset
	initial := p.controls

	const model = `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"metadata":{"name":"Fixture","loudness":-20},"weights":[0.5]}`
	var pageRequests, fileRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/oauth/authorize":
			q := r.URL.Query()
			if q.Get("prompt") != "load_tone" || q.Get("tone_id") != "7" || q.Get("code_challenge_method") != "S256" {
				t.Error("invalid authorization request")
			}
			uri, err := url.Parse(q.Get("redirect_uri"))
			if err != nil {
				t.Error(err)
				return
			}
			uri.RawQuery = url.Values{"state": {q.Get("state")}, "code": {"test-code"}, "tone_id": {"42"}}.Encode()
			http.Redirect(w, r, uri.String(), http.StatusFound)
		case "/api/v1/oauth/token":
			io.WriteString(w, `{"token_type":"Bearer","access_token":"mock-credential","expires_in":90}`)
		case "/api/v1/tones/42":
			io.WriteString(w, `{"id":42,"is_public":true,"title":"Mock Tone","gear":"head","format":"nam","license":"CC BY","user":{"id":81,"username":"Author"},"url":"https://example.invalid/tones/42"}`)
		case "/api/v1/models":
			pageRequests.Add(1)
			if r.URL.Query().Get("architecture") != "1" {
				t.Error("missing explicit architecture")
			}
			if r.URL.Query().Get("page") == "2" {
				io.WriteString(w, `{"data":[{"id":4,"tone_id":42,"name":"Mid","architecture_version":1}],"page":2,"page_size":3,"total":4,"total_pages":2}`)
			} else {
				io.WriteString(w, `{"data":[{"id":1,"tone_id":42,"name":"A","architecture_version":1},{"id":2,"tone_id":42,"name":"B","architecture_version":1},{"id":3,"tone_id":42,"name":"C","architecture_version":1}],"page":1,"page_size":3,"total":4,"total_pages":2}`)
			}
		case "/api/v1/models/4":
			fmt.Fprintf(w, `{"id":4,"tone_id":42,"name":"Mid","architecture_version":1,"model_url":"http://%s/files/4"}`, r.Host)
		case "/files/4":
			fileRequests.Add(1)
			io.WriteString(w, model)
		default:
			t.Error("unexpected fixture path", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	mock, err := tone3000.NewMock(server.URL, "fixture-client", func(ctx context.Context, path string) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(t.TempDir(), "single-model.nam")
	p.browser.tone3000Fixture = &tone3000Fixture{mock: mock, knownID: 7,
		pin: func(toneID, modelID int64) string {
			if toneID != 42 || modelID != 4 {
				t.Fatal("unexpected selection")
			}
			return fmt.Sprintf("%x", sha256.Sum256([]byte(model)))
		},
		stage: func(_ context.Context, a tone3000.Artifact) (library.Entry, error) {
			return library.Entry{Path: scratch}, os.WriteFile(scratch, a.Data, 0600)
		},
	}
	press := func(key rune) {
		t.Helper()
		if cmd := sendLibrary(&p, key); cmd != nil {
			applyPackMessage(&p, cmd())
		}
	}
	press(tea.KeyF7)
	press(tea.KeyEnter)
	checkLibraryView(t, p, "Replacement Tone 42", "y Approve", "Author")
	press(tea.KeyEnter)
	if pageRequests.Load() != 0 || !p.muted {
		t.Fatal("replacement was assumed or browser opened live")
	}
	press('y')
	press(tea.KeyEnter)
	press(tea.KeyRight)
	press(tea.KeyRight)
	press(tea.KeyEnter)
	if pageRequests.Load() != 2 || fileRequests.Load() != 0 {
		t.Fatal("unexpected fetch")
	}
	press(tea.KeyDown)
	press(tea.KeyEnter)
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'y', IsRepeat: true})
	if fileRequests.Load() != 0 {
		t.Fatal("held key fetched model")
	}
	press('y')
	checkLibraryView(t, p, "Verified fixture", "Enter Stage candidate")
	if fileRequests.Load() != 1 || p.controls != initial || p.browser.draft.Preset.Rig != draft.Rig || s.Next != nil {
		t.Fatal("download switched or edited the Rig")
	}
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatal("download was staged early", err)
	}

	press(tea.KeyEnter)
	checkLibraryView(t, p, "TONE3000 fixture", "Target 2 middle")
	press(tea.KeyEnter)
	if s.Next == nil || !s.Next.Mono.Muted() || s.Next.Preset.Rig.Blocks[1].File != scratch ||
		!reflect.DeepEqual(original.Rig.Blocks[0], s.Next.Preset.Rig.Blocks[0]) {
		t.Fatal("fixture did not reach the intended muted candidate")
	}
	p = sessionPanel(s.Next, s)
	s.Next = nil
	checkLibraryView(t, p, "Muted restart", "Keep unavailable", "Preview only")
	press('y')
	if p.browser.draft.Preset.Rig != draft.Rig {
		t.Fatal("kept ephemeral fixture")
	}
	press('n')
	if s.Next == nil || !s.Next.Mono.Muted() || !reflect.DeepEqual(s.Next.Preset.Rig, original.Rig) {
		t.Fatal("original was lost")
	}
}

func TestLibraryTone3000LateBrowserReplyDoesNotAffectMuteOrQuit(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	started := make(chan struct{})
	mock, err := tone3000.NewMock("http://127.0.0.1:1", "fixture", func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	p.browser.tone3000Fixture = &tone3000Fixture{mock: mock}
	sendLibrary(&p, tea.KeyF7)
	cmd := sendLibrary(&p, tea.KeyEnter)
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case <-started:
	case msg := <-done:
		t.Fatalf("loopback opener did not start: %v", msg)
	}
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !p.quitting || !p.muted || !p.controls.Muted() {
		t.Fatal("exit waited for OAuth")
	}
	applyPackMessage(&p, <-done)
	if s.Next != nil || s.Return != nil || p.browser.tone3000 != nil {
		t.Fatal("applied a canceled browser reply")
	}
}

func TestTone3000InterruptedStage(t *testing.T) {
	for _, reason := range []string{"escape", "blur", "shrink", "mute", "shutdown"} {
		t.Run(reason, func(t *testing.T) {
			p, _ := testLibrary(t)
			ctx, cancel := context.WithCancel(t.Context())
			p.scanCtx = ctx
			defer cancel()
			sendLibrary(&p, 'i')
			called := false
			p.browser.tone3000Fixture = &tone3000Fixture{stage: func(context.Context, tone3000.Artifact) (library.Entry, error) {
				called = true
				return library.Entry{Path: "late.nam"}, nil
			}}
			sendLibrary(&p, tea.KeyF7)
			v := p.browser.tone3000
			v.artifact = &tone3000.Artifact{Kind: "nam"}
			cmd := sendLibrary(&p, tea.KeyEnter)
			if cmd == nil {
				t.Fatal("missing stage request")
			}
			req := v.active
			switch reason {
			case "escape":
				sendLibrary(&p, tea.KeyEsc)
			case "mute":
				sendLibrary(&p, 'm')
			case "blur":
				applyPackMessage(&p, tea.BlurMsg{})
				applyPackMessage(&p, tea.FocusMsg{})
			case "shrink":
				applyPackMessage(&p, tea.WindowSizeMsg{Width: 37, Height: 10})
				applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
			case "shutdown":
				cancel()
			}
			// Simulate a successful result queued just before interruption.
			applyPackMessage(&p, tone3000Result{request: req, entry: library.Entry{Path: "late.nam", Kind: "nam"}})
			if p.browser.pack != nil || p.browser.tone3000 != nil || !p.muted {
				t.Fatal("late result reached stage picker")
			}
			applyPackMessage(&p, cmd())
			if called {
				t.Fatal("started a canceled stage")
			}
		})
	}
}
