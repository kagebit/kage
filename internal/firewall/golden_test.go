package firewall

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/close-door.golden")

// The exact iptables commands "Close door" and its undo run, through the fake tables.
// scripts/gen-terminal.sh publishes this file for the website: closing a door needs root
// and a disposable machine, so its output comes from here, not from a real run.
func TestCloseDoorGolden(t *testing.T) {
	du, ft := door(t)
	ctx := context.Background()
	if err := du.CloseDoor(ctx, "a1b2c3", 3306, "tcp", lan); err != nil {
		t.Fatal(err)
	}
	closeCalls := ft.calls
	ft.calls = nil
	if err := du.OpenDoor(ctx, "a1b2c3"); err != nil {
		t.Fatal(err)
	}
	got := "# close door: db :3306/tcp, allowed 192.168.1.0/24 and 100.64.0.0/10 (IPv6 is not changed)\n" +
		strings.Join(closeCalls, "\n") + "\n# undo: remove exactly those rules\n" + strings.Join(ft.calls, "\n") + "\n"
	path := filepath.Join("testdata", "close-door.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("close door commands changed; review and run go test ./internal/firewall -run Golden -update\ngot:\n%s", got)
	}
}
