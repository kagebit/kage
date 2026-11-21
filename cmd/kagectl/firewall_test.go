package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/scan"
)

// nftDocker is a Docker that also reports its firewall backend (Docker >= 28.1).
type nftDocker struct{ fakeDocker }

func (nftDocker) FirewallBackend(context.Context) string { return "nftables" }

// runFirewall runs kage on a Debian host without UFW, where only read-only commands answer.
func runFirewall(t *testing.T, docker scan.Docker, netAdmin bool, args ...string) (string, []string) {
	t.Helper()
	var out bytes.Buffer
	var calls []string
	d := deps{
		out: &out, version: "t", getenv: func(string) string { return "" },
		readFile: func(path string) ([]byte, error) {
			if path == "/etc/os-release" {
				return []byte("ID=debian\n"), nil
			}
			return nil, fs.ErrNotExist
		},
		docker: func() (scan.Docker, func(), error) { return docker, func() {}, nil },
		runFW: func(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
			cmd := name + " " + strings.Join(args, " ")
			calls = append(calls, cmd)
			switch cmd {
			case "iptables --version":
				return []byte("iptables v1.8.11 (nf_tables)\n"), nil
			case "iptables -w -S DOCKER-USER":
				return []byte("-N DOCKER-USER\n-A DOCKER-USER -j RETURN\n"), nil
			case "nft list ruleset":
				return []byte("table ip nat {\n}\n"), nil
			}
			return nil, errors.New("unexpected " + cmd)
		},
		netAdmin: func() bool { return netAdmin },
	}
	cmd := newRoot(d)
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	return out.String(), calls
}

var open = fakeDocker{services: []model.Service{{Name: "web", Source: model.SourceRuntime, Image: "nginx:1.27",
	Ports: []model.Port{{HostPort: 8080, ContainerPort: 80, Proto: "tcp", Exposure: model.ExposureAll}}}}}

func TestScanNamesTheBackendAndSaysRulesNeedRoot(t *testing.T) {
	out, calls := runFirewall(t, open, false, "scan", "--no-color")
	for _, want := range []string{"iptables (nf_tables)", "sudo kagectl scan", "FORWARD, not INPUT"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if len(calls) != 1 {
		t.Fatalf("without root only the version is read: %v", calls)
	}
}

func TestScanAsRootReadsDockerUser(t *testing.T) {
	out, calls := runFirewall(t, open, true, "scan", "--no-color")
	if !strings.Contains(out, "DOCKER-USER has 0 rule(s) of your own") || calls[len(calls)-1] != "iptables -w -S DOCKER-USER" {
		t.Fatalf("calls %v\n%s", calls, out)
	}
}

func TestScanReadsNftablesWhenDockerUsesIt(t *testing.T) {
	out, calls := runFirewall(t, nftDocker{open}, true, "scan", "--json")
	if !strings.Contains(out, `"docker_backend": "nftables"`) || calls[len(calls)-1] != "nft list ruleset" {
		t.Fatalf("calls %v\n%s", calls, out)
	}
}

func TestDoctorShowsTheFirewallAndTheBypass(t *testing.T) {
	out, _ := runFirewall(t, open, false, "doctor", "--no-color", "--lang", "es")
	for _, want := range []string{"iptables (nf_tables)", "sudo kagectl scan", "FORWARD, no por INPUT", "DOCKER-USER"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "FAIL") {
		t.Errorf("no rules without root is not a failure:\n%s", out)
	}
}
