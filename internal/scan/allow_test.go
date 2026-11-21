package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

// v0.1 audit: an allowlist entry matched by service name, so any other container or
// project with a service of that name inherited the permission. v0.2 binds an entry to
// the compose file the service comes from.

const allowYML = "services:\n  db:\n    image: postgres:16\n    ports: ['5432:5432']\n    mem_limit: 1g\n    restart: always\n    healthcheck: {test: [CMD, true]}\n"

func writeCompose(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "compose.yml")
	if err := os.WriteFile(path, []byte(allowYML), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAllowEntryCoversOnlyItsOwnComposeFile(t *testing.T) {
	root := t.TempDir()
	mine := writeCompose(t, filepath.Join(root, "homelab"))
	other := writeCompose(t, filepath.Join(root, "someone-else"))
	s := newScanner(t)
	s.Allow = []model.AllowEntry{{RuleID: "R1", Compose: mine, Service: "db", Port: 5432}}

	r, err := s.Files(mine)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Findings[0].Allowed {
		t.Fatalf("the entry should cover its own file: %+v", r.Findings[0])
	}
	r, err = s.Files(other)
	if err != nil {
		t.Fatal(err)
	}
	if r.Findings[0].Allowed {
		t.Fatal("a service with the same name in another compose file inherited the permission")
	}
}

func TestAllowEntryMatchesARelativeScanPath(t *testing.T) {
	dir := t.TempDir()
	abs := writeCompose(t, dir)
	t.Chdir(dir)
	s := newScanner(t)
	s.Allow = []model.AllowEntry{{RuleID: "R1", Compose: abs, Service: "db"}}
	r, err := s.Files("compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Findings[0].Allowed {
		t.Fatal("kagectl scan -f compose.yml must match the absolute path in the allowlist")
	}
}

func TestLiveAllowNeedsTheSameComposeFile(t *testing.T) {
	port := model.Port{HostPort: 5432, ContainerPort: 5432, Proto: "tcp", Exposure: model.ExposureAll}
	// allowYML defines db with "5432:5432", so the labels of these containers check out.
	db := func(file string) model.Service {
		return model.Service{Name: "db", Source: model.SourceRuntime, Image: "postgres:16", Ports: []model.Port{port},
			MemoryLimit: 1 << 30, HasHealthcheck: true, RestartPolicy: "always", ComposeFile: file}
	}
	entry := model.AllowEntry{RuleID: "R1", Compose: "/srv/homelab/compose.yml", Service: "db", Port: 5432}
	for name, tc := range map[string]struct {
		svc  model.Service
		want bool
	}{
		"same project":           {db("/srv/homelab/compose.yml"), true},
		"same name, other file":  {db("/srv/other/compose.yml"), false},
		"plain container":        {db(""), false}, // started with docker run: no compose file to bind to
		"path with dot segments": {db("/srv/homelab/../homelab/compose.yml"), true},
	} {
		s := newScanner(t)
		s.ReadFile = func(p string) ([]byte, error) {
			if filepath.Clean(p) == "/srv/homelab/compose.yml" || p == "/srv/other/compose.yml" {
				return []byte(allowYML), nil // a db service publishing 5432 is not 3306: see below
			}
			return nil, os.ErrNotExist
		}
		s.Docker = fakeDocker{services: []model.Service{tc.svc}}
		s.Allow = []model.AllowEntry{entry}
		r, err := s.Live(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		got := false
		for _, f := range r.Findings {
			if f.RuleID == "R1" {
				got = f.Allowed
			}
		}
		if got != tc.want {
			t.Errorf("%s: allowed=%v, want %v", name, got, tc.want)
		}
	}
}

func TestLiveAllowNeedsTheFileToDefineThatServiceAndPort(t *testing.T) {
	entry := model.AllowEntry{RuleID: "R1", Compose: "/srv/homelab/compose.yml", Service: "db"}
	for name, svc := range map[string]model.Service{
		"service not in the file": {Name: "cache", Ports: []model.Port{{HostPort: 5432, ContainerPort: 5432, Exposure: model.ExposureAll}}},
		"port not in the file":    {Name: "db", Ports: []model.Port{{HostPort: 15432, ContainerPort: 5432, Exposure: model.ExposureAll}}},
	} {
		svc.Source, svc.Image, svc.ComposeFile, svc.ContainerID = model.SourceRuntime, "postgres:16", "/srv/homelab/compose.yml", "c1"
		VerifyCompose(&svc, func(string) ([]byte, error) { return []byte(allowYML), nil })
		if svc.ComposeFile != "" {
			t.Errorf("%s: kept a compose file that does not define it", name)
		}
		f := model.Finding{RuleID: "R1", Service: svc.Name, ComposeFile: svc.ComposeFile, Port: &svc.Ports[0]}
		if Covers(entry, f) {
			t.Errorf("%s: covered", name)
		}
	}
}

func TestAnAllowEntryPortIsTheHostPort(t *testing.T) {
	a := model.AllowEntry{RuleID: "R4", Compose: "/a/compose.yml", Service: "web", Port: 8080}
	f := model.Finding{RuleID: "R4", Service: "web", ComposeFile: "/a/compose.yml", Port: &model.Port{HostPort: 9999, ContainerPort: 8080}}
	if Covers(a, f) {
		t.Fatal("an entry for port 8080 must not cover the same service published on 9999")
	}
}
