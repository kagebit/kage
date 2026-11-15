// Package firewall reports what the host firewall believes. In v0.1 it only reads.
package firewall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/kagebit/kage/internal/model"
)

const (
	osRelease = "/etc/os-release"
	ufwConf   = "/etc/ufw/ufw.conf"
)

// UFW reads UFW's own configuration file. It runs no command and needs no root:
// `ufw status` would need both.
type UFW struct {
	ReadFile func(string) ([]byte, error)
}

// Status says whether UFW is enabled and which published ports get past it.
// Docker publishes ports in its own chain, ahead of the rules UFW manages, so every
// port bound to a non-loopback address is reachable even when UFW denies incoming traffic.
func (u UFW) Status(_ context.Context, published []model.Port) (model.FirewallStatus, error) {
	st := model.FirewallStatus{Backend: "none"}
	if release, _ := u.ReadFile(osRelease); !debianLike(string(release)) {
		st.Unsupported = "kage v1 understands UFW on Debian and Ubuntu only"
	}
	conf, err := u.ReadFile(ufwConf)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("read %s: %w", ufwConf, err)
	}
	st.Backend = "ufw"
	st.UFWActive = value(string(conf), "ENABLED") == "yes"
	if st.UFWActive {
		for _, p := range published {
			if p.Exposure != model.ExposureLoopback {
				st.Bypassed = append(st.Bypassed, p)
			}
		}
	}
	return st, nil
}

// value reads KEY=value from a shell-style file, ignoring quotes and comments.
func value(file, key string) string {
	for _, line := range strings.Split(file, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == key {
			return strings.ToLower(strings.Trim(v, `"' `))
		}
	}
	return ""
}

func debianLike(release string) bool {
	ids := value(release, "ID") + " " + value(release, "ID_LIKE")
	return strings.Contains(ids, "debian") || strings.Contains(ids, "ubuntu")
}
