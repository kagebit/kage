package service

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestUnitIsHardenedAndRunsAsTheUser(t *testing.T) {
	u, err := Unit("alice", "/home/alice", "/home/alice/.local/bin/kagectl")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"User=alice", "SupplementaryGroups=docker", "ExecStart=/home/alice/.local/bin/kagectl guard run",
		"NoNewPrivileges=yes", "ProtectSystem=strict", "CapabilityBoundingSet=CAP_NET_ADMIN",
		"ReadWritePaths=/home/alice/.config/kage /home/alice/.local/state/kage -/run/xtables.lock", "ProtectHome=read-only",
		"AmbientCapabilities=CAP_NET_ADMIN",
		"RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK", "Environment=KAGE_SERVICE=1", "UMask=0077",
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
		{"alice\nUser=root", "/home/alice", "/usr/bin/kagectl"},
		{"alice", "/home/alice", "/usr/bin/kagectl\nExecStartPre=/bin/sh"},
		{"alice", "relative", "/usr/bin/kagectl"},
		{"alice", "/home/alice", "/usr/bin/ka ge"},
		{"", "/home/alice", "/usr/bin/kagectl"},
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
		Owner: func(p string) (int, fs.FileMode, error) {
			if strings.HasPrefix(p, "/home/") {
				return 1000, 0o755, nil
			}
			return 0, 0o755, nil
		},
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
	if err := r.sd(0).On("alice", "/home/alice", "/usr/local/bin/kagectl"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.written[UnitPath], "User=alice") {
		t.Fatal("unit not written")
	}
	want := []string{"runuser -u alice -- mkdir -p -m 700 /home/alice/.config/kage", "runuser -u alice -- mkdir -p -m 700 /home/alice/.local/state/kage",
		"systemctl daemon-reload", "systemctl enable --now " + Name}
	for _, r := range r.runs {
		if strings.HasPrefix(r, "chown") {
			t.Fatal("root must not chown paths under the user's home")
		}
	}
	if strings.Join(r.runs, "|") != strings.Join(want, "|") {
		t.Fatalf("runs %v", r.runs)
	}
}

func TestOnNeedsRootAndARealUser(t *testing.T) {
	r := &recorder{}
	if err := r.sd(1000).On("alice", "/home/alice", "/usr/bin/kagectl"); !errors.Is(err, ErrNeedRoot) {
		t.Fatalf("got %v", err)
	}
	if err := r.sd(0).On("root", "/root", "/usr/bin/kagectl"); err == nil {
		t.Fatal("the guard must not be installed for root")
	}
	if len(r.written) != 0 {
		t.Fatal("nothing should be written")
	}
}

func TestOnReportsSystemctlFailures(t *testing.T) {
	r := &recorder{fail: "enable"}
	err := r.sd(0).On("alice", "/home/alice", "/usr/bin/kagectl")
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

func TestOnRefusesABinaryTheUserCanRewrite(t *testing.T) {
	r := &recorder{}
	err := r.sd(0).On("alice", "/home/alice", "/home/alice/go/bin/kagectl")
	if err == nil || !strings.Contains(err.Error(), "sudo install") {
		t.Fatalf("got %v", err)
	}
	if len(r.written) != 0 || len(r.runs) != 0 {
		t.Fatal("nothing should run before the binary is checked")
	}
	sd := r.sd(0)
	sd.Owner = func(string) (int, fs.FileMode, error) { return 0, 0o777, nil } // world-writable
	if err := sd.On("alice", "/home/alice", "/usr/local/bin/kagectl"); err == nil {
		t.Fatal("a world-writable binary or directory must be refused")
	}
}

func TestUnitRefusesTabsAndCarriageReturns(t *testing.T) {
	for _, bad := range []string{"no\tx", "no\rx"} {
		if _, err := Unit(bad, "/home/alice", "/usr/bin/kagectl"); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
