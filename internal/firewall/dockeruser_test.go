package firewall

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTables keeps DOCKER-USER as a list of rule specs and answers the four commands
// kage runs. failOn makes one command fail, to exercise the rollback.
type fakeTables struct {
	rules  []string
	other  []string // rules that are not kage's: they must never be touched
	calls  []string
	failOn string
}

func (f *fakeTables) run(_ context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, cmd)
	if f.failOn != "" && strings.Contains(cmd, f.failOn) {
		return []byte("iptables: boom"), errors.New("exit status 1")
	}
	switch {
	case name == "iptables-save":
		return []byte(strings.Join(append(append([]string{"*filter"}, f.all()...), "COMMIT"), "\n")), nil
	case name == "iptables-restore":
		var back []string
		for _, l := range strings.Split(string(stdin), "\n") {
			if strings.HasPrefix(l, "-A DOCKER-USER ") && !strings.Contains(l, "kage:") {
				continue // the fake keeps "other" separately
			}
			if strings.HasPrefix(l, "-A DOCKER-USER ") {
				back = append(back, strings.TrimPrefix(l, "-A DOCKER-USER "))
			}
		}
		f.rules = back
		return nil, nil
	case len(args) > 0 && args[0] == "-S":
		var out []string
		for _, r := range f.all() {
			out = append(out, "-A DOCKER-USER "+r)
		}
		return []byte("-N DOCKER-USER\n" + strings.Join(out, "\n") + "\n"), nil
	case len(args) > 2 && args[0] == "-I":
		f.rules = append([]string{strings.Join(args[3:], " ")}, f.rules...)
		return nil, nil
	case len(args) > 1 && args[0] == "-D":
		spec := strings.Join(args[2:], " ")
		for i, r := range f.rules {
			if r == spec {
				f.rules = append(f.rules[:i], f.rules[i+1:]...)
				return nil, nil
			}
		}
		return nil, errors.New("no such rule")
	}
	return nil, errors.New("unexpected command " + cmd)
}

func (f *fakeTables) all() []string { return append(append([]string{}, f.rules...), f.other...) }

func door(t *testing.T) (*DockerUser, *fakeTables) {
	t.Helper()
	ft := &fakeTables{other: []string{"-j RETURN"}}
	return &DockerUser{Run: ft.run, StateDir: t.TempDir()}, ft
}

var lan = []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("100.64.0.0/10")}

func TestCloseDoorDropsThePortExceptAllowedNetworks(t *testing.T) {
	du, ft := door(t)
	if err := du.CloseDoor(context.Background(), "a1b2c3", 3306, "tcp", lan); err != nil {
		t.Fatal(err)
	}
	if len(ft.rules) != 3 {
		t.Fatalf("rules %v", ft.rules)
	}
	// allowed networks first, then the drop; all tagged with the id
	if !strings.Contains(ft.rules[0], "-s 192.168.1.0/24") && !strings.Contains(ft.rules[0], "-s 100.64.0.0/10") || !strings.Contains(ft.rules[2], "-j DROP") {
		t.Fatalf("order %v", ft.rules)
	}
	for _, r := range ft.rules {
		for _, want := range []string{"-p tcp", "--ctorigdstport 3306", "--ctdir ORIGINAL", "--comment kage:a1b2c3"} {
			if !strings.Contains(r, want) {
				t.Fatalf("rule %q misses %q", r, want)
			}
		}
	}
	if entries, _ := os.ReadDir(du.StateDir); len(entries) != 0 {
		t.Fatalf("backup or marker left behind: %v", entries)
	}
}

func TestOpenDoorRemovesOnlyThatDoorsRules(t *testing.T) {
	du, ft := door(t)
	ctx := context.Background()
	_ = du.CloseDoor(ctx, "aaaaaa", 3306, "tcp", lan)
	_ = du.CloseDoor(ctx, "bbbbbb", 6379, "tcp", nil)
	if err := du.OpenDoor(ctx, "aaaaaa"); err != nil {
		t.Fatal(err)
	}
	if len(ft.rules) != 1 || !strings.Contains(ft.rules[0], "kage:bbbbbb") {
		t.Fatalf("rules %v", ft.rules)
	}
	if strings.Join(ft.other, "") != "-j RETURN" {
		t.Fatal("a rule that is not kage's was touched")
	}
}

func TestAFailureMidwayRestoresTheBackup(t *testing.T) {
	du, ft := door(t)
	ft.failOn = "-s 100.64.0.0/10" // the second insert fails
	err := du.CloseDoor(context.Background(), "cccccc", 3306, "tcp", lan)
	if err == nil {
		t.Fatal("expected the error")
	}
	if len(ft.rules) != 0 {
		t.Fatalf("half-applied rules left behind: %v", ft.rules)
	}
	if !strings.Contains(strings.Join(ft.calls, "|"), "iptables-restore") {
		t.Fatalf("no rollback: %v", ft.calls)
	}
}

func TestAPendingChangeFromACrashIsRolledBackOnStart(t *testing.T) {
	du, ft := door(t)
	// simulate a crash: backup and marker written, rules half-inserted
	backup := "*filter\nCOMMIT"
	if err := os.WriteFile(filepath.Join(du.StateDir, "iptables-dddddd.rules"), []byte(backup), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(du.StateDir, "pending-dddddd"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ft.rules = []string{"-p tcp -m conntrack --ctorigdstport 3306 --ctdir ORIGINAL -m comment --comment kage:dddddd -j DROP"}
	n, err := du.Recover(context.Background())
	if err != nil || n != 1 || len(ft.rules) != 0 {
		t.Fatalf("recovered %d %v, rules %v", n, err, ft.rules)
	}
}

func TestCloseDoorValidatesItsInput(t *testing.T) {
	du, ft := door(t)
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"port 0":      func() error { return du.CloseDoor(ctx, "abcdef", 0, "tcp", nil) },
		"bad proto":   func() error { return du.CloseDoor(ctx, "abcdef", 80, "icmp", nil) },
		"bad id":      func() error { return du.CloseDoor(ctx, "x; rm -rf /", 80, "tcp", nil) },
		"open bad id": func() error { return du.OpenDoor(ctx, "../etc") },
	} {
		if err := call(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(ft.calls) != 0 {
		t.Fatalf("commands ran on bad input: %v", ft.calls)
	}
}
