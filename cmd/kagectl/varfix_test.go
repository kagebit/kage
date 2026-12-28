package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixDoesNotCallAVariablePortClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(path, []byte("services:\n  db:\n    image: postgres:16\n    ports:\n      - \"${DB_PORT}:5432\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runIn(t, t.TempDir(), "", "fix", "-f", path)
	if err != nil || !strings.Contains(out, "kage does not rewrite") {
		t.Fatalf("%v\n%s", err, out)
	}
}
