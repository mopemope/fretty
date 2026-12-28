package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
)

// Setup holds the settings shown during device selection. Current is nil on
// first use. Keep paths relative to the same file throughout the edit.
type Setup struct {
	Path    string
	Current *Config
	source  []byte
}

func PrepareSetup() (Setup, error) {
	user, err := UserPath()
	if err != nil {
		return Setup{}, err
	}
	path, err := DefaultPath()
	if errors.Is(err, ErrNoConfig) {
		return Setup{Path: user}, nil
	}
	if err != nil {
		return Setup{}, err
	}
	if path != user {
		return Setup{}, fmt.Errorf("Setup cannot edit system configuration %q. Copy it to %q and check relative paths before running setup again", path, user)
	}
	cfg, source, err := setupConfig(path)
	if err != nil {
		return Setup{}, fmt.Errorf("Existing configuration %q needs attention: %w", path, err)
	}
	return Setup{Path: path, Current: &cfg, source: source}, nil
}

func setupConfig(path string) (Config, []byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Config{}, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0200 == 0 {
		return Config{}, nil, errors.New("Setup requires a writable regular file, without a symlink")
	}
	return loadConfig(path)
}

// Save publishes only the reviewed devices and channel. It reports whether
// the user configuration was created or replaced.
func (s Setup) Save(ctx context.Context, audio Audio) (bool, error) {
	if s.Current == nil {
		err := SaveSetupContext(ctx, s.Path, audio)
		return err == nil, err
	}
	if err := audio.ValidatePlayback(); err != nil {
		return false, err
	}
	want := *s.Current
	want.Audio.InputDevice = audio.InputDevice
	want.Audio.OutputDevice = audio.OutputDevice
	want.Audio.InputChannel = audio.InputChannel
	if want.Audio == s.Current.Audio {
		return s.commit(ctx, "")
	}
	data, err := editSetupDevices(s.source, s.Current.Audio, audio)
	if err != nil {
		return false, err
	}
	temp, err := writeSetupTemp(filepath.Dir(s.Path), data)
	if err != nil {
		return false, err
	}
	defer os.Remove(temp)
	got, err := Load(temp)
	if err != nil {
		return false, err
	}
	if !reflect.DeepEqual(got, want) {
		return false, errors.New("Could not preserve existing settings")
	}
	return s.commit(ctx, temp)
}

// An unchanged selection has no staged file but still needs a current snapshot.
func (s Setup) commit(ctx context.Context, temp string) (bool, error) {
	// Serialize the version check and rename across setup processes. Lock the
	// directory since replacing the configuration changes its inode.
	folder, err := os.Open(filepath.Dir(s.Path))
	if err != nil {
		return false, err
	}
	defer folder.Close()
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return false, errors.New("Could not lock the configuration directory. Retry setup")
	}
	_, current, err := setupConfig(s.Path)
	if err != nil || !bytes.Equal(current, s.source) {
		return false, errors.New("Configuration changed during setup. Run fretty config setup again")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if temp == "" {
		return false, nil
	}
	err = os.Rename(temp, s.Path)
	return err == nil, err
}
