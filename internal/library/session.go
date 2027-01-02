package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

// Ready owns a fresh, muted processor. The offline probe is never played.
type Ready struct {
	Preset config.Preset
	Mono   *dsp.Mono
}

// PrepareRig reopens just the selected Rig against the scanned asset roots.
func (e Entry) PrepareRig(fullScale *float64) (*Ready, error) {
	p, err := config.LoadRigWithDirs(e.Path, e.dirs)
	if err != nil {
		return nil, err
	}
	if e.Kind != "rig" || p.RigHash != e.Hash {
		return nil, errors.New("Rig changed since scan")
	}
	p.Rig.FullScale = fullScale
	return Prepare(p)
}

func Prepare(p config.Preset) (*Ready, error) {
	return PrepareAtTempo(p, 0)
}

// PrepareAtTempo uses the same synced taps for the offline check and playback.
// Zero keeps the tempo unset so a switch can inherit it from the active Rig.
func PrepareAtTempo(p config.Preset, bpm int) (*Ready, error) {
	return PrepareAtFactor(p, bpm, 1)
}

// PrepareAtFactor probes and prepares independent instances at the requested
// NAM factor. Offline comparisons must never silently fall back to 1x.
func PrepareAtFactor(p config.Preset, bpm, factor int) (*Ready, error) {
	p, err := Pin(p)
	if err != nil {
		return nil, err
	}
	builder := new(dsp.RigBuilder)
	if err := probeWith(p, builder, bpm, factor); err != nil {
		return nil, err
	}
	m, err := builder.PrepareFactor(*p.Rig, factor)
	if err != nil {
		return nil, err
	}
	if m.OversampleFactor() != factor {
		return nil, fmt.Errorf("Cannot use %dx without a NAM", factor)
	}
	m.SetDelayTempo(bpm)
	m.SetGains(p.InputDB, p.OutputDB)
	return &Ready{p, m}, nil
}

func probeRig(p config.Preset) error {
	return probeWith(p, new(dsp.RigBuilder), 0, 1)
}

func probeWith(p config.Preset, builder *dsp.RigBuilder, bpm, factor int) error {
	probe, err := builder.PrepareFactor(*p.Rig, factor)
	if err != nil {
		return err
	}
	probe.SetDelayTempo(bpm)
	probe.SetGains(p.InputDB, p.OutputDB)
	probe.SetMuted(false)
	if !probe.ProbeRig() {
		return errors.New("Non-finite Rig output. Check stage levels")
	}
	return nil
}

// Performance is transient UI state. Mute and metronome playback never resume.
type Performance struct {
	OtherInput, OtherOutput int
	MemoryB, OutputSelected bool
	// A revert restores the edited sound. Keep the previous comparison
	// point separately so those edits still need saving.
	Baseline       *Scene
	BaselineMemory config.GainMemory
}

// Evaluate runs on a preparation worker. Only a measured pair returns a
// Fade. The UI starts it once, then polls until ownership is settled.
// (nil, nil) permits a muted restart. An error rejects the exchange.
type Evaluate func(context.Context, config.Preset, *Ready) (*Fade, error)
type Fade struct {
	Mono  *dsp.Mono // separate from the unplayed, muted restart candidate
	Start func() PollFade
}
type PollFade func() (done, applied bool)

// SwitchRequest is transient UI state. It never crosses the audio callback.
type SwitchRequest struct {
	ID             uint64
	Action, Target string
}

