package toneplan

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/riff"
)

// All dimensions are ratios in dB. The overall output gain and the
// number of samples over full scale are deliberately not ranking inputs.
type Features struct {
	Low     float64 `json:"low_db"`
	Mid     float64 `json:"mid_db"`
	High    float64 `json:"high_db"`
	PalmLow float64 `json:"palm_low_db"`
	Picking float64 `json:"hard_minus_soft_db"`
	Sustain float64 `json:"hard_decay_db"`
	Crest   float64 `json:"hard_crest_db"`
}

type Profile struct {
	RenderDetails
	TruePeak    float64      `json:"true_peak"`
	Asset       Asset        `json:"asset"`
	Features    Features     `json:"features,omitzero"`
	Performance *Performance `json:"performance,omitempty"`
	Clips       int          `json:"clip_samples"`
}

type ToneMatch struct {
	Profile
	Delta    Features `json:"vs_reference"`
	Distance float64  `json:"distance_db"`
}

var noSignal = errors.New("no_comparable_audio")

// NAMSet preserves filter order and counts identical content once. Keep
// the alternate paths in case the first copy has moved or has a bad receipt.
type NAMSet struct {
	index  map[string]int
	groups [][]namCopy
}

type namCopy struct {
	row   int
	entry library.Entry
}

func (s *NAMSet) Add(row int, e library.Entry) {
	if e.Kind != "nam" {
		return
	}
	if s.index == nil {
		s.index = make(map[string]int)
	}
	i, ok := s.index[e.Hash]
	if !ok {
		i = len(s.groups)
		s.index[e.Hash] = i
		s.groups = append(s.groups, nil)
	}
	s.groups[i] = append(s.groups[i], namCopy{row, e})
}

func (s *NAMSet) Len() int { return len(s.groups) }

// Measure returns the original row of the verified copy. Failures of
// the actual model are common to all copies, so only retry path errors.
func (s *NAMSet) Measure(ctx context.Context, i int, audio config.Audio) (Profile, int, error) {
	return s.measure(ctx, i, audio, renderContext{})
}

func (s *NAMSet) measure(ctx context.Context, i int, audio config.Audio, opts renderContext) (Profile, int, error) {
	for _, copy := range s.groups[i] {
		profile, err := measureNAM(ctx, copy.entry, audio, opts)
		if err != Changed {
			return profile, copy.row, err
		}
	}
	return Profile{}, 0, Changed
}

// Always construct a private default-size instance from checked bytes.
// The TUI and requests without overrides keep their raw mono path.
func measureNAM(ctx context.Context, e library.Entry, audio config.Audio, opts renderContext) (Profile, error) {
	if ctx.Err() != nil {
		return Profile{}, cancelled
	}
	if e.Kind != "nam" || !dsp.DirectAssetPath(e.Path) {
		return Profile{}, Changed
	}
	asset, err := candidate(e, safeField(e.Name, audio), audio)
	if err != nil {
		return Profile{}, err
	}
	b := e.Block("nam")
	b.ToneAsset = true
	data, _, err := b.ReadAsset()
	if err != nil {
		return Profile{}, Changed
	}
	if ctx.Err() != nil {
		return Profile{}, cancelled
	}
	if opts.take != nil || opts.request != (RenderSettings{}) {
		p, _, err := opts.profile(ctx, config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{b}}})
		p.Asset = asset
		return p, err
	}
	m, err := dsp.NewNAM(data)
	if err != nil {
		return Profile{}, Unsupported
	}
	m.SetGains(0, 0)
	m.SetMuted(false)
	dry := evaluationRiff()
	wet := make([]float32, len(dry))
	for i := 0; i < len(dry); i += 128 {
		if ctx.Err() != nil {
			return Profile{}, cancelled
		}
		end := min(i+128, len(dry))
		if ok, muted := m.ProcessBlock(wet[i:end], dry[i:end]); !ok || muted {
			return Profile{}, Unsupported
		}
	}
	v, err := features(wet)
	if err != nil {
		return Profile{}, err
	}
	p := Profile{Asset: asset, Features: v, TruePeak: monoTruePeak(wet)}
	for _, x := range wet {
		if x >= 1 || x <= -1 {
			p.Clips++
		}
	}
	return p, nil
}

