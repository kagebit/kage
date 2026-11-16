package service

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestUnitIsHardenedAndRunsAsTheUser(t *testing.T) {
	u, err := Unit("alice", "/home/alice", "/home/alice/.local/bin/kage")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"User=alice", "SupplementaryGroups=docker", "ExecStart=/home/alice/.local/bin/kage guard run",
		"NoNewPrivileges=yes", "ProtectSystem=strict", "CapabilityBoundingSet=CAP_NET_ADMIN",
		"ReadWritePaths=/home/alice/.config/kage /home/alice/.local/state/kage", "ProtectHome=read-only",
		"RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6", "UMask=0077",
	} {
		if !strings.Contains(u, want+"\n") {
			t.Errorf("unit misses %q", want)
		}
	}
	if strings.Contains(u, "User=root") {
		t.Fatal("the guard must not run as root")
	}
}

func TestUnitRefusesValuesThatCouldInjectDirectives(t *testing.T) {
	for _, c := range [][3]string{
		{"alice\nUser=root", "/home/alice", "/usr/bin/kage"},
		{"alice", "/home/alice", "/usr/bin/kage\nExecStartPre=/bin/sh"},
		{"alice", "relative", "/usr/bin/kage"},
		{"alice", "/home/alice", "/usr/bin/ka ge"},
		{"", "/home/alice", "/usr/bin/kage"},
	} {
		if _, err := Unit(c[0], c[1], c[2]); err == nil {
			t.Errorf("accepted %q", c)
		}
	}
}

type recorder struct {
	runs    []string
	written map[string]string
	removed []string
	dirs    []string
	fail    string
}

func (r *recorder) sd(euid int) Systemd {
	r.written = map[string]string{}
	return Systemd{
		Euid: euid,
		Run: func(name string, args ...string) ([]byte, error) {
			cmd := name + " " + strings.Join(args, " ")
			r.runs = append(r.runs, cmd)
			if r.fail != "" && strings.Contains(cmd, r.fail) {
				return []byte("boom"), errors.New("exit status 1")
			}
			if cmd == "systemctl is-active "+Name {
				return []byte("active\n"), nil
			}
			return nil, nil
		},
		WriteFile: func(p string, d []byte) error { r.written[p] = string(d); return nil },
		Remove:    func(p string) error { r.removed = append(r.removed, p); return fs.ErrNotExist },
		MkdirAll:  func(p string) error { r.dirs = append(r.dirs, p); return nil },
	}
}

func TestOnInstallsEnablesAndStarts(t *testing.T) {
	r := &recorder{}
	if err := r.sd(0).On("alice", "/home/alice", "/usr/local/bin/kage"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.written[UnitPath], "User=alice") {
		t.Fatal("unit not written")
	}
	want := []string{"chown alice: /home/alice/.config", "chown alice: /home/alice/.config/kage", "chown alice: /home/alice/.local",
		"chown alice: /home/alice/.local/state", "chown alice: /home/alice/.local/state/kage", "systemctl daemon-reload", "systemctl enable --now " + Name}
	if strings.Join(r.runs, "|") != strings.Join(want, "|") {
		t.Fatalf("runs %v", r.runs)
	}
}

func TestOnNeedsRootAndARealUser(t *testing.T) {
	r := &recorder{}
	if err := r.sd(1000).On("alice", "/home/alice", "/usr/bin/kage"); !errors.Is(err, ErrNeedRoot) {
		t.Fatalf("got %v", err)
	}
	if err := r.sd(0).On("root", "/root", "/usr/bin/kage"); err == nil {
		t.Fatal("the guard must not be installed for root")
	}
	if len(r.written) != 0 {
		t.Fatal("nothing should be written")
	}
}

func TestOnReportsSystemctlFailures(t *testing.T) {
	r := &recorder{fail: "enable"}
	err := r.sd(0).On("alice", "/home/alice", "/usr/bin/kage")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("got %v", err)
	}
}

func TestOffRemovesTheUnitEvenIfNeverInstalled(t *testing.T) {
	r := &recorder{}
	if err := r.sd(0).Off(); err != nil {
		t.Fatal(err)
	}
	if len(r.removed) != 1 || r.removed[0] != UnitPath || r.runs[len(r.runs)-1] != "systemctl daemon-reload" {
		t.Fatalf("%v %v", r.removed, r.runs)
	}
	if err := r.sd(1000).Off(); !errors.Is(err, ErrNeedRoot) {
		t.Fatal("off needs root too")
	}
}

func TestStatus(t *testing.T) {
	r := &recorder{}
	if got := r.sd(1000).Status(); got != "active" {
		t.Fatal(got)
	}
}
