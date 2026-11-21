// Package config reads ~/.config/kage/config.toml. Secrets never live in this file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/kagebit/kage/internal/model"
)

type Config struct {
	Lang  string             `toml:"lang"`
	Allow []model.AllowEntry `toml:"allow"`
	// Telegram holds the paired chat. The bot token is a secret and lives in the secrets file.
	Telegram struct {
		ChatID int64 `toml:"chat_id"`
	} `toml:"telegram"`
	// Network lists who may still reach a door kage closes: your LAN and your Tailscale
	// range, for example ["192.168.1.0/24", "100.64.0.0/10"]. Empty: only this machine.
	Network struct {
		Allow []string `toml:"allow"`
	} `toml:"network"`
	// Pulse is the deployment `kagectl exposure` asks, for example "https://….lambda-url.eu-south-2.on.aws".
	// No default: pulse is not deployed yet.
	Pulse struct {
		Endpoint string `toml:"endpoint"`
	} `toml:"pulse"`
}

// AllowNets parses [network] allow. A bad entry is an error, never silently dropped.
func (c Config) AllowNets() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range c.Network.Allow {
		p, err := netip.ParsePrefix(strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("[network] allow: %q is not a network like 192.168.1.0/24", s)
		}
		if p.Bits() == 0 {
			return nil, fmt.Errorf("[network] allow: %q would let everyone in", s)
		}
		out = append(out, p.Masked())
	}
	return out, nil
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
	if err != nil {
		return c, err
	}
	for i, a := range c.Allow {
		if err := validAllow(a); err != nil {
			return c, fmt.Errorf("allow entry %d: %w", i+1, err)
		}
	}
	return c, nil
}

// validAllow refuses entries that could match more than the user meant. v0.1 entries
// named only a service; they now need the compose file they belong to.
func validAllow(a model.AllowEntry) error {
	switch {
	case a.RuleID == "" || a.Service == "":
		return errors.New("needs both rule and service")
	case a.Compose == "":
		return fmt.Errorf("add compose = \"/absolute/path/to/compose.yml\" for service %q: since v0.2 a service name alone is not enough, another project could use it", a.Service)
	case !filepath.IsAbs(a.Compose):
		return fmt.Errorf("compose must be an absolute path, got %q", a.Compose)
	}
	for _, v := range []string{a.RuleID, a.Compose, a.Service, a.Note} {
		if !utf8.ValidString(v) || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return fmt.Errorf("allow entry has control characters or invalid UTF-8: %q", v)
		}
	}
	return nil
}

// Loose reports whether other users can read or write the file.
func Loose(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&0o077 != 0
}
