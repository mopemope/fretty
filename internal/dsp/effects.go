package dsp

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
)

// ErrAutoNAMLive prevents large trim jumps at the automatic/manual boundary.
var ErrAutoNAMLive = errors.New("Mute before switching automatic NAM trim")

// ErrDriveGainLive protects level-matched scenes during the transition.
var ErrDriveGainLive = errors.New("Mute to switch Drive and gain together")

type Gate struct {
	Enabled   bool `json:"enabled"`
	Threshold int  `json:"threshold_db"`
	Hold      int  `json:"hold_ms"`
	Release   int  `json:"release_ms"`
	Range     int  `json:"range_db"`
}

func DefaultGate() Gate { return Gate{Threshold: -55, Hold: 20, Release: 50, Range: 80} }

type Master struct {
	DC     bool `json:"dc_block"`
	Bass   int  `json:"bass_db"`
	Middle int  `json:"middle_db"`
	Treble int  `json:"treble_db"`
}
type gateParams struct {
	open, close, floor, release float64
	hold                        int
}
type gateState struct {
	previous, older     float64
	gain, opening       float64
	below               int
	open                bool
	floor, target, step float64
	remaining           int
}

const gateAttackStep = 0.1
const gateHysteresis = 5

var gateCloseRatio = float32(linear(gateHysteresis))

// Confirm a peak with a second sample above the lower threshold.
// Allow a zero crossing between them. No audio is buffered.
func (g *gateState) confirm(level float64, p gateParams) {
	recent := max(g.previous, g.older)
	g.older, g.previous = g.previous, level
	if level < p.close {
		return
	}
	if recent >= p.open {
		// Credit the first attack step of the earlier peak without
		// passing an unconfirmed impulse.
		g.opening = max(g.opening, gateAttackStep)
		g.open = true
	} else if level >= p.open && recent >= p.close {
		g.open = true
	}
}

func (g *gateState) process(x []float32, p gateParams) {
	// The attenuation floor is always positive. Apply it directly at
	// startup, then ramp from the current value even on a rapid reversal.
	if g.target != p.floor {
		if g.target == 0 {
			g.floor = p.floor
		} else {
			g.remaining = fadeSamples
			g.step = (p.floor - g.floor) / fadeSamples
		}
		g.target = p.floor
	}
	for i, v := range x {
		if g.remaining > 0 {
			g.floor += g.step
			g.remaining--
			if g.remaining == 0 {
				g.floor = g.target
			}
		}
		level := math.Abs(float64(v))
		if !g.open {
			g.confirm(level, p)
		}
		if g.open {
			if level >= p.close {
				g.below = 0
			} else if g.below < p.hold {
				g.below++
			} else {
				g.open = false
				g.previous, g.older = 0, 0
			}
		}
		if g.open {
			g.opening = min(1, g.opening+gateAttackStep)
		} else {
			g.opening = max(0, g.opening-p.release)
		}
		// Keep detecting at zero range. A depth edit must not restart
		// the note or inherit a full release from the previous floor.
		g.gain = g.floor + (1-g.floor)*g.opening
		x[i] *= float32(g.gain)
	}
}

const (
	MaxAmpGainDB                       = 12
	MaxAmpToneDB                       = 6
	MinGateThresholdDB                 = -100
	MaxGateHoldMS                      = 1000
	MinGateReleaseMS, MaxGateReleaseMS = 1, 2000
	MaxGateRangeDB                     = 100
)

// AmpGain keeps the active and alternate gain with its stage across Rig edits.
// Compensation is an optional fixed slope, independent of input calibration.
type AmpGain struct {
	DB              int  `json:"db"`
	Compensate      bool `json:"compensate"`
	OtherDB         int  `json:"other_db"`
	OtherCompensate bool `json:"other_compensate"`
}

func (g AmpGain) Valid() bool {
	return g.DB >= -MaxAmpGainDB && g.DB <= MaxAmpGainDB && g.OtherDB >= -MaxAmpGainDB && g.OtherDB <= MaxAmpGainDB
}

