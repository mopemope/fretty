package recording

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	muted int32 = iota
	playing
	finished
	stopped
	starved
	failed
)

// Player is a single-producer, single-consumer ring. Positions are absolute
// F32 byte counts. Only Start can leave muted, all terminal states latch.
type Player struct {
	ring          [32768 * 8]byte
	total         int64
	written, read atomic.Int64
	state         atomic.Int32
	worker        chan error
}

func OpenPlayer(path string) (*Player, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("Expected a regular recording file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	n, err := recordingBytes(f, info, false)
	if err != nil {
		f.Close()
		return nil, err
	}
	p := &Player{total: int64(n) * 2, worker: make(chan error, 1)}
	go func() { p.worker <- errors.Join(p.fill(f), f.Close()) }()
	return p, nil
}

func recordingBytes(f *os.File, info os.FileInfo, di bool) (int, error) {
	st, err := f.Stat()
	var h [44]byte
	if err != nil || !st.Mode().IsRegular() || !os.SameFile(info, st) || st.Size() <= 44 || st.Size() > 44+4*MaxFrames || st.Size()%4 != 0 {
		return 0, errors.New("Invalid recording size or file")
	}
	n := int(st.Size() - 44)
	want := header(n)
	if di {
		if n > MaxDIFrames*4 {
			return 0, errors.New("DI too long")
		}
		want = diHeader(n)
	}
	if _, err = io.ReadFull(f, h[:]); err != nil || h != want {
		if di {
			return 0, errors.New("Expected FretTTY 48 kHz float32 mono DI WAV")
		}
		if err == nil && n <= MaxDIFrames*4 && h == diHeader(n) {
			return 0, errors.New("Dry DI recording. Use fretty tui --reamp DI.wav RIG")
		}
		return 0, errors.New("Expected FretTTY 48 kHz PCM16 stereo WAV")
	}
	return n, nil
}

func (p *Player) fill(r io.Reader) error {
	var raw [4096]byte
	for pos := int64(0); pos < p.total && !p.Done(); {
		n := min(int64(len(raw))*2, p.total-pos)
		if pos+n-p.read.Load() > int64(len(p.ring)) {
			time.Sleep(time.Millisecond)
			continue
		}
		if _, err := io.ReadFull(r, raw[:n/2]); err != nil {
			p.state.Store(failed)
			return err
		}
		// Chunks divide the ring exactly. Apply -18 dB once, preserving L/R.
		dst := p.ring[pos%int64(len(p.ring)):]
		for i := range n / 4 {
			x := int16(binary.LittleEndian.Uint16(raw[2*i:]))
			binary.NativeEndian.PutUint32(dst[4*i:], math.Float32bits(float32(x)*(0.12589254117941673/32768)))
		}
		pos += n
		p.written.Store(pos)
	}
	return nil
}

func (p *Player) Ready() bool { return p.written.Load() >= min(p.total, int64(len(p.ring))) }
func (p *Player) Start() bool { return p.Ready() && p.state.CompareAndSwap(muted, playing) }
func (p *Player) Done() bool  { return p.state.Load() >= finished }
func (p *Player) Stop() {
	p.state.CompareAndSwap(muted, stopped)
	p.state.CompareAndSwap(playing, stopped)
}
func (p *Player) Close() error {
	p.Stop()
	err := <-p.worker
	if p.state.Load() == starved {
		return errors.Join(err, errors.New("Recording playback buffer underrun"))
	}
	return err
}

func (p *Player) Render(out []byte) {
	clear(out)
	if p.state.Load() != playing {
		return
	}
	pos := p.read.Load()
	n := min(int64(len(out)), p.total-pos)
	if len(out)%8 != 0 || pos+n > p.written.Load() {
		p.state.CompareAndSwap(playing, starved)
		return
	}
	k := copy(out[:n], p.ring[pos%int64(len(p.ring)):])
	copy(out[k:n], p.ring[:])
	p.read.Store(pos + n)
	if p.state.Load() != playing {
		clear(out)
		return
	}
	if pos+n == p.total {
		p.state.CompareAndSwap(playing, finished)
	}
}

func (p *Player) Finished() bool { return p.state.Load() == finished }
