// Package config reads ~/.config/kage/config.toml. Secrets never live in this file.
package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"

	"github.com/kagebit/kage/internal/model"
)

type Config struct {
	Lang  string             `toml:"lang"`
	Allow []model.AllowEntry `toml:"allow"`
}

// Path follows the XDG base directory convention.
func Path(getenv func(string) string) string {
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(getenv("HOME"), ".config")
	}
	return filepath.Join(base, "kage", "config.toml")
}

// Load returns defaults when the file does not exist.
func Load(path string) (Config, error) {
	var c Config
	_, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	return c, err
}

// Loose reports whether other users can read or write the file.
func Loose(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&0o077 != 0
}
