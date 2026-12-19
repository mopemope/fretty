package tone3000

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	errRequest      = errors.New("invalid tone or model request")
	errResponse     = errors.New("invalid mock API response")
	errUnauthorized = errors.New("authorization required")
	errForbidden    = errors.New("private tone or access denied")
	errNotFound     = errors.New("tone or model not found or removed")
	errRateLimit    = errors.New("rate limited")
	errReplacement  = errors.New("confirm replacement tone first")
)

func validArchitecture(a string) bool { return a == "" || a == "1" || a == "2" }

func (s selection) get(ctx context.Context, path string, dst any) error {
	data, err := s.read(ctx, "/api/v1/"+path, 1<<20)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, dst) != nil {
		return errResponse
	}
	return ctx.Err()
}

// Only caller-built paths on the original mock origin are requested.
func (s selection) read(ctx context.Context, path string, limit int64) ([]byte, error) {
	if !strings.HasPrefix(path, "/") {
		return nil, errOrigin
	}
	client, err := mockClient(s.origin)
	if err != nil {
		return nil, err
	}
	if s.retryUntil != nil && time.Now().Before(*s.retryUntil) {
		return nil, &RateLimitError{Until: *s.retryUntil}
	}
	if !bearerToken.MatchString(s.accessToken) || !time.Now().Before(s.expiresAt) {
		return nil, errUnauthorized
	}
	deadline := time.Now().Add(15 * time.Second)
	if s.expiresAt.Before(deadline) {
		deadline = s.expiresAt
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.origin+path, nil)
	if err != nil {
		return nil, errRequest
	}
	req.Header.Set("Authorization", "Bearer "+s.accessToken)
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errResponse
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, errUnauthorized
	case http.StatusForbidden:
		return nil, errForbidden
	case http.StatusNotFound:
		return nil, errNotFound
	case http.StatusTooManyRequests:
		until := retryAfter(resp.Header.Get("Retry-After"), time.Now())
		if until.IsZero() {
			return nil, errRateLimit
		}
		if s.retryUntil != nil {
			*s.retryUntil = until
		}
		return nil, &RateLimitError{Until: until}
	default:
		return nil, errResponse
	}
	if resp.ContentLength > limit {
		return nil, errResponse
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || int64(len(data)) > limit {
		return nil, errResponse
	}
	return data, nil
}

type tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type tone struct {
	Tags        []tag          `json:"tags"`
	Error       jsontext.Value `json:"error"`
	ID          int64          `json:"id"`
	Public      bool           `json:"is_public"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Gear        string         `json:"gear"`
	Format      string         `json:"format"`
	License     string         `json:"license"`
	URL         string         `json:"url"`
	UserID      int64          `json:"user_id"`
	User        struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	} `json:"user"`
}

// A view belongs to one authorization. Calls are serialized by its owner.
type toneView struct {
	session            selection
	detail             tone
	pendingReplacement bool
	page               modelPage
	architecture       string
	chosen             model
}

// fmt does not call Format on an unexported nested session.
func (toneView) Format(w fmt.State, _ rune) { io.WriteString(w, "[tone view]") }

func (s selection) details(ctx context.Context) (*toneView, error) {
	if s.toneID <= 0 {
		return nil, errRequest
	}
	var t tone
	if err := s.get(ctx, "tones/"+strconv.FormatInt(s.toneID, 10), &t); err != nil {
		return nil, err
	}
	if t.Error != nil || t.ID != s.toneID {
		return nil, errResponse
	}
	if !t.Public {
		return nil, errForbidden
	}
	// Preserve both IDs for the pre-download comparison, including changes
	// where the public username stays the same.
	if t.UserID < 0 || t.User.ID < 0 || (t.UserID != 0 && t.User.ID != 0 && t.UserID != t.User.ID) {
		return nil, errResponse
	}
	u, err := url.Parse(t.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil, errResponse
	}
	for _, v := range []string{t.Title, t.Gear, t.User.Username, t.License} {
		if strings.TrimSpace(v) == "" {
			return nil, errResponse
		}
	}
	if t.Format != "nam" && t.Format != "ir" {
		return nil, errResponse
	}
	return &toneView{session: s, detail: t, pendingReplacement: s.requestedID != 0 && s.requestedID != t.ID}, nil
}

func (v *toneView) confirmReplacement(id int64) error {
	if !v.pendingReplacement || id != v.detail.ID {
		return errRequest
	}
	v.pendingReplacement = false
	return nil
}

// Discard model_url at this stage. Choosing a model does not fetch a file.
type model struct {
	// Compare the provider's weight identity when it was listed. This
	// cannot replace the independent digest of the complete file.
	ContentHash  string         `json:"content_hash"`
	ID           int64          `json:"id"`
	ToneID       int64          `json:"tone_id"`
	Name         string         `json:"name"`
	Architecture jsontext.Value `json:"architecture_version"`
}

func (m model) matchesArchitecture(architecture string) bool {
	a := string(m.Architecture)
	if architecture == "" {
		return a == "" || a == "null"
	}
	return a == architecture || a == strconv.Quote(architecture)
}

const pageSize = 3 // visible rows in the 38-column proposal

type modelPage struct {
	Data               []model
	Page, Total, Pages int
}

// A missing or null count must not turn a malformed response into an empty page.
type pageResponse struct {
	Error jsontext.Value `json:"error"`
	Data  []model        `json:"data"`
	Page  int            `json:"page"`
	Size  int            `json:"page_size"`
	Total *int           `json:"total"`
	Pages *int           `json:"total_pages"`
}

func (p pageResponse) valid(id int64, page int, architecture string) bool {
	if p.Error != nil || p.Page != page || p.Size != pageSize || p.Data == nil || p.Total == nil || p.Pages == nil {
		return false
	}
	total, pages := *p.Total, *p.Pages
	if total == 0 {
		return page == 1 && len(p.Data) == 0 && (pages == 0 || pages == 1)
	}
	if total < 0 || pages != 1+(total-1)/pageSize || page > pages ||
		len(p.Data) != min(pageSize, total-(page-1)*pageSize) {
		return false
	}
	for i, m := range p.Data {
		if m.ToneID != id || m.ID <= 0 || strings.TrimSpace(m.Name) == "" {
			return false
		}
		if !m.matchesArchitecture(architecture) {
			return false
		}
		for _, prev := range p.Data[:i] {
			if m.ID == prev.ID {
				return false
			}
		}
	}
	return true
}

// Load a single requested page. No automatic retries or background paging.
func (v *toneView) loadPage(ctx context.Context, page int, architecture string) error {
	if v.pendingReplacement {
		return errReplacement
	}
	if !validArchitecture(architecture) || page < 1 {
		return errRequest
	}
	// NAM queries always specify A1 or A2. IR queries omit the filter.
	if v.detail.Format == "nam" && architecture == "" || v.detail.Format == "ir" && architecture != "" {
		return errRequest
	}
	if page != 1 && (v.architecture != architecture || page > v.page.Pages) {
		return errRequest
	}
	v.chosen = model{}
	v.page = modelPage{}
	q := url.Values{
		"tone_id":   {strconv.FormatInt(v.detail.ID, 10)},
		"page":      {strconv.Itoa(page)},
		"page_size": {strconv.Itoa(pageSize)},
	}
	if architecture != "" {
		q.Set("architecture", architecture)
	}
	var p pageResponse
	if err := v.session.get(ctx, "models?"+q.Encode(), &p); err != nil {
		return err
	}
	if !p.valid(v.detail.ID, page, architecture) {
		return errResponse
	}
	v.page = modelPage{Data: p.Data, Page: p.Page, Total: *p.Total, Pages: *p.Pages}
	v.architecture = architecture
	return nil
}

func (v *toneView) choose(id int64) error {
	v.chosen = model{}
	for _, m := range v.page.Data {
		if m.ID == id {
			v.chosen = m
			return nil
		}
	}
	return errRequest
}
