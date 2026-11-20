package firewall

import "testing"

// Found on the disposable VM (2026-11-20): with iptables-legacy the guard, running as a user
// with only CAP_NET_ADMIN, cannot open /run/xtables.lock (root:root 0600), even with
// CAP_NET_RAW. Root can. iptables-nft has no such lock.
func TestDoorsSupported(t *testing.T) {
	cases := []struct {
		version string
		euid    int
		want    bool
	}{
		{"iptables v1.8.11 (nf_tables)\n", 1000, true},
		{"iptables v1.8.11 (nf_tables)\n", 0, true},
		{"iptables v1.8.11 (legacy)\n", 1000, false},
		{"iptables v1.8.11 (legacy)\n", 0, true},
		{"", 1000, false},
		{"something else", 1000, false},
	}
	for _, c := range cases {
		if got := DoorsSupported(c.version, c.euid); got != c.want {
			t.Errorf("DoorsSupported(%q, %d) = %v, want %v", c.version, c.euid, got, c.want)
		}
	}
}
