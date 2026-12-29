package recording

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// ExportStereo publishes a new file in an explicitly selected directory.
// As with live takes, incomplete output has no name, even on interruption.
func ExportStereo(path string, audio [2][]float32, check func() error) error {
	if len(audio[0]) == 0 || len(audio[0]) != len(audio[1]) || len(audio[0]) > MaxFrames || !strings.EqualFold(filepath.Ext(path), ".wav") {
		return errors.New("Specify a new .wav file and a nonempty stereo render")
	}
	parent, name := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	f, err := anonymous(root)
	if err != nil {
		return fmt.Errorf("Cannot create anonymous WAV: %w", err)
	}
	inode, err := pin(f)
	if err != nil {
		f.Close()
		return err
	}
	defer inode.Close()
	if err = writeFloatWAV(f, audio); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = verifyInode(inode, int64(58+len(audio[0])*8)); err != nil {
		return err
	}
	source, err := selectSource(inode, root, linkFile)
	if err != nil {
		return err
	}
	if source.fd != inode {
		defer source.fd.Close()
	}
	if check != nil {
		if err = check(); err != nil {
			return err
		}
	}
	old, err := dir.Stat()
	if err != nil {
		return err
	}
	current, err := os.Stat(parent)
	if err != nil || !os.SameFile(old, current) {
		return errors.New("Output directory changed")
	}
	if err = linkFile(source, dir, name, nil); err != nil {
		return fmt.Errorf("Cannot create new WAV %q: %w", path, err)
	}
	actual, err := os.Lstat(path)
	saved, statErr := inode.Stat()
	if err != nil || statErr != nil || !os.SameFile(actual, saved) {
		return fmt.Errorf("WAV published but destination unverified %q", path)
	}
	return nil
}

func writeFloatWAV(w io.Writer, audio [2][]float32) error {
	// WAVE_FORMAT_IEEE_FLOAT, WAVEFORMATEX with cbSize=0, fact in frames.
	var h [58]byte
	n := uint32(len(audio[0]))
	le := binary.LittleEndian
	copy(h[:], "RIFF")
	le.PutUint32(h[4:], 50+8*n)
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], 18)
	le.PutUint16(h[20:], 3)
	le.PutUint16(h[22:], 2)
	le.PutUint32(h[24:], Rate)
	le.PutUint32(h[28:], Rate*8)
	le.PutUint16(h[32:], 8)
	le.PutUint16(h[34:], 32)
	copy(h[38:], "fact")
	le.PutUint32(h[42:], 4)
	le.PutUint32(h[46:], n)
	copy(h[50:], "data")
	le.PutUint32(h[54:], 8*n)
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	var block [4096 * 8]byte
	for start := 0; start < len(audio[0]); start += 4096 {
		count := min(4096, len(audio[0])-start)
		for i := range count {
			for ch := range audio {
				x := audio[ch][start+i]
				if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) {
					return errors.New("Non-finite WAV sample")
				}
				le.PutUint32(block[8*i+ch*4:], math.Float32bits(x))
			}
		}
		if _, err := w.Write(block[:8*count]); err != nil {
			return err
		}
	}
	return nil
}
