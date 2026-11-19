package firewall

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadOutputKeepsStdoutOnlyAndCapsIt(t *testing.T) {
	out, err := ReadOutput(context.Background(), nil, "/bin/sh", "-c", "echo rules; echo noise >&2")
	if err != nil || string(out) != "rules\n" {
		t.Fatalf("stderr must not end up in the listing: %q %v", out, err)
	}
	out, err = ReadOutput(context.Background(), nil, "/bin/sh", "-c", "head -c 200000 /dev/zero")
	if err != nil || len(out) != MaxRuleBytes {
		t.Fatalf("got %d bytes, %v", len(out), err)
	}
}

func TestToolsComeFromRootOwnedSystemDirectories(t *testing.T) {
	if p, err := FindTool("sh", []string{"/nonexistent", "/bin"}); err != nil || p != "/bin/sh" {
		t.Fatalf("got %q %v", p, err)
	}
	if os.Geteuid() == 0 {
		t.Skip("as root every file in a temp dir is root-owned")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "iptables"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := FindTool("iptables", []string{dir}); err == nil || !strings.Contains(err.Error(), "iptables") {
		t.Fatalf("a binary root does not own must be refused: %v", err)
	}
	if _, err := FindTool("../sh", []string{"/bin"}); err == nil {
		t.Fatal("names with a path are refused")
	}
}

func TestTrustedRunnerRunsTheAbsolutePath(t *testing.T) {
	var got string
	run := Trusted(func(_ context.Context, _ []byte, name string, _ ...string) ([]byte, error) {
		got = name
		return nil, nil
	}, []string{"/bin"})
	if _, err := run(context.Background(), nil, "sh"); err != nil || got != "/bin/sh" {
		t.Fatalf("ran %q, %v", got, err)
	}
	if _, err := run(context.Background(), nil, "kage-no-such-tool"); err == nil {
		t.Fatal("a missing tool is an error, not a PATH lookup")
	}
}
