package config

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed example.toml
var example []byte

func userPath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("Set XDG_CONFIG_HOME or HOME to an absolute path")
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "fretty", "config.toml"), nil
}

// Init creates a private template without replacing an existing configuration.
func Init() (string, error) {
	path, err := userPath()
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
	return path, errors.Join(err, f.Close())
}

var ErrNoConfig = errors.New("No configuration found. Run fretty config init")

// DefaultPath selects the first existing file. Invalid settings must surface
// to the user instead of silently selecting another device configuration.
func DefaultPath() (string, error) {
	path, err := userPath()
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
