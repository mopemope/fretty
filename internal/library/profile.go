package library

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/mopemope/fretty/internal/assetcredit"
)

// Only the directions of paired differences are persisted, in order:
// low, mid, high (level compensated) and crest factor.
type ToneVote [4]int

func (v ToneVote) Reverse() ToneVote {
	for i := range v {
		v[i] = -v[i]
	}
	return v
}

func (v ToneVote) valid() bool {
	for _, x := range v {
		if x < -1 || x > 1 {
			return false
		}
	}
	return v != (ToneVote{})
}

const profileLimit = 100

type toneHistory struct {
	Version int        `json:"version"`
	Votes   []ToneVote `json:"votes"`
}

type Preference struct {
	Lower  int    `json:"lower"`
	Higher int    `json:"higher"`
	Trend  string `json:"trend"`
}

type ToneProfile struct {
	Count  int        `json:"choices"`
	Low    Preference `json:"low"`
	Middle Preference `json:"mid"`
	High   Preference `json:"high"`
	Crest  Preference `json:"crest"`
}

func (h toneHistory) summary() ToneProfile {
	p := ToneProfile{Count: len(h.Votes)}
	for i, d := range []*Preference{&p.Low, &p.Middle, &p.High, &p.Crest} {
		for _, v := range h.Votes {
			switch v[i] {
			case -1:
				d.Lower++
			case 1:
				d.Higher++
			}
		}
		total := d.Lower + d.Higher
		switch {
		case total < 3:
			d.Trend = "insufficient"
		case d.Lower*3 >= 2*total:
			d.Trend = "lower"
		case d.Higher*3 >= 2*total:
			d.Trend = "higher"
		default:
			d.Trend = "mixed"
		}
	}
	return p
}

var errProfile = errors.New("Cannot read or update personal tone profile")

func readHistory(path string) (toneHistory, error) {
	var h toneHistory
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return toneHistory{Version: 1}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return h, errProfile
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return h, errProfile
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) || st.Mode().Perm() != 0600 {
		return h, errProfile
	}
	stat := st.Sys().(*syscall.Stat_t)
	if stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		return h, errProfile
	}
	data, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil || len(data) > 8192 || !assetcredit.StrictJSON(data, &h) || h.Version != 1 || h.Votes == nil || len(h.Votes) > profileLimit {
		return h, errProfile
	}
	for _, v := range h.Votes {
		if !v.valid() {
			return h, errProfile
		}
	}
	return h, nil
}

func ReadToneProfile() (ToneProfile, error) {
	dir, err := stateDir()
	if err != nil {
		return ToneProfile{}, errProfile
	}
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return toneHistory{}.summary(), nil
	}
	if directDirectory(dir) != nil {
		return ToneProfile{}, errProfile
	}
	h, err := readHistory(filepath.Join(dir, "tone-profile.json"))
	if err != nil {
		return ToneProfile{}, err
	}
	return h.summary(), nil
}

// Serialize read-modify-rename across simultaneous comparison sessions.
// A read-only profile request never creates files or takes a write lock.
func updateProfile(edit func(*toneHistory) error) (ToneProfile, error) {
	dir, err := stateDir()
	if err != nil {
		return ToneProfile{}, errProfile
	}
	if edit == nil {
		if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
			return ToneProfile{}, nil
		}
	} else if err := os.MkdirAll(dir, 0700); err != nil {
		return ToneProfile{}, errProfile
	}
	if directDirectory(dir) != nil {
		return ToneProfile{}, errProfile
	}
	folder, err := openScanDir(dir)
	if err != nil {
		return ToneProfile{}, errProfile
	}
	defer folder.Close()
	if syscall.Flock(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return ToneProfile{}, errors.New("Profile busy, retry")
	}
	path := filepath.Join(dir, "tone-profile.json")
	if edit == nil {
		if st, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return ToneProfile{}, nil
		} else if err != nil || !st.Mode().IsRegular() || os.Remove(path) != nil {
			return ToneProfile{}, errProfile
		}
		return ToneProfile{}, nil
	}
	h, err := readHistory(path)
	if err != nil {
		return ToneProfile{}, err
	}
	if err := edit(&h); err != nil {
		return ToneProfile{}, err
	}
	data, err := json.Marshal(h)
	if err != nil || writeState(path, data) != nil {
		return ToneProfile{}, errProfile
	}
	return h.summary(), nil
}

func SaveToneVote(v ToneVote) (ToneProfile, error) {
	if !v.valid() {
		return ToneProfile{}, errProfile
	}
	return updateProfile(func(h *toneHistory) error {
		h.Votes = append(h.Votes, v)
		if len(h.Votes) > profileLimit {
			h.Votes = h.Votes[1:]
		}
		return nil
	})
}

func UndoToneVote() (ToneProfile, error) {
	return updateProfile(func(h *toneHistory) error {
		if len(h.Votes) == 0 {
			return errors.New("No choice to undo")
		}
		h.Votes = h.Votes[:len(h.Votes)-1]
		return nil
	})
}

func ClearToneProfile() error {
	_, err := updateProfile(nil)
	return err
}
