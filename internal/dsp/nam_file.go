package dsp

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
)

const maxNAMBytes = 16 << 20

// LoadNAM prepares a fresh muted processor for either playback or offline use.
func LoadNAM(path string) (*Mono, error) {
	return LoadSizedNAM(path, "default")
}

// LoadCheckedNAM probes the explicit capture before returning a fresh, muted
// playback processor from the same bytes.
func LoadCheckedNAM(path string) (*Mono, error) {
	return loadSizedNAM(path, "default", true)
}

func LoadSizedNAM(path, size string) (*Mono, error) {
	return loadSizedNAM(path, size, false)
}

func loadSizedNAM(path, size string, check bool) (*Mono, error) {
	data, err := readNAM(path)
	if err != nil {
		return nil, fmt.Errorf("model_file: %w", err)
	}
	return prepareBytes(data, size, check)
}

// LoadSessionNAM verifies and retains exactly the bytes used for playback.
func LoadSessionNAM(path, hash string, check bool) (*Mono, error) {
	data, _, err := (Block{Kind: "nam", File: path, SHA256: hash}).ReadAsset()
	if err != nil {
		return nil, fmt.Errorf("model_file: %w", err)
	}
	m, err := prepareBytes(data, "default", check)
	if err != nil {
		return nil, err
	}
	edit := Edit{Gate: DefaultGate()}
	edit.Blocks[0] = BlockEdit{Mix: 1, EQ: DefaultEQ()}
	return m.attachSession(data, edit)
}

// Reuse the prepared capture as one unity stage. The existing chain owns
// Gate and master EQ history without a second load or a new callback path.
func (m *Mono) attachSession(data []byte, edit Edit) (*Mono, error) {
	c := &chain{stages: []stage{{model: m.model, input: 1, correction: 1}}}
	if m.sessionCab.data != nil {
		taps, err := decodeIR(m.sessionCab.data)
		if err != nil {
			return nil, err
		}
		cab := stage{ir: newFIR(taps[0]), cabWait: cabWait(taps), input: 1, correction: 1}
		if len(taps) == 2 {
			c.right, c.stereoIR = &rightChannel{}, true
			cab.second = &irChannel{ir: newFIR(taps[1])}
		}
		c.stages = append(c.stages, cab)
		c.partitionCabs(partitionBudget)
	} else {
		edit.Blocks[1] = BlockEdit{}
	}
	c.splitAt = len(c.stages)
	p, err := edit.compile(c.splitAt)
	if err != nil {
		return nil, err
	}
	p.amps[0] = true
	m.chain = c
	m.autoReference = m.info.InputLevelDBu
	p.trim = initialTrim(m.autoReference, false)
	m.model = nil
	p.prepareFX(nil)
	p.shift = edit.Pitch.prepare()
	m.effects.Store(p)
	m.sessionNAM = data
	return m, nil
}

// SessionNAMHash identifies the prepared bytes before starting the stream.
func (m *Mono) SessionNAMHash() string {
	if m == nil || len(m.sessionNAM) == 0 {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(m.sessionNAM))
}

type sessionCab struct {
	path string
	data []byte
}

func (m *Mono) SessionCabFile() string { return m.sessionCab.path }

// SessionBlocks describes the retained assets in attachSession order.
// The control side overlays the current edits at save time.
func (m *Mono) SessionBlocks(modelFile string) []Block {
	hash := m.SessionNAMHash()
	if hash == "" || modelFile == "" {
		return nil
	}
	blocks := []Block{{ID: "amp", Kind: "nam", Role: "unknown", File: modelFile, SHA256: hash}}
	if m.sessionCab.data != nil {
		blocks = append(blocks, Block{ID: "cab", Kind: "ir", Role: "cab", File: m.sessionCab.path, SHA256: fmt.Sprintf("%x", sha256.Sum256(m.sessionCab.data))})
	}
	return blocks
}

// WithCabIR prepares a separate muted processor. An empty path removes
// the cabinet. Neither this nor rollback reopens the active capture.
func (m *Mono) WithCabIR(path, hash string) (*Mono, error) {
	cab := sessionCab{path: path}
	if path != "" {
		data, _, err := (Block{Kind: "ir", File: path, SHA256: hash}).ReadAsset()
		if err != nil {
			return nil, err
		}
		cab.data = data
		// Exercise both the capture and the full IR tail on private history.
		probe, err := m.restartSession(cab)
		if err != nil {
			return nil, err
		}
		probe.SetGains(m.GainTargets())
		probe.SetMuted(false)
		if !probe.ProbeRig() {
			return nil, errors.New("Non-finite Cab IR output")
		}
	}
	return m.restartSession(cab)
}

