// Package firewall reports what the host firewall believes. Status only reads; the one
// writer is DockerUser, used by the guardian's "Close door".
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
	osRelease    = "/etc/os-release"
	ufwConf      = "/etc/ufw/ufw.conf"
	nftablesConf = "/etc/nftables.conf" // the saved config, not the live ruleset
)

// What happened when kage tried to read the live rules.
const (
	RulesRead     = "read"
	RulesNeedRoot = "needs_root" // listing rules needs CAP_NET_ADMIN
	RulesFailed   = "failed"     // e.g. no DOCKER-USER chain (Docker's nftables backend)
)

// Host finds out which firewall this machine runs without root: UFW's own config file,
// `iptables --version` (nf_tables or legacy), the saved nftables config and Docker's
// FirewallBackend. With CAP_NET_ADMIN it also lists the live rules, read-only.
type Host struct {
	ReadFile      func(string) ([]byte, error)
	Run           Runner                       // nil: no command is run
	NetAdmin      func() bool                  // nil: no CAP_NET_ADMIN
	DockerBackend func(context.Context) string // "iptables", "nftables" or "" (Docker < 28.1)
}

// Status says which firewall runs and which published ports get past an active UFW.
// Docker publishes ports in its own chain, ahead of the rules UFW manages, so every
// port bound to a non-loopback address is reachable even when UFW denies incoming traffic.
func (h Host) Status(ctx context.Context, published []model.Port) (model.FirewallStatus, error) {
	st := model.FirewallStatus{Backend: "none", Rules: RulesNeedRoot}
	if release, _ := h.ReadFile(osRelease); !debianLike(string(release)) {
		st.Unsupported = "kage v1 understands UFW on Debian and Ubuntu only"
	}
	if h.DockerBackend != nil {
		st.DockerBackend = h.DockerBackend(ctx)
	}
	if h.Run != nil {
		if out, err := h.Run(ctx, nil, "iptables", "--version"); err == nil {
			switch v := string(out); {
			case strings.Contains(v, "(nf_tables)"):
				st.IPTables = "nf_tables"
			case strings.Contains(v, "(legacy)"):
				st.IPTables = "legacy"
			}
		}
	}

	conf, err := h.ReadFile(ufwConf)
	switch {
	case err == nil:
		st.Backend = "ufw"
		st.UFWActive = value(string(conf), "ENABLED") == "yes"
	case !errors.Is(err, fs.ErrNotExist):
		return st, fmt.Errorf("read %s: %w", ufwConf, err)
	case st.DockerBackend == "nftables":
		st.Backend = "nftables"
	case st.IPTables == "legacy":
		st.Backend = "iptables-legacy"
	case st.IPTables == "nf_tables":
		st.Backend = "iptables-nft"
	default:
		if _, err := h.ReadFile(nftablesConf); err == nil {
			st.Backend = "nftables"
		}
	}
	if st.UFWActive {
		for _, p := range published {
			if p.Exposure != model.ExposureLoopback {
				st.Bypassed = append(st.Bypassed, p)
			}
		}
	}

	if h.Run != nil && h.NetAdmin != nil && h.NetAdmin() {
		name, args := "iptables", []string{"-w", "-S", "DOCKER-USER"}
		if st.DockerBackend == "nftables" || st.IPTables == "" && st.Backend == "nftables" {
			name, args = "nft", []string{"list", "ruleset"} // no DOCKER-USER chain on Docker's nftables backend
		}
		st.Rules = RulesFailed
		if out, err := h.Run(ctx, nil, name, args...); err == nil {
			st.Rules = RulesRead
			if name == "iptables" {
				n := ownRules(string(out[:min(len(out), MaxRuleBytes)]))
				st.DockerUserRules = &n
			}
		}
	}
	return st, nil
}

// ownRules counts the rules in `iptables -S DOCKER-USER` output that Docker did not write:
// everything but the chain itself and Docker's final "-j RETURN".
func ownRules(listing string) int {
	n := 0
	for _, l := range strings.Split(listing, "\n") {
		if strings.HasPrefix(l, "-A DOCKER-USER ") && l != "-A DOCKER-USER -j RETURN" {
			n++
		}
	}
	return n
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
