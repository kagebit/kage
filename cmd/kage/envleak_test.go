package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

// Canary values in every syntax compose allows for an environment value. None may ever
// reach kage's output, in any mode or language.
const leakyCompose = `services:
  app:
    image: nginx:1.27
    ports: ["8080:80"]
    environment:
      API_TOKEN: canary-map-7f3a9c
      DB_URL: "postgres://u:canary-url-51be@db/x"
  worker:
    image: busybox:1.37.0
    ports: ["9000:9000"]
    environment:
      - SECRET_KEY=canary-list-c0ffee
      - FALLBACK=${UNSET_VAR:-canary-default-d34d}
`

var canaries = []string{"canary-map-7f3a9c", "canary-url-51be", "canary-list-c0ffee", "canary-default-d34d"}

func TestEnvironmentValuesNeverReachTheOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compose.yaml")
	if err := os.WriteFile(path, []byte(leakyCompose), 0o600); err != nil {
		t.Fatal(err)
	}
	live := fakeDocker{services: []model.Service{{
		Name: "app", Source: model.SourceRuntime, Image: "nginx:1.27", ComposeFile: path,
		Ports: []model.Port{{HostPort: 8080, ContainerPort: 80, Proto: "tcp", Exposure: model.ExposureAll}},
	}}}
	for _, args := range [][]string{
		{"scan", "--file", path, "--no-color"},
		{"scan", "--file", path, "--no-color", "--lang", "es"},
		{"scan", "--file", path, "--json"},
	} {
		out, err := run(t, nil, args...)
		if err != nil {
			t.Fatal(err)
		}
		assertNoCanary(t, args, out)
	}
	for _, args := range [][]string{{"scan", "--no-color"}, {"scan", "--json"}} {
		out, err := run(t, live, args...)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "API_TOKEN") && !strings.Contains(out, "SECRET_KEY") {
			t.Fatalf("the live scan should still name the variables from the compose file:\n%s", out)
		}
		assertNoCanary(t, args, out)
	}
}

func assertNoCanary(t *testing.T, args []string, out string) {
	t.Helper()
	for _, c := range canaries {
		if strings.Contains(out, c) {
			t.Fatalf("%v printed the value %q of an environment variable:\n%s", args, c, out)
		}
	}
}
