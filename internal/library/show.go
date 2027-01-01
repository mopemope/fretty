package library

import (
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

// A show is local to the library roots. References are resolved against the
// catalog, never interpreted as paths supplied by the state file.
type RigRef struct{ File, Hash string }

func Reference(path, hash string) RigRef {
	if path == "" || hash == "" {
		return RigRef{}
	}
	return RigRef{fileKey(path), hash}
}

type Scene struct {
	Name          string
	Input, Output int
	Edit          dsp.Edit
}

// EditFor applies only the active side of Gain A/B. Older scenes can
// contain a stale copy of the other side. Never write it back to the Rig.
func (s Scene) EditFor(current dsp.Edit) dsp.Edit {
	for i := range s.Edit.Blocks {
		g, prev := &s.Edit.Blocks[i].AmpGain, current.Blocks[i].AmpGain
		g.OtherDB, g.OtherCompensate = prev.OtherDB, prev.OtherCompensate
	}
	return s.Edit
}

// ApplyTo overlays a scene on a private copy of its saved Rig. Resolve
// implicit B gains before replacing A, just as a direct Rig load would.
func (b *SceneBank) ApplyTo(slot int, p *config.Preset) error {
	if err := b.CheckSlot(slot, p.Rig.Blocks); err != nil {
		return err
	}
	s := b.Slots[slot]
	if p.GainMemory.Active == "" && (p.InputDB != s.Input || p.OutputDB != s.Output) {
		p.GainMemory = config.GainMemory{Active: "A", OtherInput: p.InputDB, OtherOutput: p.OutputDB}
	}
	p.InputDB, p.OutputDB = s.Input, s.Output
	var current dsp.Edit
	for i, b := range p.Rig.Blocks {
		current.Blocks[i].AmpGain = b.AmpGain
	}
	ApplyRigSettings(p.Rig, s.EditFor(current))
	return nil
}

// ApplyRigSettings overlays the ordered controls without changing the stage identities.
func ApplyRigSettings(r *dsp.Rig, edit dsp.Edit) {
	r.FX = edit.FX
	r.Pitch, r.Gate, r.Master = edit.Pitch, edit.Gate, edit.Master
	for i := range r.Blocks {
		b, x := &r.Blocks[i], edit.Blocks[i]
		b.AmpGain, b.AmpTone = x.AmpGain, x.AmpTone
		b.InDB, b.OutDB, b.Mix, b.Bypass, b.EQ = x.InDB, x.OutDB, x.Mix, x.Bypass, x.EQ
	}
}

type SceneBank struct {
	Rig   RigRef
	Chain string
	Count int
	Slots [3]*Scene
}

// CheckSlot validates the original scene against the referenced stages
// before EditFor replaces any legacy gain values.
func (b *SceneBank) CheckSlot(slot int, blocks []dsp.Block) error {
	if slot < 0 || slot >= len(b.Slots) || b.Slots[slot] == nil {
		return fmt.Errorf("Scene %c missing", 'A'+slot)
	}
	if b.Count != len(blocks) {
		return fmt.Errorf("Scene %c chain changed", 'A'+slot)
	}
	for i, edit := range b.Slots[slot].Edit.Blocks {
		if edit.AmpGain == (dsp.AmpGain{}) && edit.AmpTone == (dsp.AmpTone{}) {
			continue
		}
		if i >= len(blocks) || !blocks[i].IsAmp() {
			return fmt.Errorf("Scene %c: stage %d is not an amp", 'A'+slot, i+1)
		}
	}
	return nil
}

const TuningCount = 7 // Stable, zero-based indices shared with the tuner guide.

type Song struct {
	Practice    *Practice `json:"practice,omitempty"`
	Name        string
	Rig         RigRef
	Scene       int // 0 uses the saved Rig, 1-3 select A-C
	BPM, Tuning int
}

// SceneInPlace is shared by live recall and offline setlist rehearsal.
// A request for the saved sound (Scene 0) always reloads the Rig.
func (s Song) SceneInPlace(current RigRef, rig *dsp.Rig, targetChain string) bool {
	return s.Scene > 0 && current == s.Rig && rig != nil && SceneChain(rig) == targetChain
}

const LearnProgram = "PC to current Rig"

func LearnActions() []string {
	return []string{
		"Scene A", "Scene B", "Scene C", "Next song", "Previous song", LearnProgram,
		"Output", "Input", "Delay", "Compressor", "Chorus", "Tuner",
		"Stage 1", "Stage 2", "Stage 3", "Stage 4", "Stage 5", "Stage 6", "Stage 7", "Stage 8",
		"Slot 1", "Slot 2", "Slot 3", "Drums", "Click", "Record", "Next Rig", "Previous Rig", "Delay Mix", "Chorus Mix", "Chorus Depth", "Amp Gain",
		"Tremolo", "Tremolo Depth", "Drive Mix",
	}
}

// Separate the catalog layout from the pinned content. The scanned Rig
// may omit hashes that are filled in only when preparing it for playback.
func chainKey(r *dsp.Rig, pinned bool) string {
	h := sha256.New()
	for _, b := range r.Blocks {
		fmt.Fprintf(h, "%q %q %q %q %q %q %t %t %t\n", b.ID, b.Kind, b.File, b.Role, b.Size, b.Branch, b.Normalize, b.Calibrate, b.SendCalibrated)
		if pinned {
			fmt.Fprintf(h, "%q\n", b.SHA256)
		}
	}
	if r.Drive2x {
		fmt.Fprintln(h, "drive_2x")
	}
	fmt.Fprintf(h, "%+v", r.Mixer)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Compare the live parameters with the saved Rig even when applying a
// Library draft has reset the Amp edit baseline.
func soundKey(r *dsp.Rig) [32]byte {
	h := sha256.New()
	gate := r.Gate
	if gate == (dsp.Gate{}) {
		gate = dsp.DefaultGate()
	}
	// Keep the original field order and delimiters for portable Show/slot
	// references. Include extensions only when the Rig actually uses them.
	fx := r.FX.WithDefaults()
	d := fx.Delay
	fmt.Fprintf(h, "{%v %v {%t %d %s %v %v %t %t %t}} %v %v %v\n", fx.Compressor, fx.Chorus,
		d.Enabled, d.TimeMS, d.Sync, d.Feedback, d.Mix, d.Pre, d.KeepDry, d.Trails, r.Pitch, gate, r.Master)
	defaults := (dsp.FX{}).WithDefaults()
	if fx.Tremolo != defaults.Tremolo {
		fmt.Fprintf(h, "tremolo %v\n", fx.Tremolo)
	}
	if v := fx.Drive; v != defaults.Drive {
		// Retain portable keys for Drive settings saved before Tight.
		fmt.Fprintf(h, "drive {%t %d %d %d %d}\n", v.Enabled, v.GainDB, v.ToneHz, v.LevelDB, v.Mix)
		if v.TightHz != 0 {
			fmt.Fprintf(h, "tight %d\n", v.TightHz)
		}
	}
	if r.Drive2x {
		fmt.Fprintln(h, "drive_2x")
	}
	if r.FineTrimDB != 0 {
		fmt.Fprintf(h, "fine_trim_db %g\n", r.FineTrimDB)
	}
	if d.QuickSwitch || d.Damping != 0 {
		fmt.Fprintf(h, "delay %t %d\n", d.QuickSwitch, d.Damping)
	}
	for _, b := range r.Blocks {
		eq := b.EQ
		if eq == (dsp.EQ{}) {
			eq = dsp.DefaultEQ()
		}
		fmt.Fprintf(h, "%d %t %d %d %v %t %v\n", b.AmpGain.DB, b.AmpGain.Compensate, b.InDB, b.OutDB, b.Mix, b.Bypass, eq)
		// Preserve portable Show and slot references for pre-tone Rigs.
		if b.AmpTone != (dsp.AmpTone{}) {
			fmt.Fprintf(h, "amp_tone %d %d\n", b.AmpTone.Presence, b.AmpTone.Resonance)
		}
	}
	return [32]byte(h.Sum(nil))
}

func (e Entry) MatchesSound(r *dsp.Rig, input, output int) bool {
	return input == e.InputDB && output == e.OutputDB && soundKey(r) == e.soundKey
}

// CompareGainMemory checks the selected slot and the inactive gains
// against the scanned Rig even after Library Apply resets the edit baseline.
func (e Entry) CompareGainMemory(p config.Preset) (sameSlot, sameInactive bool) {
	sameSlot = (p.GainMemory.Active == "B") == (e.gainMemory.Active == "B")
	in, out := e.InputDB, e.OutputDB
	if sameSlot && e.gainMemory.Active != "" {
		in, out = e.gainMemory.OtherInput, e.gainMemory.OtherOutput
	}
	otherIn, otherOut := p.InputDB, p.OutputDB
	if p.GainMemory.Active != "" {
		otherIn, otherOut = p.GainMemory.OtherInput, p.GainMemory.OtherOutput
	}
	if in != otherIn || out != otherOut || len(e.Stages) != len(p.Rig.Blocks) {
		return sameSlot, false
	}
	for i, stage := range e.Stages {
		saved, live := stage.ampGain, p.Rig.Blocks[i].AmpGain
		if !sameSlot {
			saved = saved.Swapped()
		}
		if live.OtherDB != saved.OtherDB || live.OtherCompensate != saved.OtherCompensate {
			return sameSlot, false
		}
	}
	return sameSlot, true
}

func SceneChain(r *dsp.Rig) string { return chainKey(r, true) }

func (e Entry) MatchesChain(r *dsp.Rig) bool {
	return e.Kind == "rig" && r != nil && e.layoutKey == chainKey(r, false)
}

type Binding struct {
	Action    string
	CC        int
	Toggle    bool
	Low, High int
}

type Program struct {
	PC  int
	Rig RigRef
}

type Show struct {
	Channel  int         // zero-based
	Banks    []SceneBank `json:"banks,omitempty"`
	Songs    []Song      `json:"songs,omitempty"`
	Bindings []Binding   `json:"bindings,omitempty"`
	Programs []Program   `json:"programs,omitempty"`
}

func (s Show) Bank(ref RigRef) (SceneBank, int) {
	for i, b := range s.Banks {
		if b.Rig == ref {
			return b, i
		}
	}
	return SceneBank{Rig: ref}, -1
}

func (b Binding) PercentPedal() bool {
	return b.Action == "Delay Mix" || b.Action == "Chorus Mix" || b.Action == "Chorus Depth" ||
		b.Action == "Tremolo Depth" || b.Action == "Drive Mix"
}

func (b Binding) Expression() bool {
	return b.PercentPedal() || b.Action == "Amp Gain" || b.Action == "Input" || b.Action == "Output"
}

func (b Binding) Limits() (int, int) {
	if b.Action == "Amp Gain" {
		return -dsp.MaxAmpGainDB, dsp.MaxAmpGainDB
	}
	if b.PercentPedal() {
		return 0, 100
	}
	return dsp.MinGainDB, dsp.MaxGainDB
}

func (s Show) Binding(action string) (Binding, int) {
	for i, b := range s.Bindings {
		if b.Action == action {
			return b, i
		}
	}
	b := Binding{Action: action, CC: -1, Low: -30, High: 0}
	if b.Action == "Amp Gain" {
		b.Low = -dsp.MaxAmpGainDB
	}
	if b.PercentPedal() {
		b.Low, b.High = 0, 50
	}
	return b, -1
}

func (s Show) Program(pc int) (RigRef, int) {
	for i, p := range s.Programs {
		if p.PC == pc {
			return p.Rig, i
		}
	}
	return RigRef{}, -1
}

func validRef(r RigRef) bool {
	return len(r.File) == 64 && len(r.Hash) == 64 && strings.Trim(r.File+r.Hash, "0123456789abcdef") == ""
}
func validLabel(s string) bool {
	return len(s) <= 96 && strings.TrimSpace(s) != "" && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
func validDB(n int) bool { return n >= dsp.MinGainDB && n <= dsp.MaxGainDB }

func (s Show) validate() error {
	if err := s.validateFields(); err != nil {
		return err
	}
	for _, v := range s.Songs {
		if v.Scene > 0 {
			bank, _ := s.Bank(v.Rig)
			if bank.Slots[v.Scene-1] == nil {
				return errors.New("Missing song scene")
			}
		}
	}
	return nil
}

// A read-only setlist check reports dangling scene links per song. Playback
// and edits require the full validation above before publishing any state.
func (s Show) validateFields() error {
	if s.Channel < 0 || s.Channel > 15 || len(s.Banks) > 128 || len(s.Songs) > 128 || len(s.Bindings) > 128 || len(s.Programs) > 128 {
		return errors.New("Invalid channel or show too large")
	}
	for i, b := range s.Banks {
		_, first := s.Bank(b.Rig)
		if !validRef(b.Rig) || first != i || len(b.Chain) != 64 || b.Count < 1 || b.Count > 8 {
			return errors.New("Invalid scene bank")
		}
		for _, v := range b.Slots {
			if v != nil && (!validLabel(v.Name) || !validDB(v.Input) || !validDB(v.Output) || v.Edit.Validate(b.Count) != nil) {
				return errors.New("Invalid scene")
			}
		}
	}
	for _, v := range s.Songs {
		if v.Practice != nil && !v.Practice.valid() {
			return errors.New("Invalid practice settings")
		}
		if !validLabel(v.Name) || !validRef(v.Rig) || v.Scene < 0 || v.Scene > 3 || v.BPM < dsp.MinBPM || v.BPM > dsp.MaxBPM || v.Tuning < 0 || v.Tuning >= TuningCount {
			return errors.New("Invalid song")
		}
	}
	var used [128]bool
	for i, b := range s.Bindings {
		_, first := s.Binding(b.Action)
		low, high := b.Limits()
		if b.Action == LearnProgram || !slices.Contains(LearnActions(), b.Action) || first != i || b.CC < 0 || b.CC >= 120 || used[b.CC] || b.Low < low || b.High > high || b.Low > b.High || (b.PercentPedal() || b.Action == "Amp Gain") && b.Toggle {
			return errors.New("Invalid MIDI binding")
		}
		used[b.CC] = true
	}
	for i, p := range s.Programs {
		_, first := s.Program(p.PC)
		if first != i || p.PC < 0 || p.PC > 127 || !validRef(p.Rig) {
			return errors.New("Invalid MIDI program")
		}
	}
	return nil
}

type showFile struct {
	Version int `json:"version"`
	Show
}

const showLimit = 8 << 20

func (c *Catalog) showPath() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "shows", c.selectionKey()+".json"), nil
}

func (c *Catalog) readShow() (Show, stateRevision, error) {
	path, err := c.showPath()
	if err != nil {
		return Show{}, stateRevision{}, err
	}
	data, err := readState(path, showLimit)
	if err != nil || data == nil {
		return Show{}, stateRevision{}, err
	}
	var file showFile
	if json.Unmarshal(data, &file, json.RejectUnknownMembers(true)) != nil || file.Version != 1 {
		return Show{}, stateRevision{}, errors.New("Invalid show file")
	}
	return file.Show, sha256.Sum256(data), nil
}

func (s *Session) loadShow() error {
	show, base, err := s.readShow()
	if err != nil {
		return err
	}
	if err := show.validate(); err != nil {
		return err
	}
	s.showBase = base
	s.Show = show
	return nil
}

// The muted editor uses copy-on-write. Never publish a failed write, or
// replace an unreadable show with an empty one.
func (s *Session) SaveShow(next Show) error {
	if s.ShowError != nil {
		return s.ShowError
	}
	if err := next.validate(); err != nil {
		return err
	}
	path, err := s.showPath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(showFile{Version: 1, Show: next})
	if err != nil {
		return err
	}
	if len(data) >= showLimit {
		return errors.New("Show too large")
	}
	if err := s.showBase.save(path, data, showLimit); err != nil {
		return err
	}
	s.Show = next
	return nil
}
