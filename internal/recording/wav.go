// Package recording writes private, bounded stereo takes on the worker thread.
package recording

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const Rate = 48000
const MaxFrames = Rate * 600

type file interface {
	io.Writer
	io.WriterAt
	Sync() error
	Close() error
}

type WAV struct {
	dir        *os.Root
	f          file
	info       os.FileInfo
	temp, name string
	frames     int
	failure    error
	buf        [512 * 4]byte
}

func destination(exclude []string) (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	base = strings.TrimRight(base, "/")
	if !filepath.IsAbs(base) || filepath.Clean(base) != base || !utf8.ValidString(base) || strings.IndexFunc(base, unicode.IsControl) >= 0 {
		return "", errors.New("録音先のパスが不正です")
	}
	path := filepath.Join(base, "fretty", "recordings")
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for _, dir := range append(exclude, cwd) {
		if dir == "" {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		if resolved, e := filepath.EvalSymlinks(abs); e == nil {
			abs = resolved
		}
		if rel, e := filepath.Rel(abs, path); e == nil && (rel == "." || filepath.IsLocal(rel)) {
			return "", errors.New("作業場所・素材の下には録音できません")
		}
	}
	return path, nil
}

func owner(info os.FileInfo) uint32 { return info.Sys().(*syscall.Stat_t).Uid }

// Descend through pinned directories. Shared sticky ancestors (e.g. /tmp)
// are allowed only above the user-owned data home.
func privateDir(path string, create bool) (*os.Root, error) {
	root, err := os.OpenRoot("/")
	if err != nil {
		return nil, err
	}
	defer func() {
		if root != nil {
			root.Close()
		}
	}()
	top, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, name := range parts {
		info, e := root.Lstat(name)
		if create && errors.Is(e, os.ErrNotExist) {
			if e = root.Mkdir(name, 0700); e != nil {
				return nil, e
			}
			info, e = root.Lstat(name)
		}
		if e != nil {
			return nil, e
		}
		mine := owner(info) == uint32(os.Geteuid())
		trusted := mine || owner(info) == owner(top)
		safe := info.Mode().Perm()&0022 == 0
		if !info.IsDir() || !trusted || (!safe && info.Mode()&os.ModeSticky == 0) ||
			(i >= len(parts)-3 && (!mine || !safe)) || (i >= len(parts)-2 && info.Mode().Perm() != 0700) {
			return nil, fmt.Errorf("録音先の所有者・権限・リンクを確認してください (%q)", name)
		}
		next, e := root.OpenRoot(name)
		if e != nil {
			return nil, e
		}
		root.Close()
		root = next
		actual, e := root.Stat(".")
		if e != nil || !os.SameFile(info, actual) {
			return nil, errors.New("録音先が変更されました")
		}
		if mine && safe {
			if _, e := root.Lstat(".git"); e == nil || !errors.Is(e, os.ErrNotExist) {
				return nil, errors.New("Git 作業場所には録音できません")
			}
		}
	}
	dir := root
	root = nil
	return dir, nil
}

func New(exclude ...string) (*WAV, error) {
	path, err := destination(exclude)
	if err != nil {
		return nil, err
	}
	dir, err := privateDir(path, true)
	if err != nil {
		return nil, err
	}
	var id [6]byte
	rand.Read(id[:])
	name := time.Now().UTC().Format("20060102T150405Z-") + hex.EncodeToString(id[:]) + ".wav"
	w := &WAV{dir: dir, name: name, temp: "." + name + ".tmp"}
	f, err := dir.OpenFile(w.temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		dir.Close()
		return nil, err
	}
	w.f = f
	w.info, err = f.Stat()
	if err == nil && w.info.Mode().Perm() != 0600 {
		err = errors.New("録音ファイルの権限が不正です")
	}
	if err == nil {
		err = w.write(make([]byte, 44))
	}
	if err != nil {
		_, err = w.Finish(err, nil)
		return nil, err
	}
	return w, nil
}

func (w *WAV) write(data []byte) error {
	n, err := w.f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	w.failure = err
	return err
}

func pcm(x float32) int16 {
	if !(-math.MaxFloat32 <= x && x <= math.MaxFloat32) {
		return 0
	}
	return int16(min(32767, max(-32768, math.Round(float64(x)*32768))))
}

func (w *WAV) WriteBlock(raw []byte) error {
	if w.failure != nil {
		return w.failure
	}
	if len(raw)%8 != 0 {
		w.failure = errors.New("不完全な録音フレーム")
		return w.failure
	}
	raw = raw[:min(len(raw), 8*(MaxFrames-w.frames))]
	for len(raw) > 0 {
		n := min(len(raw)/8, len(w.buf)/4)
		for i := range n * 2 {
			x := math.Float32frombits(binary.NativeEndian.Uint32(raw[i*4:]))
			binary.LittleEndian.PutUint16(w.buf[i*2:], uint16(pcm(x)))
		}
		if err := w.write(w.buf[:n*4]); err != nil {
			return err
		}
		w.frames += n
		raw = raw[n*8:]
	}
	return nil
}

func (w *WAV) finalize() error {
	if w.frames == 0 {
		return errors.New("録音が空です")
	}
	var h [44]byte
	le := binary.LittleEndian
	size := uint32(w.frames * 4)
	copy(h[:], "RIFF")
	le.PutUint32(h[4:], 36+size)
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], 16)
	le.PutUint16(h[20:], 1)
	le.PutUint16(h[22:], 2)
	le.PutUint32(h[24:], Rate)
	le.PutUint32(h[28:], Rate*4)
	le.PutUint16(h[32:], 4)
	le.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	le.PutUint32(h[40:], size)
	if n, err := w.f.WriteAt(h[:], 0); err != nil {
		return err
	} else if n != len(h) {
		return io.ErrShortWrite
	}
	return w.f.Sync()
}