// Use the evaluation timeline, including the latency flush. Keep the tail
// out of the seven ratios, but include it in the recommendation peak check.
func (opts renderContext) profile(ctx context.Context, preset config.Preset) (Profile, *CabLevels, error) {
	if opts.take != nil {
		return opts.takeProfile(ctx, preset)
	}
	n := len(evaluationRiff())
	frames := n + opts.tailFrames()
	out := stereo{make([]float32, frames), make([]float32, frames)}
	m := opts.render(ctx, preset, out)
	if ctx.Err() != nil {
		return Profile{}, nil, cancelled
	}
	switch m.Code {
	case "ok", "clipped":
	case "silent":
		return Profile{}, nil, noSignal
	default:
		return Profile{}, nil, Unsupported
	}
	p := Profile{RenderDetails: m.RenderDetails, TruePeak: m.TruePeak, Clips: m.Left.Clips}
	var levels *CabLevels
	channels := [][]float32{out[0][:n]}
	if len(preset.Rig.Blocks) > 1 {
		channels = append(channels, out[1][:n])
		p.Clips += m.Right.Clips
		levels = cabLevels(m)
	}
	var err error
	p.Features, err = features(channels...)
	return p, levels, err
}

func (p Profile) clipped() bool {
	return p.Clips > 0 || p.TruePeak >= 1 || p.Tail != nil && p.Tail.FullPeak >= 1
}

// Window-relative means keep a fixed model bias out of bass, picking
// and decay estimates. The silence section is not part of the spectrum.
func centered(x []float32) (mean, rms, peak float64) {
	for _, s := range x {
		mean += float64(s)
	}
	mean /= float64(len(x))
	for _, s := range x {
		y := float64(s) - mean
		rms += y * y
		peak = max(peak, math.Abs(y))
	}
	return mean, math.Sqrt(rms / float64(len(x))), peak
}

// Pool energy across channels, with independent DC and filter histories.
// A polarity-inverted cab channel must still contribute its full power.
func features(channels ...[]float32) (Features, error) {
	var v Features
	var power [3]float64
	var soft, hard, energy float64
	// Floor each relative level at -60 dB. A closed gate at the end
	// of a note should not yield a non-finite decay.
	db := func(a, b float64) float64 { return 20 * math.Log10(max(.001, a/b)) }
	for _, section := range riff.Sections() {
		if section.Name == "silence" {
			continue
		}
		var rms, peak, attack, tail float64
		var bands [3]float64
		frames := section.End - section.Start
		for _, samples := range channels {
			x := samples[section.Start:section.End]
			mean, level, p := centered(x)
			rms = math.Hypot(rms, level)
			peak = max(peak, p)
			if section.Name == "hard" {
				_, first, _ := centered(x[:edgeFrames])
				_, last, _ := centered(x[len(x)-edgeFrames:])
				attack = math.Hypot(attack, first)
				tail = math.Hypot(tail, last)
			}
			var state bandState
			for _, s := range x {
				low, mid, high := state.split(float64(s) - mean)
				bands[0] += low * low
				bands[1] += mid * mid
				bands[2] += high * high
			}
		}
		if rms <= 0 || math.IsNaN(rms) || math.IsInf(rms, 0) {
			return Features{}, noSignal
		}
		energy += rms * rms * float64(frames)
		for i := range bands {
			power[i] += bands[i]
		}
		switch section.Name {
		case "soft":
			soft = rms
		case "hard":
			hard = rms
			v.Sustain = db(tail, max(attack, rms*.001))
			v.Crest = db(peak, rms/math.Sqrt(float64(len(channels))))
		case "palm":
			v.PalmLow = db(math.Sqrt(bands[0]/float64(frames)), rms)
		}
	}
	v.Low = db(math.Sqrt(power[0]), math.Sqrt(energy))
	v.Mid = db(math.Sqrt(power[1]), math.Sqrt(energy))
	v.High = db(math.Sqrt(power[2]), math.Sqrt(energy))
	v.Picking = db(hard, soft)
	return v, nil
}

func SimilarGoals() []string {
	return []string{"similar", "tighter", "responsive", "tighter_responsive", "warmer", "brighter", "sustain"}
}

