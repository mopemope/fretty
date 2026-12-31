package dsp

import (
	"errors"
	"math"
)

const (
	MinDelayMS, MaxDelayMS                         = 1, 1500
	MaxDelayFeedback                               = .95
	MinCompressorThresholdDB                       = -60
	MinCompressorRatio, MaxCompressorRatio         = 1, 20
	MinAttackMS, MaxAttackMS                       = 1, 100
	MinCompressorReleaseMS, MaxCompressorReleaseMS = 10, 2000
	MaxMakeupDB                                    = 12
	MinChorusHz, MaxChorusHz                       = .1, 5
)

// FX are global Rig controls. Absent groups are bypassed and serialize away.
type FX struct {
	Tremolo    Tremolo    `json:"tremolo,omitzero"`
	Drive      Drive      `json:"drive,omitzero"`
	Compressor Compressor `json:"compressor,omitzero"`
	Chorus     Chorus     `json:"chorus,omitzero"`
	Delay      Delay      `json:"delay,omitzero"`
}

type Compressor struct {
	Enabled   bool `json:"enabled"`
	Threshold int  `json:"threshold_db"`
	Ratio     int  `json:"ratio"`
	Attack    int  `json:"attack_ms"`
	Release   int  `json:"release_ms"`
	Makeup    int  `json:"makeup_db"`
	Smooth    bool `json:"smooth,omitzero"`
}

func (c Compressor) activeMakeup() int {
	if !c.Enabled {
		return 0
	}
	return c.Makeup
}

type Chorus struct {
	Enabled bool    `json:"enabled"`
	Rate    float64 `json:"rate_hz"`
	Depth   int     `json:"depth_percent"`
	Width   int     `json:"width_percent,omitzero"`
	Mix     float32 `json:"mix"`
}

type Delay struct {
	QuickSwitch bool    `json:"quick_switch,omitzero"`
	Damping     int     `json:"damping_percent,omitzero"`
	Enabled     bool    `json:"enabled"`
	TimeMS      int     `json:"time_ms"`
	Sync        string  `json:"sync,omitzero"`
	Feedback    float32 `json:"feedback"`
	Mix         float32 `json:"mix"`
	Pre         bool    `json:"pre"`
	KeepDry     bool    `json:"keep_dry,omitzero"`
	Trails      bool    `json:"trails,omitzero"`
}

// WithDefaults supplies starting points for the editor without changing a saved Rig.
func (f FX) WithDefaults() FX {
	if f.Tremolo == (Tremolo{}) {
		f.Tremolo = Tremolo{Rate: 4, Depth: 40}
	}
	if f.Drive == (Drive{}) {
		f.Drive = Drive{GainDB: 12, LevelDB: -12, ToneHz: 5000, Mix: 100}
	}
	if f.Compressor == (Compressor{}) {
		f.Compressor = Compressor{Threshold: -18, Ratio: 4, Attack: 10, Release: 120}
	}
	if f.Chorus == (Chorus{}) {
		f.Chorus = Chorus{Rate: .8, Depth: 40, Mix: .3}
	}
	if f.Delay == (Delay{}) {
		f.Delay = Delay{TimeMS: 350, Feedback: .3, Mix: .25}
	}
	return f
}

