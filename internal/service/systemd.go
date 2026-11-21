// Package service installs and removes the Kage guard as a systemd system service.
// It runs as the user who paired Telegram, never as root (ADR 0002).
package service

import (
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	Name     = "kage-guard.service"
	UnitPath = "/etc/systemd/system/" + Name
)

// Unit renders the hardened unit for one user. The guard needs the Docker socket (through
// the docker group), outgoing HTTPS to Telegram, and write access to its own config and
// state directories; everything else is read-only or off.
func Unit(user, home, exe string) (string, error) {
	for name, v := range map[string]string{"user": user, "home": home, "exe": exe} {
		if v == "" || strings.ContainsAny(v, "\n\r\t\"%$;`\\ ") {
			return "", fmt.Errorf("refusing an unsafe %s for the unit: %q", name, v)
		}
	}
	if !filepath.IsAbs(home) || !filepath.IsAbs(exe) {
		return "", errors.New("home and executable must be absolute paths")
	}
	cfg := filepath.Join(home, ".config", "kage")
	state := filepath.Join(home, ".local", "state", "kage")
	return `# Installed by kagectl guard on. Remove with: sudo kagectl guard off
[Unit]
Description=Kage guard: Docker port alerts on Telegram
Documentation=https://github.com/kagebit/kage
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
User=` + user + `
SupplementaryGroups=docker
Environment=KAGE_SERVICE=1
ExecStart=` + exe + ` guard run
Restart=on-failure
RestartSec=10

# Hardening. The docker group is equivalent to root (THREAT_MODEL T-E1): the unit limits
# what the process itself can do, not what the Docker socket allows.
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=read-only
ReadWritePaths=` + cfg + ` ` + state + ` -/run/xtables.lock
CapabilityBoundingSet=CAP_NET_ADMIN
# v0.3: "Close door" writes rules in DOCKER-USER, which needs CAP_NET_ADMIN and the
# xtables lock. Nothing else is granted.
AmbientCapabilities=CAP_NET_ADMIN
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectKernelLogs=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
SystemCallFilter=@system-service
ProtectProc=invisible
ProcSubset=pid
UMask=0077

[Install]
WantedBy=multi-user.target
`, nil
}

// Systemd runs systemctl and writes the unit. Every system call is injectable for tests.
type Systemd struct {
	// Owner reports a path's owner uid and mode without following symlinks.
	Owner     func(path string) (uid int, mode fs.FileMode, err error)
	Run       func(name string, args ...string) ([]byte, error)
	WriteFile func(path string, data []byte) error
	Remove    func(path string) error
	MkdirAll  func(path string) error
	Euid      int
}

// Exec runs a command directly, without a shell.
func Exec(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

func (s Systemd) systemctl(args ...string) error {
	out, err := s.Run("systemctl", args...)
	if err != nil {
		return fmt.Errorf("systemctl %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

var ErrNeedRoot = errors.New("this writes " + UnitPath + ": run it with sudo")

// rootOwned refuses a binary (or a directory above it) that anyone but root can change:
// the service runs it with the docker group, which is root in practice.
func (s Systemd) rootOwned(exe string) error {
	for p := exe; ; p = filepath.Dir(p) {
		uid, mode, err := s.Owner(p)
		if err != nil {
			return err
		}
		if uid != 0 || mode&0o022 != 0 {
			return fmt.Errorf("%s can be changed by a user other than root, and the guard would run it with access to Docker.\n"+
				"Install kagectl root-owned first, for example:\n  sudo install -o root -g root -m 0755 %s /usr/local/bin/kagectl\n"+
				"then run: sudo /usr/local/bin/kagectl guard on", p, exe)
		}
		if p == "/" {
			return nil
		}
	}
}

// On installs and starts the service for user. The state directory is created first,
// because ProtectSystem=strict needs every ReadWritePaths entry to exist.
func (s Systemd) On(user, home, exe string) error {
	if s.Euid != 0 {
		return ErrNeedRoot
	}
	if user == "" || user == "root" {
		return errors.New("run it with sudo from your own account: the guard runs as you, never as root")
	}
	if err := s.rootOwned(exe); err != nil {
		return err
	}
	unit, err := Unit(user, home, exe)
	if err != nil {
		return err
	}
	// The directories are created by the user, not by root: root following a symlink the
	// user planted (~/.config -> /etc) must never mkdir or chown anything.
	for _, d := range []string{filepath.Join(home, ".config", "kage"), filepath.Join(home, ".local", "state", "kage")} {
		if out, err := s.Run("runuser", "-u", user, "--", "mkdir", "-p", "-m", "700", d); err != nil {
			return fmt.Errorf("mkdir %s as %s: %v: %s", d, user, err, strings.TrimSpace(string(out)))
		}
	}
	if err := s.WriteFile(UnitPath, []byte(unit)); err != nil {
		return err
	}
	if err := s.systemctl("daemon-reload"); err != nil {
		return err
	}
	return s.systemctl("enable", "--now", Name)
}

// Off stops the service and removes the unit. Config, secrets and the log stay.
func (s Systemd) Off() error {
	if s.Euid != 0 {
		return ErrNeedRoot
	}
	_ = s.systemctl("disable", "--now", Name) // already stopped or never installed: carry on
	if err := s.Remove(UnitPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.systemctl("daemon-reload")
}

// Status reports systemd's view: active, inactive, failed, or not installed.
func (s Systemd) Status() string {
	out, _ := s.Run("systemctl", "is-active", Name)
	st := strings.TrimSpace(string(out))
	if st == "" {
		return "unknown"
	}
	return st
}