// RestartNAM builds independent history without reopening the previous file.
func (m *Mono) RestartNAM() (*Mono, error) {
	return m.restartSession(m.sessionCab)
}

func (m *Mono) restartSession(cab sessionCab) (*Mono, error) {
	next, err := NewNAM(m.sessionNAM)
	if err != nil {
		return nil, err
	}
	next.sessionCab = cab
	edit := m.Settings()
	// Only a newly added cabinet needs defaults. Zero Mix is a valid edit.
	if cab.data != nil && m.sessionCab.data == nil {
		edit.Blocks[1] = BlockEdit{Mix: 1, EQ: DefaultEQ()}
	}
	return next.attachSession(m.sessionNAM, edit)
}

func prepareBytes(data []byte, size string, check bool) (*Mono, error) {
	src, err := parseNAM(data)
	if err != nil {
		return nil, fmt.Errorf("Cannot initialize NAM model: %w", err)
	}
	mono, err := src.build(size)
	if err != nil {
		return nil, fmt.Errorf("Cannot initialize NAM model: %w", err)
	}
	if check {
		if _, err := probeNAM(mono); err != nil {
			return nil, err
		}
		return src.build(size)
	}
	return mono, nil
}

func readNAM(path string) ([]byte, error) {
	f, size, err := openAsset(path, maxNAMBytes, errNAMSize)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readNAMFile(f, size, nil)
}

func openAsset(path string, limit int64, tooLarge error) (*os.File, int64, error) {
	// Reject devices and FIFOs before opening, then check the opened file too.
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errors.New("Specify a regular file")
	}
	f, err := openAssetFile(path)
	if err != nil {
		return nil, 0, err
	}

	opened, err := f.Stat()
	if err == nil && !opened.Mode().IsRegular() {
		err = errors.New("Specify a regular file")
	}
	if err == nil && !os.SameFile(info, opened) {
		err = errors.New("File changed while opening")
	}
	if err == nil && (opened.Size() < 0 || opened.Size() > limit) {
		err = tooLarge
	}
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, opened.Size(), nil
}

// ReadNAMInto reuses scan-local storage. The extra byte detects growth beyond
// the size charged to the traversal budget. Never retain the result for playback.
func ReadNAMInto(path string, size int64, scratch []byte) ([]byte, error) {
	if size < 0 || size > maxNAMBytes {
		return nil, errNAMSize
	}
	f, _, err := openAsset(path, maxNAMBytes, errNAMSize)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readNAMFile(f, size, scratch)
}

// Read one extra byte to detect growth without a second model-sized buffer.
// The caller owns the storage, and only scans may reuse it across files.
func readNAMFile(f *os.File, size int64, scratch []byte) ([]byte, error) {
	buf := slices.Grow(scratch[:0], int(size)+1)[:size+1]
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, err
	}
	if int64(n) != size {
		return nil, errors.New("File size changed during read")
	}
	return buf[:n], nil
}

func readAsset(path string, limit int64, tooLarge error) ([]byte, error) {
	f, _, err := openAsset(path, limit, tooLarge)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, tooLarge
	}
	return data, nil
}

var errNAMSize = fmt.Errorf("NAM file exceeds %d MiB", maxNAMBytes>>20)

// CheckNAM runs only on its own offline instance. Never reuse the probe's
// unmuted state or signal history for playback.
func CheckNAM(path string) (NAMInfo, error) {
	return CheckSizedNAM(path, "default")
}
func CheckSizedNAM(path, size string) (NAMInfo, error) {
	mono, err := LoadSizedNAM(path, size)
	if err != nil {
		return NAMInfo{}, err
	}
	return probeNAM(mono)
}

// CheckNAMBytes probes exactly the bytes about to be imported.
func CheckNAMBytes(data []byte) error {
	mono, err := NewNAM(data)
	if err != nil {
		return err
	}
	_, err = probeNAM(mono)
	return err
}

func probeNAM(mono *Mono) (NAMInfo, error) {
	mono.SetMuted(false)
	const block = 256
	var signal [2*block + 17]float32
	for i := range signal {
		signal[i] = float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/48000))
	}
	for start := 0; start < len(signal); start += block {
		samples := signal[start:min(start+block, len(signal))]
		// Process detects non-finite inference before clearing the failed block.
		if !mono.Process(samples, samples) {
			return NAMInfo{}, errors.New("Non-finite output during test inference")
		}
	}
	return mono.info, nil
}
