// Package config reads ~/.config/kage/config.toml. Secrets never live in this file.
package config

import (
	"errors"
	"fmt"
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
	if !filepath.IsAbs(base) { // XDG says to ignore a relative value
		home := getenv("HOME")
		if !filepath.IsAbs(home) {
			// No home: never fall back to the working directory, where anyone
			// could leave an allowlist that hides findings.
			return ""
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "kage", "config.toml")
}

// Load returns defaults when the file does not exist.
func Load(path string) (Config, error) {
	var c Config
	if path == "" {
		return c, nil
	}
	md, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err == nil && len(md.Undecoded()) > 0 {
		// A typo here would silently hide or show findings.
		return c, fmt.Errorf("unknown setting %q", md.Undecoded()[0].String())
	}
	return c, err
}

// Loose reports whether other users can read or write the file.
func Loose(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&0o077 != 0
}
