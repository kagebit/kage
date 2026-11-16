package firewall

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
)

// fakeTables models DOCKER-USER like iptables: -I, -C and -D by the exact spec. It never
// gives kage a way to list rules, so kage cannot depend on the -S output format.
type fakeTables struct {
	rules  []string
	calls  []string
	failOn string
}

func (f *fakeTables) run(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	cmd := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, cmd)
	if name != "iptables" || len(args) < 3 || args[0] != "-w" {
		return nil, errors.New("unexpected command " + cmd)
	}
	if f.failOn != "" && strings.Contains(cmd, f.failOn) {
		return []byte("iptables: boom"), errors.New("exit status 1")
	}
	op, chain := args[1], args[2]
	if chain != "DOCKER-USER" {
		return nil, errors.New("wrong chain")
	}
	switch op {
	case "-I":
		f.rules = append([]string{strings.Join(args[4:], " ")}, f.rules...)
	case "-C", "-D":
		spec := strings.Join(args[3:], " ")
		for i, r := range f.rules {
			if r == spec {
				if op == "-D" {
					f.rules = append(f.rules[:i], f.rules[i+1:]...)
				}
				return nil, nil
			}
		}
		return []byte("Bad rule (does a matching rule exist in that chain?)."), errors.New("exit status 1")
	default:
		return nil, errors.New("unexpected op " + op)
	}
	return nil, nil
}

const dockersOwn = "-j RETURN"

func door(t *testing.T) (*DockerUser, *fakeTables) {
	t.Helper()
	ft := &fakeTables{rules: []string{dockersOwn}}
	return &DockerUser{Run: ft.run, StateDir: t.TempDir()}, ft
}

var lan = []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd00::/8")}

func TestCloseDoorReturnsAllowedNetworksAndDropsTheRest(t *testing.T) {
	du, ft := door(t)
	if err := du.CloseDoor(context.Background(), "a1b2c3", 3306, "tcp", lan); err != nil {
		t.Fatal(err)
	}
	if len(ft.rules) != 4 || ft.rules[3] != dockersOwn {
		t.Fatalf("rules %v", ft.rules)
	}
	if !strings.HasPrefix(ft.rules[0], "-s 192.168.1.0/24") || !strings.HasPrefix(ft.rules[1], "-s 100.64.0.0/10") || !strings.HasSuffix(ft.rules[2], "-j DROP") {
		t.Fatalf("order: allowed networks first, then the drop: %v", ft.rules)
	}
	for _, r := range ft.rules[:3] {
		for _, want := range []string{"-p tcp", "--ctstate DNAT", "--ctorigdstport 3306", "--ctdir ORIGINAL", "--comment kage:a1b2c3"} {
			if !strings.Contains(r, want) {
				t.Fatalf("rule %q misses %q", r, want)
			}
		}
	}
	for _, c := range ft.calls {
		if !strings.HasPrefix(c, "iptables -w ") {
			t.Fatalf("every call waits for the xtables lock: %q", c)
		}
	}
}

func TestOpenDoorRemovesOnlyThatDoor(t *testing.T) {
	du, ft := door(t)
	ctx := context.Background()
	_ = du.CloseDoor(ctx, "aaaaaa", 3306, "tcp", lan)
	_ = du.CloseDoor(ctx, "bbbbbb", 6379, "tcp", nil)
	if err := du.OpenDoor(ctx, "aaaaaa"); err != nil {
		t.Fatal(err)
	}
	if len(ft.rules) != 2 || !strings.Contains(ft.rules[0], "kage:bbbbbb") || ft.rules[1] != dockersOwn {
		t.Fatalf("rules %v", ft.rules)
	}
	if err := du.OpenDoor(ctx, "aaaaaa"); err == nil {
		t.Fatal("a door opened twice has nothing left to open")
	}
}

func TestAFailureMidwayRemovesOnlyWhatWasInserted(t *testing.T) {
	du, ft := door(t)
	ft.rules = append([]string{"-s 10.9.9.9 -j DROP"}, ft.rules...) // someone else's rule
	ft.failOn = "-I DOCKER-USER 1 -s 192.168.1.0/24"
	if err := du.CloseDoor(context.Background(), "cccccc", 3306, "tcp", lan); err == nil {
		t.Fatal("expected the error")
	}
	if strings.Join(ft.rules, "|") != "-s 10.9.9.9 -j DROP|"+dockersOwn {
		t.Fatalf("left behind or removed too much: %v", ft.rules)
	}
	if _, err := os.Stat(du.path("cccccc")); err == nil {
		t.Fatal("a failed door must not be remembered")
	}
}

func TestRecoverCleansADoorACrashLeftHalfDone(t *testing.T) {
	du, ft := door(t)
	specs, _ := Specs("dddddd", 3306, "tcp", nil)
	if err := du.save("dddddd", doorFile{Specs: specs, Pending: true}); err != nil {
		t.Fatal(err)
	}
	ft.rules = append([]string{strings.Join(specs[0], " ")}, ft.rules...)
	n, err := du.Recover(context.Background())
	if err != nil || n != 1 || len(ft.rules) != 1 || ft.rules[0] != dockersOwn {
		t.Fatalf("recovered %d %v, rules %v", n, err, ft.rules)
	}
	// a finished door is not touched by Recover
	_ = du.CloseDoor(context.Background(), "eeeeee", 80, "tcp", nil)
	if n, _ := du.Recover(context.Background()); n != 0 || len(ft.rules) != 2 {
		t.Fatalf("recover touched a finished door: %d %v", n, ft.rules)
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
