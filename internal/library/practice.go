package library

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mopemope/fretty/internal/practice"
)

type Section struct {
	Name     string
	Settings practice.Settings
}

type Sections [3]*Section

// Practice stores no audio or source path. Only reopening the same WAV can
// restore its markers. Setlist songs may share a WAV with different loops.
type Practice struct {
	Sections Sections `json:"sections,omitzero"`
	Hash     string
	Frames   int
	Settings practice.Settings
}

func (v Practice) valid() bool {
	for _, section := range v.Sections {
		if section != nil && (!validLabel(section.Name) || !section.Settings.Valid(v.Frames) || !section.Settings.Loop) {
			return false
		}
	}
	return len(v.Hash) == 64 && strings.Trim(v.Hash, "0123456789abcdef") == "" && v.Settings.Valid(v.Frames)
}

func practicePath(hash string) (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" {
		return "", errors.New("Invalid WAV identity")
	}
	return filepath.Join(dir, "practice", hash+".json"), nil
}

func LoadPractice(track *practice.Track) (*Practice, error) {
	path, err := practicePath(track.Hash)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	invalid := errors.New("Cannot read saved practice")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4097))
	var v Practice
	if err != nil || len(data) > 4096 || json.Unmarshal(data, &v, json.RejectUnknownMembers(true)) != nil || !v.valid() || v.Hash != track.Hash || v.Frames != track.Len() {
		return nil, invalid
	}
	return &v, nil
}

func (v Practice) Save() error {
	if !v.valid() {
		return errors.New("Invalid practice settings")
	}
	path, err := practicePath(v.Hash)
	if err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeState(path, data)
}