// Rewalk without creating anything. A pinned directory can stay open after
// it has been moved or replaced, while its advertised path is no longer valid.
func (w *WAV) verifyDir() error {
	current, err := privateDir(w.dir.Name(), false)
	if err != nil {
		return err
	}
	defer current.Close()
	a, err := current.Stat(".")
	if err != nil {
		return err
	}
	b, err := w.dir.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(a, b) {
		return errors.New("録音先が変更されました")
	}
	return nil
}

func (w *WAV) ownFile(name string) (os.FileInfo, error) {
	info, e := w.dir.Lstat(name)
	if e != nil || w.info == nil || !os.SameFile(info, w.info) {
		return nil, fmt.Errorf("録音ファイルを確認できません %q", filepath.Join(w.dir.Name(), name))
	}
	return info, nil
}

func (w *WAV) removeOwn(name string) error {
	if _, err := w.ownFile(name); err != nil {
		return err
	}
	if err := w.dir.Remove(name); err != nil {
		return fmt.Errorf("録音ファイル残存 %q", filepath.Join(w.dir.Name(), name))
	}
	return nil
}

func (w *WAV) verify(name string, links uint64) error {
	info, err := w.ownFile(name)
	if err != nil {
		return err
	}
	if owner(info) != uint32(os.Geteuid()) || info.Mode().Perm() != 0600 || uint64(info.Sys().(*syscall.Stat_t).Nlink) != links || info.Size() != int64(44+w.frames*4) {
		return errors.New("録音ファイルの所有者・権限・リンク数・サイズが変わりました")
	}
	return nil
}

// Finish consumes the writer, including on abort. A nonempty path with an
// error means publication succeeded but temporary name cleanup failed.
func (w *WAV) Finish(abort error, check func() error) (path string, err error) {
	defer w.dir.Close()
	defer func() {
		if cleanup := w.removeOwn(w.temp); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
	}()
	err = errors.Join(abort, w.failure)
	if err == nil {
		err = w.finalize()
	}
	err = errors.Join(err, w.f.Close())
	if err != nil {
		return "", err
	}
	if check != nil {
		if err = check(); err != nil {
			return "", err
		}
	}
	if err = w.verifyDir(); err != nil {
		return "", err
	}
	if err = w.verify(w.temp, 1); err != nil {
		return "", err
	}
	if check != nil {
		if err = check(); err != nil {
			return "", err
		}
	}
	if err = w.dir.Link(w.temp, w.name); err != nil {
		return "", err
	}

	// Link can itself block past shutdown. Only roll back the link created
	// above, never a collision or a replacement with a different identity.
	err = w.verify(w.name, 2)
	if err == nil {
		err = w.verifyDir()
	}
	if err == nil && check != nil {
		err = check()
	}
	if err != nil {
		return "", errors.Join(err, w.removeOwn(w.name))
	}
	return filepath.Join(w.dir.Name(), w.name), nil
}