func (f FX) Validate() error {
	f = f.WithDefaults()
	if t := f.Tremolo; !(t.Rate >= .1 && t.Rate <= 15) || t.Depth < 0 || t.Depth > 100 || t.Shape < 0 || t.Shape > 100 {
		return errors.New("invalid tremolo rate, depth or shape")
	}
	if hz := f.Drive.TightHz; hz != 0 && (hz < 60 || hz > 180) {
		return errors.New("Drive Tight must be off (0) or 60–180 Hz")
	}
	if v := f.Drive; v.GainDB < 0 || v.GainDB > 30 || v.ToneHz < 500 || v.ToneHz > 16000 || v.LevelDB < -36 || v.LevelDB > 0 || v.Mix < 0 || v.Mix > 100 {
		return errors.New("invalid drive gain, tone, level or mix")
	}
	c, h, d := f.Compressor, f.Chorus, f.Delay
	if c.Threshold < MinCompressorThresholdDB || c.Threshold > 0 || c.Ratio < MinCompressorRatio || c.Ratio > MaxCompressorRatio ||
		c.Attack < MinAttackMS || c.Attack > MaxAttackMS || c.Release < MinCompressorReleaseMS || c.Release > MaxCompressorReleaseMS ||
		c.Makeup < -MaxMakeupDB || c.Makeup > MaxMakeupDB {
		return errors.New("invalid compressor threshold, ratio, attack, release or makeup")
	}
	if !(h.Rate >= MinChorusHz && h.Rate <= MaxChorusHz) || h.Depth < 0 || h.Depth > 100 || h.Width < 0 || h.Width > 100 || !finite(h.Mix) || h.Mix < 0 || h.Mix > 1 {
		return errors.New("invalid chorus rate, depth, width or mix")
	}
	if d.Damping < 0 || d.Damping > 100 {
		return errors.New("invalid delay damping")
	}
	if d.TimeMS < MinDelayMS || d.TimeMS > MaxDelayMS || !finite(d.Feedback) || d.Feedback < 0 || d.Feedback > MaxDelayFeedback || !finite(d.Mix) || d.Mix < 0 || d.Mix > 1 {
		return errors.New("invalid delay time, feedback or mix")
	}
	switch d.Sync {
	case "", "1/4", "1/8.", "1/8", "1/16":
	default:
		return errors.New("invalid delay subdivision")
	}
	return nil
}

// Delay follows the session tempo even while rhythm playback is stopped.
func (c *Controls) SetDelayTempo(bpm int) {
	if bpm >= MinBPM && bpm <= MaxBPM {
		c.delayBPM.Store(uint32(bpm))
	}
}

// InheritDelayTempo preserves a song tempo selected before fade warmup.
func (c *Controls) InheritDelayTempo(source *Controls) {
	c.delayBPM.CompareAndSwap(0, uint32(source.DelayTempo()))
}

const DefaultDelayBPM = 120

func (c *Controls) DelayTempo() int {
	return c.DelayTempoOr(DefaultDelayBPM)
}

// DelayTempoOr lets an unassigned Rig inherit the playing tempo during
// admission without changing the stopped processor.
func (c *Controls) DelayTempoOr(fallback int) int {
	if bpm := c.delayBPM.Load(); bpm != 0 {
		return int(bpm)
	}
	return fallback
}

const maxDelayFrames = MaxDelayMS * 48

func (d Delay) quickSwitch() bool {
	return d.QuickSwitch && d.KeepDry && !d.Pre
}

func (d Delay) Frames(bpm int) int {
	if bpm < MinBPM || bpm > MaxBPM {
		bpm = DefaultDelayBPM
	}
	if d.Sync == "" {
		return d.TimeMS * 48
	}
	n, _ := d.SyncedFrames(bpm * 100)
	return n
}

// SyncedFrames uses hundredths of a BPM. A practice speed can move the
// effective tempo outside the session range without exceeding the delay line.
func (d Delay) SyncedFrames(bpm100 int) (int, bool) {
	if bpm100 <= 0 || bpm100 > MaxBPM*125 {
		return 0, false
	}
	sixteenths := 0
	switch d.Sync {
	case "1/4":
		sixteenths = 4
	case "1/8.":
		sixteenths = 3
	case "1/8":
		sixteenths = 2
	case "1/16":
		sixteenths = 1
	default:
		return d.TimeMS * 48, false
	}
	n := (sixteenths*(beatUnits*100/4) + bpm100/2) / bpm100
	return n, n <= maxDelayFrames
}