func (g AmpGain) TrimDB() float64 {
	if g.Compensate {
		return -float64(g.DB) / 2
	}
	return 0
}

func (g AmpGain) Swapped() AmpGain {
	return AmpGain{g.OtherDB, g.OtherCompensate, g.DB, g.Compensate}
}

// AmpTone shapes only this amp's wet output. Gain A/B shares both bands.
type AmpTone struct {
	Presence  int `json:"presence_db"`
	Resonance int `json:"resonance_db"`
}

func (t AmpTone) Valid() bool {
	return t.Presence >= -MaxAmpToneDB && t.Presence <= MaxAmpToneDB &&
		t.Resonance >= -MaxAmpToneDB && t.Resonance <= MaxAmpToneDB
}

type BlockEdit struct {
	AmpTone     AmpTone `json:",omitzero"`
	AmpGain     AmpGain `json:",omitzero"`
	InDB, OutDB int
	Mix         float32
	Bypass      bool
	EQ          EQ
}
type Edit struct {
	FX     FX
	Pitch  Pitch
	Gate   Gate
	Master Master
	Blocks [8]BlockEdit
}
type stageGains struct {
	in, out, drive, wetTrim float32
}
type blockParams struct {
	stageGains
	fadeBypass bool
	pre, post  filters
}
type plan struct {
	// A/B publishes a new pair with the plan. Ordinary knob edits share it.
	pair    *atomic.Uint32
	amps    [8]bool
	buffers fxBuffers
	meters  fxMeters
	drive   driveParams
	comp    compressorParams
	trim    inputTrim
	autoDB  float64
	rigTrim rigLevel // playback only
	shift   *shifter // prepared off-thread, history owned by processing only
	Edit
	gate   gateParams
	master filters
	params [8]blockParams
	count  int
}

func linear(db float64) float64 { return math.Pow(10, db/20) }

// Validate checks a stored scene before it can reach a processor.
func (e Edit) Validate(n int) error {
	if n < 1 || n > len(e.Blocks) {
		return errors.New("Invalid stage count")
	}
	if err := e.Pitch.Validate(); err != nil {
		return err
	}
	_, err := e.compile(n)
	return err
}

