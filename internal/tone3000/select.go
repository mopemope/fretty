// Package tone3000 exercises Select and Load Tone against a local mock only.
// It is not linked into the player.
package tone3000

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var (
	errOrigin   = errors.New("select requires a local mock and public client ID")
	errBrowser  = errors.New("select browser failed")
	errCallback = errors.New("invalid select callback")
	errExchange = errors.New("select token exchange failed")
)

// A zero toneID opens Select. A positive ID requests Load Tone.
type toneRequest struct {
	toneID       int64
	architecture string // optional browser filter for NAMs
}

type selection struct {
	origin      string
	requestedID int64
	toneID      int64
	accessToken string
	expiresAt   time.Time
}

// Do not expose credentials through ordinary diagnostic formatting.
func (selection) Format(w fmt.State, _ rune) { io.WriteString(w, "[select result]") }

type browserOpener func(context.Context, string) error

type callback struct {
	code   string
	toneID int64
	err    error
}

func randomValue() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func localOrigin(origin string) bool {
	addr, err := netip.ParseAddrPort(strings.TrimPrefix(origin, "http://"))
	return err == nil && origin == "http://"+addr.String() && addr.Addr().String() == "127.0.0.1" && addr.Port() != 0
}

// selectTone runs one authorization. open simulates the system browser and
// must respect ctx. Only the tests provide an opener.
func selectTone(ctx context.Context, origin, clientID string, request toneRequest, open browserOpener) (selection, error) {
	if !localOrigin(origin) || strings.TrimSpace(clientID) == "" {
		return selection{}, errOrigin
	}
	if request.toneID < 0 || !validArchitecture(request.architecture) {
		return selection{}, errRequest
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return selection{}, err
	}
	state, verifier := randomValue(), randomValue()
	digest := sha256.Sum256([]byte(verifier))
	params := url.Values{
		"client_id":             {clientID},
		"response_type":         {"code"},
		"prompt":                {"select_tone"},
		"state":                 {state},
		"code_challenge_method": {"S256"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(digest[:])},
	}
	if request.toneID > 0 {
		params.Set("prompt", "load_tone")
		params.Set("tone_id", strconv.FormatInt(request.toneID, 10))
	}
	if request.architecture != "" {
		params.Set("architecture", request.architecture)
	}
	cb, redirect := authorize(ctx, origin, params, open)
	if err := ctx.Err(); err != nil {
		return selection{}, err
	}
	if cb.err != nil {
		return selection{}, cb.err
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"redirect_uri":  {redirect},
		"code":          {cb.code},
		"code_verifier": {verifier},
	}
	result, err := exchange(ctx, origin, form)
	if ctx.Err() != nil {
		return selection{}, ctx.Err()
	}
	if err != nil {
		return selection{}, err
	}
	result.origin, result.requestedID = origin, request.toneID
	result.toneID = cb.toneID
	return result, nil
}

func authorize(ctx context.Context, origin string, params url.Values, open browserOpener) (callback, string) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return callback{err: errCallback}, ""
	}
	host := ln.Addr().String()
	redirect := "http://" + host + "/callback"
	params.Set("redirect_uri", redirect)
	done := make(chan callback, 1)
	var used atomic.Bool
	srv := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      5 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Connection", "close")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			if r.Method != "GET" || r.Host != host || r.URL.IsAbs() || r.URL.EscapedPath() != "/callback" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if !used.CompareAndSwap(false, true) {
				w.WriteHeader(http.StatusGone)
				return
			}
			cb := parseCallback(r.URL.RawQuery, params.Get("state"))
			// Close can run immediately after Flush, before net/http writes
			// the final chunk on handler return. Frame the whole reply now.
			const reply = "Return to FretTTY."
			w.Header().Set("Content-Length", strconv.Itoa(len(reply)))
			if cb.err != nil {
				w.WriteHeader(http.StatusBadRequest)
			} else {
				w.WriteHeader(http.StatusOK)
			}
			io.WriteString(w, reply)
			// An asynchronous opener may have returned before this request.
			// Flush the reply before the receiver closes the listener.
			http.NewResponseController(w).Flush()
			done <- cb
		}),
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		srv.Serve(ln)
	}()
	defer func() {
		srv.Close()
		<-stopped
	}()
	if err := open(ctx, origin+"/api/v1/oauth/authorize?"+params.Encode()); err != nil {
		return callback{err: errBrowser}, ""
	}
	select {
	case cb := <-done:
		return cb, redirect
	case <-ctx.Done():
		return callback{err: ctx.Err()}, ""
	case <-stopped:
		return callback{err: errCallback}, ""
	}
}

func parseCallback(raw, state string) callback {
	q, err := url.ParseQuery(raw)
	if err != nil || len(q["state"]) != 1 || q.Get("state") != state {
		return callback{err: errCallback}
	}
	// Closing the provider's window can return both canceled=true and a code.
	if q.Get("canceled") == "true" {
		return callback{err: context.Canceled}
	}
	id, err := strconv.ParseInt(q.Get("tone_id"), 10, 64)
	if err != nil || id <= 0 || len(q["tone_id"]) != 1 ||
		q.Has("error") || q.Has("canceled") || len(q["code"]) != 1 || strings.TrimSpace(q.Get("code")) == "" {
		return callback{err: errCallback}
	}
	return callback{code: q.Get("code"), toneID: id}
}

func mockClient() *http.Client {
	// No environment proxies or redirects, including 307/308 POST replays.
	return &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// RFC 6750 section 2.1 permits padding only at the end of a bearer token.
var bearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func exchange(ctx context.Context, origin string, form url.Values) (selection, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/v1/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return selection{}, errExchange
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	start := time.Now()
	resp, err := mockClient().Do(req)
	if err != nil {
		return selection{}, errExchange
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return selection{}, errExchange
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var token struct {
		Error   string `json:"error"`
		Access  string `json:"access_token"`
		Type    string `json:"token_type"`
		Seconds int32  `json:"expires_in"`
	}
	if err != nil || len(data) > limit || json.Unmarshal(data, &token) != nil || token.Error != "" ||
		!strings.EqualFold(token.Type, "bearer") || !bearerToken.MatchString(token.Access) || token.Seconds <= 0 {
		return selection{}, errExchange
	}
	expires := start.Add(time.Duration(token.Seconds) * time.Second)
	if !expires.After(time.Now()) {
		return selection{}, errExchange
	}
	return selection{accessToken: token.Access, expiresAt: expires}, nil
}
