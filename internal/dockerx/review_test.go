package dockerx

import (
	"net/netip"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/kagebit/kage/internal/model"
)

// Regression test for the v0.1 code review: `docker run -P` leaves PortBindings empty.
func TestPortsAssignedByTheDaemonAreRead(t *testing.T) {
	in := container.InspectResponse{
		ID: "abc", Name: "/db",
		HostConfig: &container.HostConfig{PublishAllPorts: true},
		NetworkSettings: &container.NetworkSettings{Ports: network.PortMap{
			network.MustParsePort("5432/tcp"): {{HostIP: netip.MustParseAddr("0.0.0.0"), HostPort: "32768"}},
		}},
	}
	got := toService(in).Ports
	want := model.Port{HostIP: "", HostPort: 32768, ContainerPort: 5432, Proto: "tcp", Exposure: model.ExposureAll}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestBindingsAreNotCountedTwice(t *testing.T) {
	p := network.MustParsePort("80/tcp")
	in := container.InspectResponse{
		ID: "abc", Name: "/web",
		HostConfig:      &container.HostConfig{PortBindings: network.PortMap{p: {{HostPort: "8080"}}}},
		NetworkSettings: &container.NetworkSettings{Ports: network.PortMap{p: {{HostIP: netip.MustParseAddr("0.0.0.0"), HostPort: "8080"}, {HostIP: netip.MustParseAddr("::"), HostPort: "8080"}}}},
	}
	if got := toService(in).Ports; len(got) != 1 {
		t.Fatalf("the IPv4 and IPv6 halves of one binding are one port: %+v", got)
	}
}