func (e Edit) compile(n int) (*plan, error) {
	if err := e.FX.Validate(); err != nil {
		return nil, err
	}
	p := &plan{Edit: e, count: n, rigTrim: rigLevel{gain: 1}, drive: e.FX.Drive.compile(), comp: e.FX.WithDefaults().Compressor.compile()}
	g := e.Gate
	if g.Threshold < MinGateThresholdDB || g.Threshold > 0 || g.Hold < 0 || g.Hold > MaxGateHoldMS ||
		g.Release < MinGateReleaseMS || g.Release > MaxGateReleaseMS || g.Range < 0 || g.Range > MaxGateRangeDB {
		return nil, errors.New("Invalid Gate range")
	}
	floor := linear(-float64(g.Range))
	p.gate = gateParams{linear(float64(g.Threshold)), linear(float64(g.Threshold) - gateHysteresis), floor, 1 / float64(g.Release*48), g.Hold * 48}
	m := e.Master
	if m.DC {
		// First-order high-pass, 10 Hz.
		a := math.Exp(-2 * math.Pi * 10 / 48000)
		p.master.sections[0] = biquad{1, -1, 0, -a, 0}
		p.master.count++
	}
	for i, db := range []int{m.Bass, m.Middle, m.Treble} {
		if err := p.master.add(Band{[]string{"low_shelf", "bell", "high_shelf"}[i], []float64{150, 425, 1800}[i], float64(db), math.Sqrt(.5), true}); err != nil {
			return nil, err
		}
	}
	for i := range n {
		b := &p.Blocks[i]
		s := &p.params[i]
		if !b.AmpTone.Valid() {
			return nil, fmt.Errorf("Invalid amp tone on stage %d", i+1)
		}
		if !b.AmpGain.Valid() || b.InDB < MinGainDB || b.InDB > MaxGainDB || b.OutDB < MinGainDB || b.OutDB > MaxGainDB || !finite(b.Mix) || b.Mix < 0 || b.Mix > 1 {
			return nil, fmt.Errorf("Invalid gain or mix in block %d", i)
		}
		s.in = coefficients[b.InDB-MinGainDB]
		s.drive = coefficients[b.AmpGain.DB-MinGainDB]
		s.out = coefficients[b.OutDB-MinGainDB]
		s.wetTrim = float32(linear(b.AmpGain.TrimDB()))
		target := &s.post
		if b.EQ.Position == "pre" {
			target = &s.pre
		} else if b.EQ.Position != "post" {
			return nil, errors.New("Set EQ position to pre or post")
		}
		for _, band := range b.EQ.Bands {
			if err := target.add(band); err != nil {
				return nil, err
			}
		}
		// Append to the wet POST bank even with PRE stage EQ. Keep the
		// existing EQ prefix settled when editing these two bands.
		for _, band := range [...]Band{
			{Kind: "bell", Hz: 110, Q: 1.5, DB: float64(b.AmpTone.Resonance)},
			{Kind: "bell", Hz: 3200, Q: 1, DB: float64(b.AmpTone.Presence)},
		} {
			if band.DB == 0 {
				continue
			}
			band.Enabled = true
			if err := s.post.add(band); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

// A nonzero manual trim overrides the automatic reference, including after
// saving or undoing edits. Stage ramps smooth the change on the audio thread.
func (p *plan) setAuto(db float64) {
	p.autoDB = db
	if p.Blocks[0].InDB == 0 {
		p.params[0].in = float32(linear(db))
	}
}

// Settings returns a value copy. Only the control side builds new snapshots.
func (c *Controls) Settings() Edit {
	if p := c.effects.Load(); p != nil {
		return p.Edit
	}
	return Edit{}
}

// UpdateEffects applies stage bypass changes immediately.
func (c *Controls) UpdateEffects(e Edit) error {
	return c.updateEffects(e, false, nil, nil)
}

// UpdateLiveEffects crossfades manual stage switches during playback.
func (c *Controls) UpdateLiveEffects(e Edit) error {
	return c.updateEffects(e, !c.Muted(), nil, nil)
}

// UpdateEffectsAndGains switches stage and global gains at the same block boundary.
func (c *Controls) UpdateEffectsAndGains(e Edit, in, out int) error {
	pair := new(atomic.Uint32)
	pair.Store(c.targetPair(in, out))
	return c.updateEffects(e, !c.Muted(), pair, nil)
}

type rigLevel struct {
	db      float64
	gain    float32
	enabled bool
}

func matchedLevel(db float64) rigLevel {
	// Attenuation only. Do not let invalid data reach the gain ramp.
	if !(db <= 0) || math.IsInf(db, -1) {
		db = 0
	}
	return rigLevel{db: db, gain: max(math.SmallestNonzeroFloat32, float32(linear(db))), enabled: true}
}

// RigTrimDB is the playback correction, independent of saved gain targets.
func (c *Controls) RigTrimDB() (float64, bool) {
	if p := c.effects.Load(); p != nil {
		return p.rigTrim.db, p.rigTrim.enabled
	}
	return 0, false
}

// SetRigTrimDB configures a private stopped processor before publication.
func (m *Mono) SetRigTrimDB(db float64) {
	if current := m.effects.Load(); current != nil {
		p := *current
		p.rigTrim = matchedLevel(db)
		m.effects.Store(&p)
	}
}

// UpdateMatchedEffects publishes the AI slot and its measured level together.
func (c *Controls) UpdateMatchedEffects(e Edit, db float64) error {
	return c.updateEffects(e, false, nil, &db)
}

func (c *Controls) updateEffects(e Edit, fadeBypass bool, pair *atomic.Uint32, trim *float64) error {
	old := c.effects.Load()
	if old == nil {
		return errors.New("Missing Rig")
	}
	if err := e.Pitch.Validate(); err != nil {
		return err
	}
	p, err := e.compile(old.count)
	if err != nil {
		return err
	}
	p.pair, p.amps = old.pair, old.amps
	if pair != nil {
		p.pair = pair
	}
	for i, b := range e.Blocks {
		if (b.AmpGain != (AmpGain{}) || b.AmpTone != (AmpTone{})) && !p.amps[i] {
			return fmt.Errorf("Stage %d is not an amp", i+1)
		}
	}
	p.rigTrim = old.rigTrim
	if trim != nil {
		p.rigTrim = matchedLevel(*trim)
	}
	p.trim = old.trim
	if old.autoDB != 0 {
		// A one-step knob edit across zero may switch between two very
		// different input levels. Keep live edits within the current mode.
		if !c.Muted() && (old.Blocks[0].InDB == 0) != (p.Blocks[0].InDB == 0) {
			return ErrAutoNAMLive
		}
		p.setAuto(old.autoDB)
	}
	// Drive blends amplitudes, whereas stage and global gains ramp in
	// dB. Their product can clip even when both endpoints are matched.
	var kind uint64
	if !c.Muted() {
		if p.FX.Drive.active() != old.FX.Drive.active() {
			kind |= driveEdit
		}
		if p.rigTrim != old.rigTrim || pair != nil && pair.Load()&^smooth != c.gainControl(old).Load()&^smooth ||
			p.FX.Compressor.activeMakeup() != old.FX.Compressor.activeMakeup() {
			kind |= gainEdit
		}
		for i := range p.count {
			if p.params[i].stageGains != old.params[i].stageGains {
				kind |= gainEdit
				break
			}
		}
		if kind != 0 && (kind|c.levelEdit.Load())&levelMask == levelMask {
			return ErrDriveGainLive
		}
	}
	// Unrelated edits must not interrupt a switch, even if both snapshots
	// arrive before the next callback.
	for i := range p.count {
		p.params[i].fadeBypass = old.params[i].fadeBypass
		if e.Blocks[i].Bypass != old.Blocks[i].Bypass {
			p.params[i].fadeBypass = fadeBypass
		}
	}
	p.prepareFX(old)
	p.shift = old.shift
	if e.Pitch != old.Pitch {
		p.shift = e.Pitch.prepare()
	}
	c.effects.Store(p)
	if kind != 0 {
		c.markLevelEdit(kind)
	}
	return nil
}

type Correction struct{ Input, Output float64 }

// CheckCorrection applies the same metadata and boost limits as Rig preparation.
func (b Block) CheckCorrection(model *Mono, device *float64) error {
	var info NAMInfo
	if model != nil {
		info = model.info
	}
	_, err := b.correction(info, device)
	return err
}

func (b Block) correction(info NAMInfo, device *float64) (Correction, error) {
	var c Correction
	if !b.Normalize && !b.Calibrate && !b.SendCalibrated {
		return c, nil
	}
	if b.Kind != "nam" || b.Normalize && b.SendCalibrated {
		return c, errors.New("Correction requires NAM. Choose either send calibration or normalization")
	}
	valid := func(v *float64) bool { return v != nil && *v >= -40 && *v <= 40 }
	if b.Calibrate || b.SendCalibrated {
		if !valid(device) {
			return c, errors.New("Specify the device level with --full-scale-dbu")
		}
		if b.Calibrate {
			if !valid(info.InputLevelDBu) {
				return c, errors.New("Missing input_level_dbu")
			}
			c.Input = *device - *info.InputLevelDBu
		}
		if b.SendCalibrated {
			if !valid(info.OutputLevelDBu) {
				return c, errors.New("Missing output_level_dbu")
			}
			c.Output = *info.OutputLevelDBu - *device
		}
	}
	if b.Normalize {
		if info.Loudness == nil || !(*info.Loudness >= -100 && *info.Loudness <= 0) {
			return c, errors.New("Missing loudness")
		}
		c.Output = -18 - *info.Loudness
	}
	if max(c.Input, 0)+max(c.Output, 0) > 12 {
		return c, errors.New("Correction boost exceeds +12 dB")
	}
	return c, nil
}
