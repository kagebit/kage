package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

type fakeDocker struct {
	services []model.Service
	pingErr  error
}

func (f fakeDocker) Ping(context.Context) error { return f.pingErr }
func (f fakeDocker) ListServices(context.Context) ([]model.Service, error) {
	return f.services, nil
}

type fakeFirewall struct{ got []model.Port }

func (f *fakeFirewall) Status(_ context.Context, published []model.Port) (model.FirewallStatus, error) {
	f.got = published
	return model.FirewallStatus{Backend: "ufw", UFWActive: true, Bypassed: published}, nil
}

func newScanner(t *testing.T) Scanner {
	t.Helper()
	set, err := rules.Default()
	if err != nil {
		t.Fatal(err)
	}
	return Scanner{Rules: set, ReadFile: os.ReadFile, Now: func() time.Time { return time.Unix(0, 0).UTC() }, Host: "testhost"}
}

func count(fs []model.Finding, rule string) (n int) {
	for _, f := range fs {
		if f.RuleID == rule {
			n++
		}
	}
	return n
}

func TestFilesScanIsStatic(t *testing.T) {
	s := newScanner(t)
	r, err := s.Files(filepath.Join("..", "..", "testdata", "compose", "homelab.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Grade != "F" || r.Score != 0 || len(r.Findings) != 28 || len(r.Services) != 5 {
		t.Fatalf("got grade %s score %d findings %d services %d", r.Grade, r.Score, len(r.Findings), len(r.Services))
	}
	if r.Firewall != nil || r.Host != "testhost" || r.At.IsZero() {
		t.Fatalf("static report metadata wrong: %+v", r)
	}
}

func TestFilesScanFailsOnMissingFile(t *testing.T) {
	if _, err := newScanner(t).Files("does-not-exist.yml"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestAllowlistMarksFindingsAndRaisesTheScore(t *testing.T) {
	s := newScanner(t)
	path := filepath.Join(t.TempDir(), "c.yml")
	yml := "services:\n  db:\n    image: postgres:16\n    ports: ['5432:5432']\n    mem_limit: 1g\n    restart: always\n    healthcheck: {test: [CMD, true]}\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := s.Files(path)
	if err != nil {
		t.Fatal(err)
	}
	if before.Grade != "C" || count(before.Findings, "R1") != 1 {
		t.Fatalf("setup wrong: grade %s findings %+v", before.Grade, before.Findings)
	}
	for name, entry := range map[string]model.AllowEntry{
		"exact port":    {RuleID: "R1", Compose: path, Service: "db", Port: 5432},
		"any port":      {RuleID: "R1", Compose: path, Service: "db"},
		"wrong port":    {RuleID: "R1", Compose: path, Service: "db", Port: 1},
		"wrong rule":    {RuleID: "R4", Compose: path, Service: "db"},
		"wrong service": {RuleID: "R1", Compose: path, Service: "other"},
	} {
		s.Allow = []model.AllowEntry{entry}
		r, err := s.Files(path)
		if err != nil {
			t.Fatal(err)
		}
		wantAllowed := name == "exact port" || name == "any port"
		if r.Findings[0].Allowed != wantAllowed || (r.Grade == "A") != wantAllowed {
			t.Errorf("%s: allowed=%v grade=%s", name, r.Findings[0].Allowed, r.Grade)
		}
	}
}

func TestLiveScanNeedsDocker(t *testing.T) {
	s := newScanner(t)
	if _, err := s.Live(context.Background()); !errors.Is(err, ErrNoDocker) {
		t.Fatalf("nil docker: got %v", err)
	}
	s.Docker = fakeDocker{pingErr: errors.New("connection refused")}
	if _, err := s.Live(context.Background()); !errors.Is(err, ErrNoDocker) {
		t.Fatalf("ping failure: got %v", err)
	}
}

func TestLiveScanEvaluatesContainersAndAsksTheFirewall(t *testing.T) {
	s := newScanner(t)
	open := model.Port{HostPort: 3306, ContainerPort: 3306, Proto: "tcp", Exposure: model.ExposureAll}
	local := model.Port{HostIP: "127.0.0.1", HostPort: 8080, ContainerPort: 80, Proto: "tcp", Exposure: model.ExposureLoopback}
	s.Docker = fakeDocker{services: []model.Service{{
		Name: "db", Source: model.SourceRuntime, Image: "mariadb:11.4", Ports: []model.Port{open, local},
		MemoryLimit: 1 << 30, HasHealthcheck: true, RestartPolicy: "always",
	}}}
	fw := &fakeFirewall{}
	s.Firewall = fw
	r, err := s.Live(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 1 || r.Findings[0].RuleID != "R1" || r.Findings[0].Source != model.SourceRuntime {
		t.Fatalf("findings wrong: %+v", r.Findings)
	}
	if len(fw.got) != 2 || r.Firewall == nil || !r.Firewall.UFWActive {
		t.Fatalf("firewall should receive every published port: %+v / %+v", fw.got, r.Firewall)
	}
}

func TestLiveScanAddsComposeOnlyRulesFromTheContainersComposeFile(t *testing.T) {
	s := newScanner(t)
	path := filepath.Join(t.TempDir(), "docker-compose.yml")
	yml := "services:\n  db:\n    image: mariadb:latest\n    environment:\n      - MARIADB_ROOT_PASSWORD=root\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Docker = fakeDocker{services: []model.Service{
		{Name: "db", Source: model.SourceRuntime, Image: "mariadb:11.4", ComposeFile: path, MemoryLimit: 1, HasHealthcheck: true, RestartPolicy: "always"},
		{Name: "gone", Source: model.SourceRuntime, Image: "x:1", ComposeFile: filepath.Join(t.TempDir(), "missing.yml"), MemoryLimit: 1, HasHealthcheck: true, RestartPolicy: "always"},
	}}
	r, err := s.Live(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// R6 comes from the file. R7 does not: the running container is the truth for what it can see.
	if count(r.Findings, "R6") != 1 || count(r.Findings, "R7") != 0 || len(r.Findings) != 1 {
		t.Fatalf("findings wrong: %+v", r.Findings)
	}
}
