package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/kagebit/kage/internal/model"
)

// Secrets live apart from config.toml, in a 0600 file next to it. Nothing in kage ever
// prints, logs or returns them in an error message.
type Secrets struct {
	TelegramToken string `toml:"telegram_token"`
	ButtonKey     string `toml:"button_key"` // hex, 32 bytes: signs Telegram buttons
}

// SecretsPath is ~/.config/kage/secrets (XDG).
func SecretsPath(getenv func(string) string) string {
	p := Path(getenv)
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "secrets")
}

// StateDir is ~/.local/state/kage (XDG): action log, pending buttons, snoozes.
func StateDir(getenv func(string) string) string {
	base := getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home := getenv("HOME")
		if !filepath.IsAbs(home) {
			return ""
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "kage")
}

// LoadSecrets reads the secrets file; KAGE_TELEGRAM_TOKEN overrides the token. A file
// that other users can read is refused rather than used.
func LoadSecrets(path string, getenv func(string) string) (Secrets, error) {
	var s Secrets
	if path != "" {
		info, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return s, err
		case info.Mode().Perm()&0o077 != 0:
			return s, fmt.Errorf("%s can be read by other users; run: chmod 600 %s", path, path)
		default:
			if _, err := toml.DecodeFile(path, &s); err != nil {
				return Secrets{}, fmt.Errorf("%s: the file is not valid TOML", path) // no detail: it could quote the token
			}
		}
	}
	if tok := getenv("KAGE_TELEGRAM_TOKEN"); tok != "" {
		s.TelegramToken = tok
	}
	return s, nil
}

// SaveSecrets writes the file with mode 0600 in a 0700 directory.
func SaveSecrets(path string, s Secrets) error {
	var b strings.Builder
	if err := toml.NewEncoder(&b).Encode(s); err != nil {
		return err
	}
	return writePrivate(path, []byte(b.String()))
}

// AppendAllow adds one [[allow]] entry at the end of config.toml, leaving the rest of
// the file, comments included, as it was.
func AppendAllow(path string, a model.AllowEntry) error {
	if err := validAllow(a); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("\n[[allow]]\n")
	fmt.Fprintf(&b, "rule = %s\ncompose = %s\nservice = %s\n", strconv.Quote(a.RuleID), strconv.Quote(a.Compose), strconv.Quote(a.Service))
	if a.Port != 0 {
		fmt.Fprintf(&b, "port = %d\n", a.Port)
	}
	if a.Note != "" {
		fmt.Fprintf(&b, "note = %s\n", strconv.Quote(a.Note))
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return writePrivate(path, append(old, b.String()...))
}

var chatLine = regexp.MustCompile(`(?m)^chat_id\s*=.*$`)

// SetChatID records the paired chat in the [telegram] table of config.toml.
func SetChatID(path string, chat int64) error {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	line := "chat_id = " + strconv.FormatInt(chat, 10)
	var out string
	switch {
	case chatLine.Match(old):
		out = chatLine.ReplaceAllString(string(old), line)
	case strings.Contains(string(old), "[telegram]"):
		out = strings.Replace(string(old), "[telegram]", "[telegram]\n"+line, 1)
	default:
		out = string(old) + "\n[telegram]\n" + line + "\n"
	}
	return writePrivate(path, []byte(out))
}

// writePrivate replaces a file atomically, readable only by its owner.
func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
