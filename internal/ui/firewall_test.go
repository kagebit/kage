package ui

import (
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

var exposed = []model.Service{{Name: "web", Ports: []model.Port{{HostPort: 80, ContainerPort: 80, Exposure: model.ExposureAll}}}}

func TestFirewallWithoutUFWNamesTheBackendAndExplainsTheBypass(t *testing.T) {
	r := model.Report{Grade: "A", Services: exposed, Firewall: &model.FirewallStatus{Backend: "iptables-nft", IPTables: "nf_tables", Rules: "needs_root"}}
	for lang, want := range map[string][]string{
		"en": {"iptables (nf_tables)", "sudo kage scan", "PREROUTING", "FORWARD, not INPUT", "DOCKER-USER", "docs.docker.com/engine/network/packet-filtering-firewalls"},
		"es": {"iptables (nf_tables)", "sudo kage scan", "PREROUTING", "FORWARD, no por INPUT", "DOCKER-USER", "docs.docker.com/engine/network/packet-filtering-firewalls"},
	} {
		out := render(t, r, Options{NoColor: true, Lang: lang})
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: missing %q in:\n%s", lang, w, out)
			}
		}
	}
}

func TestBypassIsOnlyExplainedWhenAPortIsOpen(t *testing.T) {
	local := []model.Service{{Name: "db", Ports: []model.Port{{HostIP: "127.0.0.1", HostPort: 5432, ContainerPort: 5432, Exposure: model.ExposureLoopback}}}}
	r := model.Report{Grade: "A", Services: local, Firewall: &model.FirewallStatus{Backend: "iptables-legacy", IPTables: "legacy", Rules: "needs_root"}}
	out := render(t, r, Options{NoColor: true, Lang: "en"})
	if strings.Contains(out, "PREROUTING") || !strings.Contains(out, "iptables (legacy)") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestRulesReadWithRootAreSummarised(t *testing.T) {
	du := &model.FirewallStatus{Backend: "iptables-nft", Rules: "read",
		RuleLines: []string{"-N DOCKER-USER", "-A DOCKER-USER -s 192.168.1.0/24 -j RETURN", "-A DOCKER-USER -j DROP", "-A DOCKER-USER -j RETURN"}}
	if out := render(t, model.Report{Grade: "A", Firewall: du}, Options{NoColor: true, Lang: "en"}); !strings.Contains(out, "DOCKER-USER has 2 rule(s) of your own") {
		t.Fatalf("got:\n%s", out)
	}
	nft := &model.FirewallStatus{Backend: "nftables", DockerBackend: "nftables", Rules: "read", RuleLines: []string{"table inet filter {", "}"}}
	if out := render(t, model.Report{Grade: "A", Firewall: nft}, Options{NoColor: true, Lang: "es"}); !strings.Contains(out, "2 líneas") {
		t.Fatalf("got:\n%s", out)
	}
	failed := &model.FirewallStatus{Backend: "iptables-nft", Rules: "failed"}
	if out := render(t, model.Report{Grade: "A", Firewall: failed}, Options{NoColor: true, Lang: "en"}); !strings.Contains(out, "could not list the rules") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestFirewallTextForDoctor(t *testing.T) {
	backend, rules, why := FirewallText(&model.FirewallStatus{Backend: "nftables", Rules: "needs_root"}, "en")
	if backend != "No UFW; the firewall is nftables." || !strings.Contains(rules, "root") || !strings.Contains(why, "DOCKER-USER") {
		t.Fatalf("got %q %q %q", backend, rules, why)
	}
}