// Prime the first repeat and the longest modulated tap. Do not wait for
// feedback to decay before a live switch or an offline smoke test.
func (f FX) warmup(bpm int) int {
	n := 0
	if d := f.Delay; d.Enabled && d.Mix > 0 {
		n += d.Frames(bpm)
	}
	if h := f.Chorus; h.Enabled && h.Mix > 0 {
		n += chorusCenter + (h.Depth*chorusExcursion+99)/100
	}
	return n
}

type compressorParams struct {
	threshold, exponent, attack, release, makeup float64
	smooth                                       float64
}

// 2 ms low-pass on gain reduction, with no peak hold or audio lookahead.
var reductionPole = -math.Expm1(-1.0 / (48 * 2))

func (c Compressor) compile() compressorParams {
	smooth := 0.0
	if c.Smooth {
		smooth = 1
	}
	return compressorParams{linear(float64(c.Threshold)), 1/float64(c.Ratio) - 1,
		-math.Expm1(-1 / (48 * float64(c.Attack))), -math.Expm1(-1 / (48 * float64(c.Release))), linear(float64(c.Makeup)), smooth}
}

// Only the processing thread touches samples. The control thread copies
// pointers across edits, allocating each route only on its first use.
type fxBuffers struct {
	pre          []float32
	post, chorus [2][]float32
}

func (p *plan) prepareFX(old *plan) {
	if old != nil {
		p.buffers = old.buffers
	}
	p.prepareMeters(old)
	b := &p.buffers
	if d := p.FX.Delay; d.Enabled {
		if d.Pre && b.pre == nil {
			b.pre = make([]float32, maxDelayFrames)
		}
		if !d.Pre && b.post[0] == nil {
			for i := range b.post {
				b.post[i] = make([]float32, maxDelayFrames)
			}
		}
	}
	if p.FX.Chorus.Enabled && b.chorus[0] == nil {
		for i := range b.chorus {
			b.chorus[i] = make([]float32, 1024)
		}
	}
}

// A new target starts from the last rendered value, even on rapid reversals.
type fxRamp struct {
	value, target float64
	left          int
}

func (r *fxRamp) set(v float64, live bool) {
	if !live {
		*r = fxRamp{value: v, target: v}
	} else if r.target != v {
		r.target, r.left = v, fadeSamples
	}
}

func (r *fxRamp) next() float64 {
	if r.left > 0 {
		r.value += (r.target - r.value) / float64(r.left)
		r.left--
	}
	return r.value
}

type fxState struct {
	tremolo                    tremoloState
	drive                      driveState
	levels                     FXPeaks
	live, refill               bool
	activeComp                 compressorParams
	compMix, makeup, smoothMix fxRamp
	reduction, smoothed, peak  float64
	pre                        delayState
	post                       [2]delayState
	chorus                     [2]chorusState
}

func (s *fxState) compress(x []float32, enabled bool, p compressorParams) {
	if !enabled && s.compMix.value == 0 {
		return
	}
	target := 0.
	if enabled {
		target = 1
		s.activeComp = p
	} else {
		// A/B can disable the compressor and replace all its settings at
		// once. Fade the old detector and makeup to dry.
		p = s.activeComp
	}
	s.compMix.set(target, s.live)
	s.makeup.set(p.makeup, s.live && s.compMix.value > 0)
	s.smoothMix.set(p.smooth, s.live && s.compMix.value > 0)
	for i, v := range x {
		// Peak detector, hard knee. Smooth gain reduction independently of makeup.
		reduction := 0.
		if a := math.Abs(float64(v)); a > p.threshold {
			reduction = 1 - math.Pow(a/p.threshold, p.exponent)
		}
		k := p.release
		if reduction > s.reduction {
			k = p.attack
		}
		s.reduction += (reduction - s.reduction) * k
		// Keep the original detector independent of the optional pole.
		// Fade mode changes in gain space, including the reduction meter.
		reduction = s.reduction
		if w := s.smoothMix.next(); w > 0 {
			s.smoothed += (reduction - s.smoothed) * reductionPole
			reduction += w * (s.smoothed - reduction)
		} else {
			s.smoothed = reduction
		}
		mix := s.compMix.next()
		s.peak = max(s.peak, mix*reduction)
		x[i] = v * float32(1+mix*((1-reduction)*s.makeup.next()-1))
		if !enabled && s.compMix.left == 0 {
			s.reduction, s.smoothed = 0, 0
			return
		}
	}
}

