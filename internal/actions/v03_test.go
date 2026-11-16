package actions

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type doorsSpy struct {
	closed map[string]uint16
	opened []string
}

func (d *doorsSpy) CloseDoor(_ context.Context, id string, port uint16, _ string, _ []netip.Prefix) error {
	if d.closed == nil {
		d.closed = map[string]uint16{}
	}
	d.closed[id] = port
	return nil
}

func (d *doorsSpy) OpenDoor(_ context.Context, id string) error {
	d.opened = append(d.opened, id)
	return nil
}

type composeSpy struct{ ups []string }

func (c *composeSpy) Up(_ context.Context, t ComposeTarget) error {
	c.ups = append(c.ups, t.Files[0]+" "+t.Service)
	return nil
}

func TestCloseIsLoggedAndUndoReopensThatDoor(t *testing.T) {
	ex, _, _, c := newExecutor(t)
	doors := &doorsSpy{}
	ex.Doors = doors
	p := Pending{Kind: KindClose, ContainerID: "abc", Service: "db", RuleID: "R1", Port: 3306}
	if _, err := ex.Do(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if len(doors.closed) != 1 {
		t.Fatalf("closed %v", doors.closed)
	}
	e, err := UndoLastWith(context.Background(), ex.Log, doors, "cli", c.Now)
	if err != nil || e.Kind != "close" || len(doors.opened) != 1 || doors.closed[doors.opened[0]] != 3306 {
		t.Fatalf("undo %+v %v opened %v", e, err, doors.opened)
	}
	if _, err := UndoLastWith(context.Background(), ex.Log, doors, "cli", c.Now); err != ErrNothingToUndo {
		t.Fatalf("second undo: %v", err)
	}
}

func TestUndoOfACloseNeedsTheFirewall(t *testing.T) {
	ex, _, _, c := newExecutor(t)
	ex.Doors = &doorsSpy{}
	_, _ = ex.Do(context.Background(), Pending{Kind: KindClose, ContainerID: "abc", Service: "db", Port: 3306})
	if _, err := UndoLast(ex.Log, "cli", c.Now); err == nil || !strings.Contains(err.Error(), "sudo") {
		t.Fatalf("got %v", err)
	}
}

func TestCloseWithoutAFirewallFailsAndIsLogged(t *testing.T) {
	ex, _, _, _ := newExecutor(t)
	if _, err := ex.Do(context.Background(), Pending{Kind: KindClose, Service: "db", Port: 3306}); err == nil {
		t.Fatal("expected an error")
	}
	entries, _ := ex.Log.Read()
	if len(entries) != 1 || !strings.Contains(entries[0].Result, "not enabled") {
		t.Fatalf("%+v", entries)
	}
}

func TestFixFromTelegramWritesRecreatesAndCanBeUndone(t *testing.T) {
	ex, _, _, c := newExecutor(t)
	compose := &composeSpy{}
	ex.Compose = compose
	path := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(path, []byte(composeIn), 0o600); err != nil {
		t.Fatal(err)
	}
	p := Pending{Kind: KindFixOK, ComposeFile: path, Service: "db", RuleID: "R1", Port: 3306, ChatID: 7}
	if _, err := ex.Do(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "127.0.0.1:3306:3306") || len(compose.ups) != 1 {
		t.Fatalf("ups %v\n%s", compose.ups, got)
	}
	if e, err := UndoLast(ex.Log, "cli", c.Now); err != nil || e.Kind != "fix" || e.Actor != "telegram:7" {
		t.Fatalf("%+v %v", e, err)
	}
	for name, bad := range map[string]Pending{
		"no compose":   {Kind: KindFixOK, Service: "db", Port: 3306},
		"odd service":  {Kind: KindFixOK, ComposeFile: path, Service: "-rm", Port: 3306},
		"no such port": {Kind: KindFixOK, ComposeFile: path, Service: "db", Port: 1},
	} {
		if _, err := ex.Do(context.Background(), bad); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
