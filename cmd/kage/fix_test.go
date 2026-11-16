package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/scan"
)

func runIn(t *testing.T, home, input string, args ...string) (string, error) {
	t.Helper()
	out := &syncBuffer{}
	d := deps{
		out: out, in: strings.NewReader(input), version: "test",
		getenv: func(k string) string {
			if k == "HOME" {
				return home
			}
			return ""
		},
		readFile: os.ReadFile,
		docker:   func() (scan.Docker, func(), error) { return nil, nil, errors.New("no docker") },
	}
	cmd := newRoot(d)
	cmd.SetArgs(args)
	cmd.SetOut(out)
	cmd.SetErr(out)
	err := cmd.Execute()
	return out.String(), err
}

func copyExample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(example(name))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFixAsksThenWritesAndUndoRestores(t *testing.T) {
	home := t.TempDir()
	path := copyExample(t, "homelab.yml")
	before, _ := os.ReadFile(path)

	out, err := runIn(t, home, "n\n", "fix", "-f", path)
	if err != nil || !strings.Contains(out, "+") || !strings.Contains(out, "Nothing written") {
		t.Fatalf("%v\n%s", err, out)
	}
	if now, _ := os.ReadFile(path); string(now) != string(before) {
		t.Fatal("a no must not write")
	}

	out, err = runIn(t, home, "y\n", "fix", "-f", path)
	if err != nil || !strings.Contains(out, "Written. Backup:") || !strings.Contains(out, "docker compose -f") {
		t.Fatalf("%v\n%s", err, out)
	}
	after, _ := os.ReadFile(path)
	if !strings.Contains(string(after), "127.0.0.1:3306:3306") {
		t.Fatalf("not fixed:\n%s", after)
	}
	// the fixed file no longer has open doors
	if out, _ := runIn(t, home, "", "fix", "-f", path); !strings.Contains(out, "Nothing to bind") {
		t.Fatalf("second fix: %s", out)
	}

	out, err = runIn(t, home, "", "undo")
	if err != nil || !strings.Contains(out, "Restored") {
		t.Fatalf("%v\n%s", err, out)
	}
	if now, _ := os.ReadFile(path); string(now) != string(before) {
		t.Fatal("undo did not restore the original")
	}
	if out, _ := runIn(t, home, "", "undo"); !strings.Contains(out, "Nothing to undo") {
		t.Fatal(out)
	}
}

func TestFixNeedsAFileAndLeavesACleanOneAlone(t *testing.T) {
	if _, err := runIn(t, t.TempDir(), "", "fix"); err == nil {
		t.Fatal("expected an error without -f")
	}
	out, err := runIn(t, t.TempDir(), "", "fix", "-y", "-f", copyExample(t, "hardened.yml"))
	if err != nil || !strings.Contains(out, "Nothing to bind") {
		t.Fatalf("%v\n%s", err, out)
	}
}