// Invalidate in constant time. Stale samples remain unreachable until overwritten.
type tapHistory struct {
	write, valid int
	mix          fxRamp
	filling      bool
}

// A fresh render starts at the requested Mix, including pure delays.
// Live activation starts dry until the first complete tap is available.
func (h *tapHistory) setMix(mix float32, live bool) {
	if h.valid == 0 {
		h.filling = live
	}
	if !h.filling {
		h.mix.set(float64(mix), live)
	}
}

func (h *tapHistory) filled(mix float32) {
	h.filling = false
	h.mix.set(float64(mix), true)
}

func (h *tapHistory) read(buf []float32, n int) float32 {
	if n > h.valid {
		return 0
	}
	i := h.write - n
	if i < 0 {
		i += len(buf)
	}
	return buf[i]
}

func (h *tapHistory) push(buf []float32, v float32) {
	buf[h.write] = v
	h.write++
	if h.write == len(buf) {
		h.write = 0
	}
	if h.valid < len(buf) {
		h.valid++
	}
}

type delayState struct {
	tapHistory
	dryCut, feedback, damping fxRamp
	filtered                  float64
	trails, keepDry           bool
	quiet                     int
	tap, nextTap, remaining   int
}

func (s *delayState) process(x, buf []float32, d Delay, frames int, enabled, live bool) bool {
	if !enabled && s.mix.value == 0 && s.valid == 0 {
		return true
	}
	// Use the outgoing side's controls when A/B switches to a disabled
	// delay. Moving between PRE and POST always fades out the old route.
	tail := !d.Enabled && s.trails && s.mix.target > 0
	if !enabled && !tail && s.mix.value == 0 {
		*s = delayState{}
		return true
	}
	dryCut := 0.
	if enabled {
		s.trails, s.keepDry, s.quiet = d.Trails, d.KeepDry, 0
		if s.valid == 0 {
			// Quick switch can make this fresh processor audible before its
			// first echo. Hold both ramps if a scene then releases Keep Dry.
			s.filling = live || d.quickSwitch()
		}
		s.mix.set(float64(d.Mix), live || s.filling)
		if !d.KeepDry {
			dryCut = float64(d.Mix)
		}
		s.feedback.set(float64(d.Feedback), s.tap != 0)
		// A pole below unity preserves DC gain and darkens successive repeats.
		s.damping.set(.95*float64(d.Damping)/100, s.tap != 0)
	} else if !tail {
		s.trails = false
		s.mix.set(0, live)
	}
	s.dryCut.set(dryCut, live)
	if s.tap == 0 || (enabled && s.filling) {
		s.tap = frames
	}
	for i, v := range x {
		// Crossfade fixed taps instead of sweeping pitch. Finish the current
		// transition before accepting another target, even within a block.
		if s.filling && s.valid >= s.tap {
			s.filling = false
			if s.keepDry {
				// Preserve the outgoing mix even if Trails took over during refill.
				s.mix.set(s.mix.target, false)
			}
		}
		if enabled && s.remaining == 0 && s.tap != frames && s.valid >= frames {
			s.nextTap, s.remaining = frames, fadeSamples
		}
		wet := s.read(buf, s.tap)
		if s.remaining > 0 {
			s.remaining--
			k := float32(s.remaining) / fadeSamples
			wet = wet*k + s.read(buf, s.nextTap)*(1-k)
			if s.remaining == 0 {
				s.tap = s.nextTap
			}
		}
		// Filter only the delayed signal, including the feedback path. At zero
		// damping the unmodified tap also primes the next live adjustment.
		if pole := s.damping.next(); pole > 0 {
			s.filtered = (1-pole)*float64(wet) + pole*s.filtered
			if math.Abs(s.filtered) < 1e-20 {
				s.filtered = 0
			}
			wet = float32(s.filtered)
		} else {
			s.filtered = float64(wet)
		}
		input := v
		if tail {
			input = 0
		}
		echo := input + wet*float32(s.feedback.next())
		if !finite(echo) {
			return false
		}
		s.push(buf, echo)
		// Freeze both ramps together until the first tap is readable.
		// Trails can still use the requested mix if disabled meanwhile.
		if !s.filling {
			w := float32(s.mix.next())
			x[i] = v*(1-float32(s.dryCut.next())) + wet*w
		}
		if tail {
			// Once a complete tap is below -140 dBFS, nothing louder
			// remains in the feedback loop. Finish any pending fades.
			if s.remaining != 0 || math.Abs(float64(echo)) > 1e-7 || s.damping.value > 0 && math.Abs(s.filtered) > 1e-7 {
				s.quiet = 0
			} else {
				s.quiet++
			}
			if s.quiet < s.tap || s.dryCut.left != 0 {
				continue
			}
		}
		if !enabled && (tail || s.mix.left == 0) {
			*s = delayState{}
			break
		}
	}
	return true
}

