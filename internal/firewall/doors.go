package firewall

import "strings"

// DoorsSupported reports whether this process can close doors with the iptables whose
// `iptables --version` output is given. iptables-legacy takes /run/xtables.lock, which is
// root:root 0600: a non-root guard with CAP_NET_ADMIN (and even CAP_NET_RAW) cannot open
// it, so Close door is only offered there to root. Measured on a disposable VM, 2026-11-20.
func DoorsSupported(version string, euid int) bool {
	switch {
	case strings.Contains(version, "(nf_tables)"):
		return true
	case strings.Contains(version, "(legacy)"):
		return euid == 0
	}
	return false
}
