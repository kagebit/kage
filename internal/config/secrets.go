package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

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
		f, err := os.Open(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return s, err
		default:
			defer func() { _ = f.Close() }()
			// Checked on the open file, so it cannot be swapped between the check and the read.
			info, err := f.Stat()
			if err != nil {
				return s, err
			}
			if info.Mode().Perm()&0o077 != 0 || !info.Mode().IsRegular() {
				return s, fmt.Errorf("%s can be read by other users; run: chmod 600 %s", path, path)
			}
			if !ownedByMe(info) {
				return s, fmt.Errorf("%s belongs to another user; delete it and run kagectl pair telegram again", path)
			}
			if _, err := toml.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&s); err != nil {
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
	return editConfig(path, func(old []byte) []byte { return append(old, b.String()...) })
}

// SetChatID records the paired chat in the [telegram] table of config.toml, touching
// only that table.
func SetChatID(path string, chat int64) error {
	line := "chat_id = " + strconv.FormatInt(chat, 10)
	return editConfig(path, func(old []byte) []byte {
		lines := strings.Split(string(old), "\n")
		in, done := false, false
		for i, l := range lines {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "[") {
				if in && !done { // the table had no chat_id: add it at its end
					lines = append(lines[:i], append([]string{line}, lines[i:]...)...)
					done = true
					break
				}
				in = t == "[telegram]"
				continue
			}
			if in && !done && (strings.HasPrefix(t, "chat_id ") || strings.HasPrefix(t, "chat_id=")) {
				lines[i], done = line, true
			}
		}
		if in && !done {
			lines = append(lines, line)
			done = true
		}
		out := strings.Join(lines, "\n")
		if !done {
			out = strings.TrimRight(out, "\n") + "\n\n[telegram]\n" + line + "\n"
		}
		return []byte(out)
	})
}

// editConfig rewrites config.toml atomically. It writes through a symlink to its target
// (dotfile setups), keeps the file's mode, and starts again if the file changed while it
// was being edited, so a save from the user's editor is not silently lost.
func editConfig(path string, change func(old []byte) []byte) error {
	target := path
	if t, err := filepath.EvalSymlinks(path); err == nil {
		target = t
	}
	for try := 0; try < 3; try++ {
		before, statErr := os.Stat(target)
		old, err := os.ReadFile(target)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		mode := fs.FileMode(0o600)
		if statErr == nil {
			mode = before.Mode().Perm()
		}
		if err := writeMode(target, change(old), mode, func() bool {
			now, err := os.Stat(target)
			if statErr != nil {
				return err == nil // created meanwhile
			}
			return err != nil || !now.ModTime().Equal(before.ModTime()) || now.Size() != before.Size()
		}); err != errChanged {
			return err
		}
	}
	return fmt.Errorf("%s keeps changing; try again", path)
}

var errChanged = errors.New("changed while editing")

// writePrivate replaces a file atomically, readable only by its owner.
func writePrivate(path string, data []byte) error {
	return writeMode(path, data, 0o600, func() bool { return false })
}

// writeMode replaces path atomically with mode; changed is asked just before the rename.
func writeMode(path string, data []byte, mode fs.FileMode, changed func() bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(mode); err != nil {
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
	if changed() {
		return errChanged
	}
	return os.Rename(tmp.Name(), path)
}

func ownedByMe(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return !ok || int(st.Uid) == os.Getuid()
}
