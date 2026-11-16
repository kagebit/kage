// Package service installs and removes the kage guard as a systemd system service.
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
		if v == "" || strings.ContainsAny(v, "\n\"%$;`\\ ") {
			return "", fmt.Errorf("refusing an unsafe %s for the unit: %q", name, v)
		}
	}
	if !filepath.IsAbs(home) || !filepath.IsAbs(exe) {
		return "", errors.New("home and executable must be absolute paths")
	}
	cfg := filepath.Join(home, ".config", "kage")
	state := filepath.Join(home, ".local", "state", "kage")
	return `# Installed by kage guard on. Remove with: sudo kage guard off
[Unit]
Description=kage guard: Docker port alerts on Telegram
Documentation=https://github.com/kagebit/kage
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
User=` + user + `
SupplementaryGroups=docker
ExecStart=` + exe + ` guard run
Restart=on-failure
RestartSec=10

# Hardening. The docker group is equivalent to root (THREAT_MODEL T-E1): the unit limits
# what the process itself can do, not what the Docker socket allows.
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=read-only
ReadWritePaths=` + cfg + ` ` + state + `
CapabilityBoundingSet=CAP_NET_ADMIN
AmbientCapabilities=
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectKernelLogs=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
UMask=0077

[Install]
WantedBy=multi-user.target
`, nil
}

// Systemd runs systemctl and writes the unit. Every system call is injectable for tests.
type Systemd struct {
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

// On installs and starts the service for user. The state directory is created first,
// because ProtectSystem=strict needs every ReadWritePaths entry to exist.
func (s Systemd) On(user, home, exe string) error {
	if s.Euid != 0 {
		return ErrNeedRoot
	}
	if user == "" || user == "root" {
		return errors.New("run it with sudo from your own account: the guard runs as you, never as root")
	}
	unit, err := Unit(user, home, exe)
	if err != nil {
		return err
	}
	// Every level is created and handed to the user, so no root-owned ~/.local is left behind.
	for _, d := range []string{
		filepath.Join(home, ".config"), filepath.Join(home, ".config", "kage"),
		filepath.Join(home, ".local"), filepath.Join(home, ".local", "state"), filepath.Join(home, ".local", "state", "kage"),
	} {
		if err := s.MkdirAll(d); err != nil {
			return err
		}
		if _, err := s.Run("chown", user+":", d); err != nil {
			return fmt.Errorf("chown %s: %w", d, err)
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