// The UI owns Session until its event loop exits. Only then may audio.Run
// consume Next, after the previous stream and analysis worker have joined.
type Session struct {
	AutoNAMDBu  *float64          `json:"-"` // Offline branch measurements use the playback reference.
	MIDIOutput  config.MIDIOutput `json:"-"`
	Show        Show
	ShowError   error
	SongIndex   int // one-based, zero until a successful recall
	PendingSong int
	LatchedCC   [128]bool // accepted one-shot pedals across a Rig change, never persisted
	backupPath  string
	backupErr   error
	backupBase  stateRevision
	selection   selection
	queries     deletionHistory[queryDeletion]
	files       deletionHistory[recentDeletion]
	offline     offlineSelection
	MIDIDevice  string
	*Catalog
	// Keep processor preparation separate from matching: a song uses
	// the saved Rig as its reference, and preview returns reuse the old trim.
	PreparePlayback func(context.Context, config.Preset, int) (*Ready, error)
	MatchLevel      func(context.Context, config.Preset, *dsp.Mono) error
	Evaluate        Evaluate
	// BeginSwitch runs on the UI thread before dispatch to the preparation worker.
	BeginSwitch   func(context.Context, bool) context.Context
	Offline       bool
	Next, Return  *Ready
	SwitchID      uint64
	RestartNotice *SwitchRequest
	PackRestart   *PackRestart
	SwitchDraft   *DraftState
	BeforePreview *Performance
	Clock         int
	PlayView      bool             `json:"-"` // Keep the performance view across stream restarts.
	Tuner         TunerPreferences `json:"-"` // UI only, carried across Rig switches
	Click         *ClickSettings   `json:"-"` // UI only, carried across Rig switches
	writer        *selectionWriter
	showBase      stateRevision
	selectionBase *stateRevision
}

// AssignRigSlot records the path and version of a scanned Rig. Slot indices
// are zero-based. Even a file with identical bytes at another path is distinct.
func (s *Session) AssignRigSlot(index int, entry Entry) error {
	if index < 0 || index >= RigSlotCount {
		return errors.New("Invalid Rig slot")
	}
	if entry.Kind != "rig" || entry.Path == "" || entry.Hash == "" {
		return errors.New("Select a scanned Rig to assign")
	}
	s.selection.RigSlots[index] = rigSlot{File: fileKey(entry.Path), Hash: entry.Hash}
	s.selection.dirty = true
	return nil
}

func (s *Session) ClearRigSlot(index int) {
	if index >= 0 && index < RigSlotCount && s.selection.RigSlots[index] != (rigSlot{}) {
		s.selection.RigSlots[index] = rigSlot{}
		s.selection.dirty = true
	}
}

// ResolveRigSlot returns an Entry copy from the full catalog. Callers must
// revalidate a ready entry on the preparation worker before using it.
func (s *Session) ResolveRigSlot(index int) (Entry, RigSlotStatus) {
	if index < 0 || index >= RigSlotCount {
		return Entry{}, RigSlotEmpty
	}
	slot := s.selection.RigSlots[index]
	return s.ResolveRig(RigRef(slot))
}

func (s *Session) ResolveRig(slot RigRef) (Entry, RigSlotStatus) {
	if slot == (RigRef{}) {
		return Entry{}, RigSlotEmpty
	}
	for _, entry := range s.Entries {
		if fileKey(entry.Path) == slot.File {
			if entry.Kind != "rig" || entry.Hash == "" || entry.Hash != slot.Hash {
				return entry, RigSlotChanged
			}
			return entry, RigSlotReady
		}
	}
	for _, excluded := range s.Exclusions {
		if fileKey(excluded.Path) == slot.File {
			return Entry{}, RigSlotChanged
		}
	}
	return Entry{}, RigSlotMissing
}

// DraftState transfers the editor and its comparison point together.
type DraftState struct {
	Draft        Draft
	Saved        config.Preset
	BackupFailed bool
}

// PackRestart transfers editor ownership only after the old stream has joined.
type PackRestart struct {
	DraftState
	Fixture                   *Entry
	Base                      config.Preset
	Candidate                 *config.Preset
	Kind                      string
	Folder, Row, Stage        int
	Page, Block, Field, Band  int
	Active, Returning, Failed bool
}

type Draft struct {
	Preset     config.Preset
	Index      int
	undo, redo []config.Preset
}

