package toneplan

import (
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"syscall"

	"github.com/mopemope/fretty/internal/privatedata"
)

const (
	MaxSongs     = 256
	songFile     = "tones.json"
	maxSongBytes = MaxSongs*(MaxJSON+1) + 2
)

func songsUnavailable() Result {
	return songError("songs_unavailable", "Check private song storage, permissions and available space, or retry after another writer finishes.")
}

type songStore struct {
	root *os.Root
	lock *os.File
}

// Readers see either complete file across a rename. Only writers need a
// lock, held on the directory so it survives replacement of the data file.
func openSongs(create bool) (*songStore, error) {
	path, err := privatedata.Path("songs")
	if err != nil {
		return nil, err
	}
	root, err := privatedata.Open(path, create)
	if !create && errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &songStore{root: root}, nil
}

func (s *songStore) close() {
	if s.lock != nil {
		s.lock.Close()
	}
	s.root.Close()
}

func (s *songStore) lockWriter() error {
	f, err := s.root.Open(".")
	if err != nil {
		return err
	}
	s.lock = f
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func readSongs() ([]savedSong, error) {
	s, err := openSongs(false)
	if err != nil || s == nil {
		return nil, err
	}
	defer s.close()
	return s.read()
}

func (s *songStore) read() ([]savedSong, error) {
	st, err := s.root.Lstat(songFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || !private(st) || st.Sys().(*syscall.Stat_t).Nlink != 1 || st.Size() > maxSongBytes {
		return nil, Invalid
	}
	f, err := s.root.OpenFile(songFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(st, opened) {
		return nil, Invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSongBytes+1))
	var raw []jsontext.Value
	if err != nil || len(data) > maxSongBytes || json.Unmarshal(data, &raw) != nil || raw == nil || len(raw) > MaxSongs {
		return nil, Invalid
	}
	rows := make([]savedSong, len(raw))
	keys := map[SongKey]bool{}
	versions := map[string]bool{}
	for i, b := range raw {
		row := &rows[i]
		if Decode(b, row) != nil || !row.validKey() || !validRevision(row.Revision) || keys[row.lower()] || versions[row.Revision] {
			return nil, Invalid
		}
		p := row.Plan
		if (p.Version != 3 && p.Version != 4) || p.Style != "" || p.Steps != nil || p.Amp.downloaded() ||
			!(guideRequest{Amp: &p.Amp, Cab: p.Cab}).valid() || (p.Amp.Role != "amp_head" && p.Amp.Role != "amp_cab") || (p.Amp.Role == "amp_head") != (p.Cab != nil) {
			return nil, Invalid
		}
		if _, err := p.annotated(); err != nil {
			return nil, Invalid
		}
		keys[row.lower()] = true
		versions[row.Revision] = true
	}
	return rows, nil
}

func (s *songStore) write(rows []savedSong) error {
	data, err := json.Marshal(rows)
	if err != nil || len(data) > maxSongBytes {
		return Invalid
	}
	name := ".pending-" + rand.Text()
	f, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer s.root.Remove(name)
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = s.root.Rename(name, songFile); err != nil {
		return err
	}
	return s.lock.Sync()
}
