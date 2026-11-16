package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Lang != "" || len(c.Allow) != 0 {
		t.Fatalf("defaults wrong: %+v", c)
	}
}

func TestLoadReadsLanguageAndAllowlist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := "lang = \"es\"\n\n[[allow]]\nrule = \"R4\"\ncompose = \"/srv/web/compose.yml\"\nservice = \"proxy\"\nport = 8080\nnote = \"public on purpose\"\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Lang != "es" || len(c.Allow) != 1 || c.Allow[0].RuleID != "R4" || c.Allow[0].Service != "proxy" || c.Allow[0].Port != 8080 || c.Allow[0].Compose != "/srv/web/compose.yml" {
		t.Fatalf("config wrong: %+v", c)
	}
}

func TestBrokenFileIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("lang = = ="), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected an error")
	}
}

func TestPathFollowsXDG(t *testing.T) {
	env := map[string]string{"XDG_CONFIG_HOME": "/x", "HOME": "/home/u"}
	if got := Path(func(k string) string { return env[k] }); got != "/x/kage/config.toml" {
		t.Fatalf("got %s", got)
	}
	delete(env, "XDG_CONFIG_HOME")
	if got := Path(func(k string) string { return env[k] }); got != "/home/u/.config/kage/config.toml" {
		t.Fatalf("got %s", got)
	}
}

func TestLooseFlagsFilesOthersCanRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if Loose(path) {
		t.Fatal("0600 is fine")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if !Loose(path) {
		t.Fatal("0644 should be flagged")
	}
	if Loose(filepath.Join(t.TempDir(), "missing")) {
		t.Fatal("a missing file is not loose")
	}
}

// Security audit: without a home directory, never read a config from the working directory.
func TestPathIsEmptyWithoutAnAbsoluteHome(t *testing.T) {
	for _, env := range []map[string]string{{}, {"HOME": "relative"}, {"XDG_CONFIG_HOME": "relative"}} {
		if got := Path(func(k string) string { return env[k] }); got != "" {
			t.Errorf("%v: got %q, want no path", env, got)
		}
	}
	if c, err := Load(""); err != nil || c.Lang != "" || len(c.Allow) != 0 {
		t.Errorf("an empty path means defaults: %+v %v", c, err)
	}
}

// v0.1 entries named only a service, which any other project could reuse. They are
// refused with a message that says how to fix them, instead of silently matching.
func TestAllowEntriesMustNameAnAbsoluteComposeFile(t *testing.T) {
	for name, entry := range map[string]string{
		"no compose":       "rule = \"R4\"\nservice = \"proxy\"",
		"relative compose": "rule = \"R4\"\ncompose = \"compose.yml\"\nservice = \"proxy\"",
		"no service":       "rule = \"R4\"\ncompose = \"/srv/web/compose.yml\"",
		"no rule":          "compose = \"/srv/web/compose.yml\"\nservice = \"proxy\"",
	} {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte("[[allow]]\n"+entry+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestAllowNets(t *testing.T) {
	var c Config
	c.Network.Allow = []string{"192.168.1.7/24", " 100.64.0.0/10 "}
	nets, err := c.AllowNets()
	if err != nil || len(nets) != 2 || nets[0].String() != "192.168.1.0/24" {
		t.Fatalf("%v %v", nets, err)
	}
	for _, bad := range []string{"0.0.0.0/0", "::/0", "lan", "10.0.0.1"} {
		c.Network.Allow = []string{bad}
		if _, err := c.AllowNets(); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