const undoLimit = 32

func push[T any](stack []T, p T) []T {
	if len(stack) >= undoLimit {
		stack = stack[1:]
	}
	return append(stack, p)
}

func (d *Draft) Change(p config.Preset) {
	// A reload can produce a new Rig pointer with identical settings.
	if reflect.DeepEqual(d.Preset, p) {
		return
	}
	d.undo = push(d.undo, d.Preset)
	d.Preset = p
	d.Index = min(d.Index, max(0, len(p.Rig.Blocks)-1))
	d.redo = nil
}

func (d *Draft) Undo(redo bool) {
	from, to := &d.undo, &d.redo
	if redo {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return
	}
	*to = push(*to, d.Preset)
	d.Preset = (*from)[n-1]
	*from = (*from)[:n-1]
	d.Index = min(d.Index, max(0, len(d.Preset.Rig.Blocks)-1))
}

func newID(blocks []dsp.Block) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("block-%d", i)
		if !slices.ContainsFunc(blocks, func(b dsp.Block) bool { return b.ID == id }) {
			return id
		}
	}
}

// SetNAMRole records the user's classification, independent of gear metadata.
func (d *Draft) SetNAMRole(role string) error {
	switch role {
	case "", "amp_head", "amp_cab", "cab", "pedal", "preamp", "power_amp", "eq", "unknown":
		return d.setRole("nam", role)
	default:
		return fmt.Errorf("Unknown NAM role %q", role)
	}
}

func (d *Draft) SetIRRole(role string) error {
	switch role {
	case "", "cab", "room", "reverb":
		return d.setRole("ir", role)
	default:
		return fmt.Errorf("Unknown IR role %q", role)
	}
}

// Validate only the selected asset. Other stages may still be incomplete.
func (d *Draft) setRole(kind, role string) error {
	i := d.Index
	r := d.Preset.Rig
	if r == nil || i < 0 || i >= len(r.Blocks) || r.Blocks[i].Kind != kind {
		return fmt.Errorf("Select a %s stage", strings.ToUpper(kind))
	}
	data, hash, err := r.ReadBlockAsset(i)
	if err != nil {
		return err
	}
	b := r.Blocks[i]
	b.Role, b.SHA256 = role, hash
	if !b.IsAmp() {
		b.AmpGain, b.AmpTone = dsp.AmpGain{}, dsp.AmpTone{}
	}
	if kind == "ir" {
		if err := b.ValidateIR(data); err != nil {
			return fmt.Errorf("Stage %d %w", i+1, err)
		}
	}
	if r.Blocks[i].Role != role {
		p := Clone(d.Preset)
		p.Rig.Blocks[i] = b
		d.Change(p)
	}
	return nil
}

