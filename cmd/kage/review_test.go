package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/scan"
)

// Regression test for the v0.1 code review: flag > config > $LANG, whatever their values.
func TestLanguagePrecedence(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "kage"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeConfig := func(lang string) {
		data := ""
		if lang != "" {
			data = "lang = \"" + lang + "\"\n"
		}
		if err := os.WriteFile(filepath.Join(dir, "kage", "config.toml"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct{ flag, config, env, want string }{
		{"en_US.UTF-8", "es", "en_US.UTF-8", "en"}, // the flag wins even when it equals $LANG
		{"en", "es", "en", "en"},
		{"es", "en", "en_US.UTF-8", "es"},
		{"", "es", "en_US.UTF-8", "es"},
		{"", "en", "es_ES.UTF-8", "en"},
		{"", "", "es_ES.UTF-8", "es"},
		{"", "", "", "en"},
	}
	for _, c := range cases {
		writeConfig(c.config)
		var out bytes.Buffer
		d := deps{out: &out, version: "t", readFile: os.ReadFile,
			docker: func() (scan.Docker, func(), error) { return nil, nil, errors.New("x") },
			getenv: func(k string) string {
				return map[string]string{"LANG": c.env, "XDG_CONFIG_HOME": dir}[k]
			}}
		cmd := newRoot(d)
		args := []string{"scan", "--file", example("hardened.yml"), "--no-color"}
		if c.flag != "" {
			args = append(args, "--lang", c.flag)
		}
		cmd.SetArgs(args)
		cmd.SetOut(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		got := "en"
		if strings.Contains(out.String(), "Todas las puertas") {
			got = "es"
		}
		if got != c.want {
			t.Errorf("flag=%q config=%q LANG=%q: got %s, want %s", c.flag, c.config, c.env, got, c.want)
		}
	}
}
