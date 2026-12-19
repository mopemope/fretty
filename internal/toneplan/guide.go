package toneplan

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

type guideRequest struct {
	Query string `json:"query"`
	Amp   *Ref   `json:"amp"`
	Cab   *Ref   `json:"cab"`
}

// GuideResult extends only guide replies. PlanResult is the complete, unchanged
// input for evaluate or stage, never the surrounding guide.
type GuideResult struct {
	Status     string  `json:"status"`
	NextAction string  `json:"next_action"`
	Message    string  `json:"message"`
	Candidates []Asset `json:"candidates"`
	HasMore    bool    `json:"has_more"`
	PlanResult *Result `json:"plan_result,omitempty"`
	Link       string  `json:"link,omitempty"`
}

var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

func (q guideRequest) valid() bool {
	if clean(q.Query) != q.Query {
		return false
	}
	for _, r := range []*Ref{q.Amp, q.Cab} {
		if r != nil && (!digestPattern.MatchString(r.ID) || !digestPattern.MatchString(r.SHA)) {
			return false
		}
	}
	if q.Cab != nil && (q.Amp == nil || q.Amp.Role != "amp_head" || q.Cab.Role != "cab") {
		return false
	}
	return q.Amp == nil || slices.Contains([]string{"", "要確認", "amp_cab", "amp_head"}, q.Amp.Role)
}

func guidance(status, action, message string) Result {
	return Result{Version: 1, Code: "ok", GuideResult: &GuideResult{Status: status, NextAction: action, Message: message}}
}

func guideError(err error, action, message string) Result {
	r := guidance(err.Error(), action, message)
	r.Code = r.Status
	return r
}

// Guide uses a fresh snapshot for each call. Only verified receipts supply a saved role.
func Guide(ctx context.Context, data []byte) Result {
	var q guideRequest
	if Decode(data, &q) != nil || !q.valid() {
		return InvalidRequest("guide")
	}
	cfg, c, err := catalog(ctx)
	switch err {
	case nil, NoMatch:
	case ConfigError:
		return guideError(err, "check_config", "Check fretty config paths and the device configuration.")
	case cancelled:
		return guideError(err, "retry", "Request cancelled.")
	default:
		return guideError(libraryError, "check_library", "Check folder access and Library exclusions.")
	}
	available := false
	if c != nil {
		_, available = c.NAMFolder()
	}
	if q.Amp != nil {
		if !available {
			return reselect()
		}
		return selectedGuide(c, q, cfg.Audio)
	}
	if cfg.ModelDir == "" {
		return guidance("model_dir_unset", "configure_folder", "Set model_dir in the device configuration and refresh with F5.")
	}
	if !available {
		return guidance("model_dir_missing", "check_folder", "Create or correct the configured NAM folder and refresh with F5.")
	}
	return rankedGuide(ctx, c, q.Query, cfg.Audio)
}

func reselect() Result {
	return guidance(Changed.Error(), "reselect", "Search again and reselect the current files.")
}

func confirmRole() Result {
	return guidance(Unknown.Error(), "confirm_role", "Does the selected capture include a cabinet (Full Rig), or is it a Head?")
}

func selectedGuide(c *library.Catalog, q guideRequest, audio config.Audio) Result {
	amp := *q.Amp
	e, _, err := referencedEntry(c, amp, "nam")
	if err != nil {
		return reselect()
	}
	if q.Query != "" && relevance(searchFields(e, audio), strings.Fields(strings.ToLower(q.Query))) == 0 {
		return broaden()
	}
	if (amp.Role == "" || amp.Role == "要確認") && e.Role != "" {
		amp.Role = e.Role
	}
	if amp.Role == "" || amp.Role == "要確認" {
		return confirmRole()
	}
	if amp.Role == "amp_head" && q.Cab == nil {
		return guidance(Missing.Error(), "select_cab", "Search local IRs with tone_search and confirm a cabinet IR, or add one manually.")
	}
	base := PlanSpec{Version: 1, Amp: amp, Cab: q.Cab}
	bass, treble := base, base
	bass.Bass, treble.Treble = -2, -2
	plan := Plan(c, []PlanSpec{base, bass, treble})
	if plan.Code == Changed.Error() {
		return reselect()
	}
	if plan.Code != "ok" {
		return guidance(plan.Code, "check_assets", "Check model and cabinet compatibility before comparing.")
	}
	r := guidance("ready", "evaluate", "Compare the original, bass cut and treble cut offline using only plan_result.")
	r.PlanResult = &plan
	return r
}

func broaden() Result {
	return guidance(NoMatch.Error(), "broaden_search", "Try fewer terms or an empty query.")
}

// All query words must match. Whole fields outrank whole words, then substrings.
func relevance(fields, words []string) int {
	if len(words) == 0 {
		return 1
	}
	phrase := strings.Join(words, " ")
	for _, field := range fields {
		if strings.EqualFold(field, phrase) || strings.EqualFold(field, phrase+".nam") {
			return 3
		}
	}
	text := strings.ToLower(strings.Join(fields, " "))
	tokens := strings.Fields(text)
	score := 2
	for _, word := range words {
		if !strings.Contains(text, word) {
			return 0
		}
		if !slices.Contains(tokens, word) {
			score = 1
		}
	}
	return score
}

func rankedGuide(ctx context.Context, c *library.Catalog, query string, audio config.Audio) Result {
	words := strings.Fields(strings.ToLower(query))
	var ranks [4][]Asset
	available, changedMatch := false, false
	for _, e := range c.Entries {
		if ctx.Err() != nil {
			return guideError(cancelled, "retry", "Request cancelled.")
		}
		if e.Kind != "nam" {
			continue
		}
		fields := searchFields(e, audio)
		score := relevance(fields, words)
		if score == 0 && available {
			continue
		}
		a, err := candidate(e, fields[0], audio)
		if err != nil {
			changedMatch = changedMatch || score > 0
			continue
		}
		available = true
		// ScanConfig already orders ties by path. Keep just one overflow item per rank.
		if score > 0 && len(ranks[score]) < 4 {
			ranks[score] = append(ranks[score], a)
		}
	}
	matches := slices.Concat(ranks[3], ranks[2], ranks[1])
	if len(matches) == 0 && changedMatch {
		return guidance(Changed.Error(), "check_import", "Check the matching NAM and its import record before searching again.")
	}
	if !available {
		r := guidance("no_nam", "find_online", "No local NAM. Open link, check the terms and download one Amp + Cab NAM. In fretty tui choose it under o Tones, Get NAM. Press Enter to load muted, then o and k to keep it.")
		r.Link = SearchLink(query, audio)
		return r
	}
	if len(matches) == 0 {
		r := broaden()
		r.Link = SearchLink(query, audio)
		return r
	}
	r := confirmRole()
	if len(matches) > 1 || matches[0].Role != "要確認" {
		r = guidance("candidates", "select_model", "Choose a metadata match. Playback has not been checked.")
	}
	r.Count = min(3, len(matches))
	r.HasMore = len(matches) > r.Count
	r.Candidates = matches[:r.Count]
	return r
}