// Apply edits a copy. The running rig and undo snapshots stay immutable.
func (d *Draft) Apply(key string, e Entry) error {
	p := Clone(d.Preset)
	blocks, i := p.Rig.Blocks, d.Index
	if len(blocks) == 0 && key != "+" && key != "enter" {
		return errors.New("Add a stage first")
	}
	switch key {
	case "enter", "+":
		if e.Path == "" {
			return errors.New("No selection")
		}
		if e.Kind == "rig" || e.Kind == "preset" {
			label := "Rig"
			if e.Kind == "preset" {
				label = "Preset"
			}
			q, err := config.LoadLibraryFile(e.Path, e.dirs)
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("%s not found: %w", label, err)
			}
			if err != nil {
				return fmt.Errorf("%s load failed: %w", label, err)
			}
			if q.RigHash != e.Hash || (q.Rig == nil) != (e.Kind == "preset") {
				return fmt.Errorf("%s changed since scan: %q", label, e.Path)
			}
			if q.Rig == nil {
				// Keep the preset's input/output gains around a single unity stage.
				block := Entry{Kind: "nam", Path: q.ModelFile}.Block("amp")
				q.Rig = &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{block}}
				q.ModelFile = ""
			}
			q.Rig.FullScale = p.Rig.FullScale
			q, err = pin(q, true)
			if err != nil {
				return err
			}
			d.Change(q)
			d.Index = 0
			return nil
		}
		if key == "enter" && len(blocks) > 0 {
			old := blocks[i]
			// Keep the existing credit, role and size on a pinned stage.
			if e.samePinnedAsset(old) {
				return nil
			}
			b := e.Block(old.ID)
			// Keep the chosen IR use when replacing its WAV.
			if b.Kind == "ir" && old.Kind == "ir" && (old.Role == "room" || old.Role == "reverb" || old.Role == "cab") {
				b.Role = old.Role
			}
			b.Branch = blocks[i].Branch
			if b.IsAmp() {
				b.AmpGain, b.AmpTone = old.AmpGain, old.AmpTone
			}
			b.InDB, b.OutDB, b.Mix, b.Bypass, b.EQ = blocks[i].InDB, blocks[i].OutDB, blocks[i].Mix, blocks[i].Bypass, blocks[i].EQ
			blocks[i] = b
		} else {
			if len(blocks) >= 8 {
				return errors.New("Maximum of 8 stages")
			}
			b := e.Block(newID(blocks))
			if len(blocks) > 0 {
				b.Branch = blocks[i].Branch
			}
			// Keep additions inside the selected section, even in a draft
			// where one side of the split is still missing.
			i = len(blocks)
			for j, x := range blocks {
				if (b.Branch == "" && x.Branch != "") || (b.Branch != "post" && x.Branch == "post") {
					i = j
					break
				}
			}
			blocks = slices.Insert(blocks, i, b)
		}
	case "d":
		if len(blocks) >= 8 {
			return errors.New("Maximum of 8 stages")
		}
		b := blocks[i]
		b.ID = newID(blocks)
		blocks = slices.Insert(blocks, i+1, b)
		i++
	case "x":
		blocks = slices.Delete(blocks, i, i+1)
		i = max(0, min(i, len(blocks)-1))
	case "h", "l":
		j := i + 1
		if key == "h" {
			j = i - 1
		}
		if j < 0 || j >= len(blocks) {
			return nil
		}
		blocks[i], blocks[j] = blocks[j], blocks[i]
		i = j
	case "w":
		switch blocks[i].Branch {
		case "":
			blocks[i].Branch = "left"
		case "left":
			blocks[i].Branch = "right"
		case "right":
			blocks[i].Branch = "post"
		case "post":
			blocks[i].Branch = ""
		}
	case "z":
		if blocks[i].Kind != "nam" {
			return errors.New("Size applies only to NAM")
		}
		switch blocks[i].Size {
		case "smallest":
			blocks[i].Size = "full"
		case "full":
			blocks[i].Size = "default"
		default:
			blocks[i].Size = "smallest"
		}
		// Validate the selected stage, independently of the catalog cursor.
		// The rest of the Rig may still be incomplete during editing.
		data, hash, err := p.Rig.ReadBlockAsset(i)
		if err != nil {
			return err
		}
		if _, err := dsp.NewSizedNAM(data, blocks[i].Size); err != nil {
			return err
		}
		blocks[i].SHA256 = hash
	default:
		return fmt.Errorf("Unknown action %q", key)
	}
	// Keep the mixer through incomplete edits, but a fully serial draft
	// cannot be prepared or saved with a branch mixer. Undo keeps the original.
	if p.Rig.Mixer != nil && !slices.ContainsFunc(blocks, func(b dsp.Block) bool { return b.Branch != "" }) {
		p.Rig.Mixer = nil
	}
	p.Rig.Blocks = blocks
	d.Change(p)
	d.Index = i
	return nil
}

func (d *Draft) Rename(name string) {
	if strings.TrimSpace(name) != "" {
		p := d.Preset
		p.Name = name
		d.Change(p)
	}
}