const (
	chorusCenter    = 12 * 48
	chorusExcursion = 8 * 48
)

type chorusState struct {
	tapHistory
	width            fxRamp
	depth, nextDepth float64
	depthFade        int
	phase, step      float64
}

func (s *chorusState) process(x, buf []float32, h Chorus, live, right bool) {
	if !h.Enabled && s.mix.value == 0 && s.valid == 0 {
		return
	}
	if !h.Enabled && s.mix.value == 0 {
		*s = chorusState{}
		return
	}
	mix := h.Mix
	if !h.Enabled {
		mix = 0
	}
	s.setMix(mix, live)
	depth := float64(h.Depth) * .01 * chorusExcursion
	if h.Enabled {
		if s.valid == 0 || s.filling {
			s.depth = depth
		}
		if right {
			s.width.set(float64(h.Width)*.01, s.valid > 0)
		}
		s.step = 2 * math.Pi * h.Rate / 48000
	}
	for i, v := range x {
		// Allow a depth change during refill without reading unwritten samples.
		if s.filling && s.valid >= chorusCenter+chorusExcursion {
			s.filled(mix)
		}
		// Ramping depth itself can move the read head faster than
		// playback. Fade two taps sharing one LFO and the same history.
		// Finish a fade before taking the latest target, even mid-block.
		if h.Enabled && s.depthFade == 0 && s.depth != depth {
			s.nextDepth, s.depthFade = depth, fadeSamples
		}
		lfo, width := math.Sin(s.phase), float32(s.width.next())
		wet := s.modulated(buf, s.depth*lfo, width)
		if s.depthFade > 0 {
			s.depthFade--
			k := float32(s.depthFade) / fadeSamples
			wet = wet*k + s.modulated(buf, s.nextDepth*lfo, width)*(1-k)
			if s.depthFade == 0 {
				s.depth = s.nextDepth
			}
		}
		s.phase += s.step
		if s.phase >= 2*math.Pi {
			s.phase -= 2 * math.Pi
		}
		s.push(buf, v)
		w := float32(s.mix.next())
		x[i] = v*(1-w) + wet*w
		if !h.Enabled && s.mix.left == 0 {
			*s = chorusState{}
			break
		}
	}
}

// Both taps belong to this channel. Width never mixes the left input
// into the right or changes either read position.
func (s *chorusState) modulated(buf []float32, offset float64, width float32) float32 {
	wet := s.tap(buf, chorusCenter+offset)
	if width > 0 && offset != 0 {
		wet = wet*(1-width) + s.tap(buf, chorusCenter-offset)*width
	}
	return wet
}

func (s *chorusState) tap(buf []float32, delay float64) float32 {
	n := int(delay)
	f := float32(delay - float64(n))
	return s.read(buf, n)*(1-f) + s.read(buf, n+1)*f
}
