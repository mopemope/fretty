package recording

import (
	"crypto/sha256"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
)

// Pair groups native takes, newest first. A longer Mix can include sound
// after the DI time limit and must never be treated as an aligned target.
type Pair struct {
	Name    string
	Mix, DI Take
}

func Pairs() ([]Pair, error) {
	takes, err := Recent(4096)
	if err != nil {
		return nil, err
	}
	var pairs []Pair
	for _, t := range takes {
		stem := strings.TrimSuffix(filepath.Base(t.Path), ".wav")
		name := strings.TrimSuffix(stem, ".di")
		if len(pairs) == 0 || pairs[len(pairs)-1].Name != name {
			pairs = append(pairs, Pair{Name: name})
		}
		p := &pairs[len(pairs)-1]
		if stem != name {
			p.DI = t
		} else {
			p.Mix = t
		}
	}
	return pairs, nil
}

func (p Pair) Aligned() bool { return p.DI.Frames > 0 && p.DI.Frames == p.Mix.Frames }

// Read one explicit selection. This never creates or uses a persisted
// selection for external tools. Native headers are validated byte for byte.
func (p Pair) payload(di bool, listed os.FileInfo) ([]byte, error) {
	t, suffix := p.DI, ".di.wav"
	if !di {
		if !p.Aligned() {
			return nil, DIChanged
		}
		t, suffix = p.Mix, ".wav"
	}
	dir, err := recordingsDir()
	if err != nil || t.Path != filepath.Join(dir, p.Name+suffix) || filepath.Base(t.Path) != p.Name+suffix {
		return nil, DIChanged
	}
	root, err := selectionRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	raw, err := readNative(root, p.Name+suffix, di, listed)
	if err != nil || len(raw)/4 != t.Frames {
		return nil, DIChanged
	}
	return raw, nil
}

func (p Pair) ReadDI() ([]float32, [32]byte, error) {
	raw, err := p.payload(true, p.DI.info)
	if err != nil {
		return nil, [32]byte{}, err
	}
	dry, err := decodeDry(raw)
	return dry, sha256.Sum256(raw), err
}

func (p Pair) ReadMix() ([2][]float32, [32]byte, error) {
	var out [2][]float32
	raw, err := p.payload(false, p.Mix.info)
	if err != nil {
		return out, [32]byte{}, err
	}
	for c := range out {
		out[c] = make([]float32, p.Mix.Frames)
		for i := range out[c] {
			out[c][i] = float32(int16(binary.LittleEndian.Uint16(raw[i*4+c*2:]))) / 32768
		}
	}
	return out, sha256.Sum256(raw), nil
}

func (p Pair) Unchanged(di bool, hash [32]byte) bool {
	// After selection, compare the actual samples even if the file was restored.
	raw, err := p.payload(di, nil)
	return err == nil && sha256.Sum256(raw) == hash
}