// Values are measured differences from the reference even for a shifted
// target. The distance is a heuristic, not a perceptual percentage.
func MatchTone(reference Features, p Profile, goal string) ToneMatch {
	x := p.Features
	d := Features{x.Low - reference.Low, x.Mid - reference.Mid, x.High - reference.High, x.PalmLow - reference.PalmLow, x.Picking - reference.Picking, x.Sustain - reference.Sustain, x.Crest - reference.Crest}
	residual := d
	switch goal {
	case "tighter", "tighter_responsive":
		residual.PalmLow += 2
		residual.Low++
	case "warmer":
		residual.High += 2
	case "brighter":
		residual.High -= 2
	case "sustain":
		residual.Sustain -= 3
	}
	if goal == "responsive" || goal == "tighter_responsive" {
		residual.Picking -= 2
	}
	sum := 0.
	for _, n := range []float64{residual.Low, residual.Mid, residual.High, residual.PalmLow, residual.Picking, residual.Sustain, residual.Crest} {
		sum += n * n
	}
	return ToneMatch{Profile: p, Delta: d, Distance: math.Sqrt(sum / 7)}
}

func CompareMatches(a, b ToneMatch) int {
	if n := cmp.Compare(a.Distance, b.Distance); n != 0 {
		return n
	}
	return cmp.Compare(a.Asset.ID, b.Asset.ID)
}

const SimilarPage = 16

type similarRequest struct {
	RenderSettings
	Reference struct {
		ID  string `json:"id"`
		SHA string `json:"sha256"`
	} `json:"reference"`
	Goal   string `json:"goal"`
	Query  string `json:"query"`
	Offset int    `json:"offset"`
	Limit  *int   `json:"limit"`
}

type Similarity struct {
	Reference Profile     `json:"reference"`
	Goal      string      `json:"goal"`
	Matches   []ToneMatch `json:"matches"`
	Examined  int         `json:"examined"`
	Skipped   int         `json:"skipped"`
	Total     int         `json:"total"`
	Next      int         `json:"next_offset,omitzero"`
}

func similar(ctx context.Context, data []byte) Result {
	q := similarRequest{Goal: "similar"}
	if Decode(data, &q) != nil {
		return InvalidRequest("similar")
	}
	digest := func(s string) bool { return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == "" }
	if !q.validRender() || !digest(q.Reference.ID) || !digest(q.Reference.SHA) ||
		clean(q.Query) != q.Query || !slices.Contains(SimilarGoals(), q.Goal) ||
		q.Offset < 0 || q.Limit != nil && (*q.Limit < 1 || *q.Limit > 5) {
		return InvalidRequest("similar")
	}
	cfg, c, err := catalog(ctx, "nam")
	if err != nil {
		return Failure(err)
	}
	return q.rank(ctx, c, cfg.Audio)
}

func (q similarRequest) rank(ctx context.Context, c *library.Catalog, audio config.Audio) Result {
	filter := searchFilter{audio: audio}
	words := strings.Fields(strings.ToLower(q.Query))
	var ref library.Entry
	var candidates NAMSet
	report := &Similarity{Goal: q.Goal}
	for i, e := range c.Entries {
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		if e.Kind != "nam" {
			continue
		}
		if e.Hash == q.Reference.SHA {
			if id(e) == q.Reference.ID {
				ref = e
			}
			continue
		}
		if len(words) > 0 && !matchesWords(filter.fields(e), words) {
			continue
		}
		candidates.Add(i, e)
	}
	if ref.Path == "" {
		return Failure(Changed)
	}
	opts := q.RenderSettings.context(audio.AutoNAMDBu)
	profile, err := measureNAM(ctx, ref, audio, opts)
	if err == noSignal {
		return Result{Version: 1, Code: noSignal.Error(), Hints: []string{"Choose a reference with an audible response in each test section."}}
	}
	if err != nil {
		return Failure(err)
	}
	report.Reference = profile
	report.Total = candidates.Len()
	start := min(q.Offset, report.Total)
	end := min(start+SimilarPage, report.Total)
	for i := start; i < end; i++ {
		p, _, err := candidates.measure(ctx, i, audio, opts)
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		report.Examined++
		if err != nil {
			report.Skipped++
			continue
		}
		report.Matches = append(report.Matches, MatchTone(profile.Features, p, q.Goal))
	}
	slices.SortFunc(report.Matches, CompareMatches)
	limit := 5
	if q.Limit != nil {
		limit = *q.Limit
	}
	report.Matches = report.Matches[:min(limit, len(report.Matches))]
	r := Result{Version: 1, Code: "ok", Count: len(report.Matches), Similarity: report}
	opts.report(&r)
	if end < report.Total {
		report.Next = end
		r.Hints = append(r.Hints, "Page only. Continue with next_offset and merge by ascending distance_db.")
	}
	if r.Count == 0 {
		r.Hints = append(r.Hints, "No comparable distinct NAM on this page. Check the filter and skipped count.")
	}
	return r
}
