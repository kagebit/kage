package dockerx

import (
	"net/netip"
	"reflect"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/kagebit/kage/internal/model"
)

func inspect() container.InspectResponse {
	return container.InspectResponse{
		ID:   "0123456789abcdef",
		Name: "/homelab-db-1",
		Config: &container.Config{
			Image:       "mariadb:11.4",
			Env:         []string{"MARIADB_ROOT_PASSWORD=root"},
			Healthcheck: &container.HealthConfig{Test: []string{"CMD", "true"}},
			Labels: map[string]string{
				"com.docker.compose.service":              "db",
				"com.docker.compose.project.working_dir":  "/srv/homelab",
				"com.docker.compose.project.config_files": "/srv/homelab/docker-compose.yml,/srv/homelab/override.yml",
			},
		},
		HostConfig: &container.HostConfig{
			Privileged:    true,
			NetworkMode:   "bridge",
			RestartPolicy: container.RestartPolicy{Name: "unless-stopped"},
			Resources:     container.Resources{Memory: 512 << 20},
			PortBindings: network.PortMap{
				network.MustParsePort("3306/tcp"): {{HostPort: "3306"}},
				network.MustParsePort("80/tcp"):   {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: "8080"}},
			},
		},
		Mounts: []container.MountPoint{{Source: "/var/run/docker.sock", Destination: "/var/run/docker.sock", RW: false}},
	}
}

func TestToServiceMapsWhatTheRulesNeed(t *testing.T) {
	got := toService(inspect())
	want := model.Service{
		Name: "db", Container: "homelab-db-1", Source: model.SourceRuntime, Image: "mariadb:11.4", ContainerID: "0123456789abcdef",
		ComposeFile: "/srv/homelab/docker-compose.yml", ComposeWorkDir: "/srv/homelab",
		ComposeFiles: []string{"/srv/homelab/docker-compose.yml", "/srv/homelab/override.yml"},
		Ports: []model.Port{
			{HostIP: "127.0.0.1", HostPort: 8080, ContainerPort: 80, Proto: "tcp", Exposure: model.ExposureLoopback},
			{HostIP: "", HostPort: 3306, ContainerPort: 3306, Proto: "tcp", Exposure: model.ExposureAll},
		},
		Mounts:         []model.Mount{{Source: "/var/run/docker.sock", Target: "/var/run/docker.sock", ReadOnly: true}},
		Privileged:     true,
		NetworkMode:    "bridge",
		MemoryLimit:    512 << 20,
		HasHealthcheck: true,
		RestartPolicy:  "unless-stopped",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestToServiceNeverReadsTheEnvironment(t *testing.T) {
	if env := toService(inspect()).Env; env != nil {
		t.Fatalf("container environment must not be read, got %+v", env)
	}
}

func TestToServiceEdgeCases(t *testing.T) {
	in := container.InspectResponse{ID: "abc", Name: "/solo", Config: &container.Config{
		Image:       "redis",
		Healthcheck: &container.HealthConfig{Test: []string{"NONE"}},
	}, HostConfig: &container.HostConfig{RestartPolicy: container.RestartPolicy{Name: "no"}, NetworkMode: "host"}}
	got := toService(in)
	if got.Name != "solo" || got.HasHealthcheck || got.ComposeFile != "" || got.NetworkMode != "host" || got.RestartPolicy != "no" {
		t.Fatalf("edge cases wrong: %+v", got)
	}
	if empty := toService(container.InspectResponse{ID: "x", Name: "/y"}); empty.Name != "y" {
		t.Fatalf("nil config must not panic: %+v", empty)
	}
}
