package config

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

//go:embed example.toml
var example []byte

// configHome is the XDG config base: an absolute XDG_CONFIG_HOME, else $HOME/.config.
func configHome() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("Set XDG_CONFIG_HOME or HOME to an absolute path")
		}
		dir = filepath.Join(home, ".config")
	}
	return dir, nil
}

// UserPath returns the XDG user configuration path irrespective of existence.
func UserPath() (string, error) {
	dir, err := configHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fretty", "config.toml"), nil
}

// DownloadDir returns the user's download folder without checking that it exists.
// An absolute XDG_DOWNLOAD_DIR wins, then user-dirs.dirs, then $HOME/Downloads.
func DownloadDir() (string, error) {
	if dir := os.Getenv("XDG_DOWNLOAD_DIR"); filepath.IsAbs(dir) {
		return filepath.Clean(dir), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		home = ""
	}
	if cfg, err := configHome(); err == nil {
		if data, err := os.ReadFile(filepath.Join(cfg, "user-dirs.dirs")); err == nil {
			if dir := userDirsDownload(string(data), home); dir != "" {
				return dir, nil
			}
		}
	}
	if home == "" {
		return "", errors.New("Set XDG_DOWNLOAD_DIR or HOME to an absolute path")
	}
	return filepath.Join(home, "Downloads"), nil
}

func userDirsDownload(text, home string) string {
	dir := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		value, ok := strings.CutPrefix(line, "XDG_DOWNLOAD_DIR=")
		if !ok {
			continue
		}
		dir = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	if rest, ok := strings.CutPrefix(dir, "$HOME"); ok && (rest == "" || rest[0] == '/') {
		if home == "" {
			return ""
		}
		dir = home + rest
	}
	if !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Clean(dir)
}

// Init creates a private template without replacing an existing configuration.
func Init() (string, error) {
	path, err := UserPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(example)
	if err = errors.Join(err, f.Close()); err != nil {
		// Never leave a partial template that blocks the next init.
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// SaveSetup publishes a complete BYPASS config without replacing any directory
// entry at path, including a symlink or another setup process's file.
func SaveSetup(path string, audio Audio) error {
	return SaveSetupContext(context.Background(), path, audio)
}

// SaveSetupContext also checks for cancellation immediately before publication.
func SaveSetupContext(ctx context.Context, path string, audio Audio) error {
	if filepath.Ext(path) != ".toml" {
		return errors.New("Setup requires a TOML destination")
	}
	if err := audio.ValidatePlayback(); err != nil {
		return err
	}
	if audio.InputChannel < 0 {
		return errors.New("Set audio.input_channel to a nonnegative integer")
	}
	data, err := toml.Marshal(map[string]any{
		"schema_version": 1,
		"audio": map[string]any{
			"input_device": audio.InputDevice, "output_device": audio.OutputDevice,
			"input_channel": audio.InputChannel, "sample_rate_hz": DefaultSampleRateHz,
			"block_frames": DefaultBlockFrames,
		},
	})
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := writeSetupTemp(dir, data)
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	// A system config may have appeared while the user reviewed the choices.
	// Keep Link as the final atomic guard against competing user files.
	user, err := UserPath()
	if err != nil {
		return err
	}
	if path == user {
		if found, err := DefaultPath(); err == nil {
			return fmt.Errorf("Configuration already exists at %q: %w", found, os.ErrExist)
		} else if !errors.Is(err, ErrNoConfig) {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Link(temp, path)
}

func writeSetupTemp(dir string, data []byte) (string, error) {
	f, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

var ErrNoConfig = errors.New("No configuration found. Run fretty config init")

// DefaultPath selects the first existing file. Invalid settings must surface
// to the user instead of silently selecting another device configuration.
func DefaultPath() (string, error) {
	path, err := UserPath()
	if err != nil {
		return "", err
	}
	dirs := os.Getenv("XDG_CONFIG_DIRS")
	if dirs == "" {
		dirs = "/etc/xdg"
	}
	candidates := []string{path}
	for _, dir := range filepath.SplitList(dirs) {
		if filepath.IsAbs(dir) {
			candidates = append(candidates, filepath.Join(dir, "fretty", "config.toml"))
		}
	}
	for _, candidate := range candidates {
		// A dangling user symlink must not silently select system devices.
		if _, err := os.Lstat(candidate); !errors.Is(err, os.ErrNotExist) {
			return candidate, err
		}
	}
	return "", fmt.Errorf("%s: %w", path, ErrNoConfig)
}
