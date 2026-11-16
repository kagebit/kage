package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

// The token in these tests is a made-up value of the right shape, never a real one.
const fakeToken = "123456:TEST-not-a-real-token"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestSecretsRoundTripWithPrivateMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kage", "secrets")
	in := Secrets{TelegramToken: fakeToken, ButtonKey: strings.Repeat("ab", 32)}
	if err := SaveSecrets(path, in); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("secrets file mode: %v %v", info.Mode(), err)
	}
	out, err := LoadSecrets(path, env(nil))
	if err != nil || out != in {
		t.Fatalf("got %+v %v", out, err)
	}
}

func TestSecretsRefuseALooseFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets")
	if err := SaveSecrets(path, Secrets{TelegramToken: fakeToken}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadSecrets(path, env(nil))
	if err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("expected a permissions error, got %v", err)
	}
	if strings.Contains(err.Error(), fakeToken) {
		t.Fatal("the error leaked the token")
	}
}

func TestEnvironmentTokenWinsAndIsNeverRequiredOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	s, err := LoadSecrets(path, env(map[string]string{"KAGE_TELEGRAM_TOKEN": fakeToken}))
	if err != nil || s.TelegramToken != fakeToken {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestStatePathFollowsXDG(t *testing.T) {
	if got := StateDir(env(map[string]string{"XDG_STATE_HOME": "/x/state", "HOME": "/home/u"})); got != "/x/state/kage" {
		t.Fatal(got)
	}
	if got := StateDir(env(map[string]string{"HOME": "/home/u"})); got != "/home/u/.local/state/kage" {
		t.Fatal(got)
	}
	if got := StateDir(env(nil)); got != "" {
		t.Fatalf("no home must not fall back to the working directory: %q", got)
	}
}

func TestAppendAllowKeepsTheFileAndItsComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kage", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# my notes\nlang = \"es\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry := model.AllowEntry{RuleID: "R4", Compose: "/srv/web/compose.yml", Service: "proxy", Port: 8080, Note: "public \"web\""}
	if err := AppendAllow(path, entry); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(data), "# my notes\nlang = \"es\"\n") {
		t.Fatalf("existing content changed:\n%s", data)
	}
	c, err := Load(path)
	if err != nil || c.Lang != "es" || len(c.Allow) != 1 || c.Allow[0] != entry {
		t.Fatalf("got %+v %v\n%s", c, err, data)
	}
}

func TestAppendAllowCreatesAPrivateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kage", "config.toml")
	if err := AppendAllow(path, model.AllowEntry{RuleID: "R1", Compose: "/a/compose.yml", Service: "db"}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
}

func TestSetChatIDKeepsTheRest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("lang = \"en\"\n\n[telegram]\nchat_id = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetChatID(path, 987654321); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil || c.Telegram.ChatID != 987654321 || c.Lang != "en" {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestSetChatIDTouchesOnlyTheTelegramTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	// a chat_id in a comment and in another table must stay as they are
	data := "# [telegram] was here\nlang = \"en\"\n\n[telegram]\n# chat_id = 5\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetChatID(path, 42); err != nil {
		t.Fatal(err)
	}
	if err := SetChatID(path, 43); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if strings.Count(string(got), "chat_id = 43") != 1 || strings.Contains(string(got), "chat_id = 42") || !strings.Contains(string(got), "# chat_id = 5") || !strings.Contains(string(got), "# [telegram] was here") {
		t.Fatalf("file:\n%s", got)
	}
	if c, err := Load(path); err != nil || c.Telegram.ChatID != 43 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestEditsGoThroughASymlinkAndKeepTheMode(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles", "kage.toml")
	if err := os.MkdirAll(filepath.Dir(real), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte("lang = \"en\"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.toml")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := AppendAllow(link, model.AllowEntry{RuleID: "R1", Compose: "/a/compose.yml", Service: "db"}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced by a file")
	}
	if fi, _ := os.Stat(real); fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode changed to %o", fi.Mode().Perm())
	}
	if c, err := Load(link); err != nil || len(c.Allow) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestAllowEntriesWithControlCharactersAreRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := AppendAllow(path, model.AllowEntry{RuleID: "R1", Compose: "/srv/a\a/compose.yml", Service: "db"}); err == nil {
		t.Fatal("a control character would make config.toml invalid TOML")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("nothing should have been written")
	}
}
