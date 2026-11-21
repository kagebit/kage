package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/scan"
)

type fakeDocker struct{ services []model.Service }

func (fakeDocker) Ping(context.Context) error { return nil }
func (f fakeDocker) ListServices(context.Context) ([]model.Service, error) {
	return f.services, nil
}

func example(name string) string { return filepath.Join("..", "..", "testdata", "compose", name) }

// run executes kage with a fake environment: no Docker unless given, no config file, no UFW.
func run(t *testing.T, docker scan.Docker, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	d := deps{
		out:     &out,
		version: "test",
		getenv:  func(string) string { return "" },
		readFile: func(path string) ([]byte, error) {
			if strings.HasPrefix(path, "/etc/") {
				return nil, fs.ErrNotExist
			}
			return os.ReadFile(path)
		},
		docker: func() (scan.Docker, func(), error) {
			if docker == nil {
				return nil, nil, errors.New("cannot connect to the Docker daemon")
			}
			return docker, func() {}, nil
		},
	}
	cmd := newRoot(d)
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err := cmd.Execute()
	return out.String(), err
}

func TestScanFileJSON(t *testing.T) {
	out, err := run(t, nil, "scan", "--file", example("homelab.yml"), "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Grade    string            `json:"grade"`
		Score    int               `json:"score"`
		Findings []json.RawMessage `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if got.Grade != "F" || got.Score != 0 || len(got.Findings) != 28 {
		t.Fatalf("got %s %d with %d findings", got.Grade, got.Score, len(got.Findings))
	}
	if strings.Contains(out, "supersecreta123") {
		t.Fatal("a secret value from the compose file reached the output")
	}
}

func TestScanFilePrettySpanishNoColor(t *testing.T) {
	out, err := run(t, nil, "scan", "--file", example("hardened.yml"), "--no-color", "--lang", "es")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "\x1b") || !strings.Contains(out, "100/100") || !strings.Contains(out, "Todas las puertas están cerradas") {
		t.Fatalf("unexpected output:\n%q", out)
	}
}

func TestScanAcceptsSeveralFiles(t *testing.T) {
	out, err := run(t, nil, "scan", "--file", example("hardened.yml"), "--file", example("ai-stack.yml"), "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"services": 8`) {
		t.Fatalf("expected 8 services across both files:\n%s", out)
	}
}

func TestScanWithoutDockerPointsToFileMode(t *testing.T) {
	out, err := run(t, nil, "scan", "--no-color")
	if err == nil {
		t.Fatalf("expected an error, got:\n%s", out)
	}
	if !strings.Contains(err.Error(), "--file") {
		t.Fatalf("the error should suggest --file: %v", err)
	}
}

func TestLiveScanUsesDocker(t *testing.T) {
	docker := fakeDocker{services: []model.Service{{
		Name: "db", Source: model.SourceRuntime, Image: "postgres:16", MemoryLimit: 1, HasHealthcheck: true, RestartPolicy: "always",
		Ports: []model.Port{{HostPort: 5432, ContainerPort: 5432, Proto: "tcp", Exposure: model.ExposureAll}},
	}}}
	out, err := run(t, docker, "scan", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"rule": "R1"`) || !strings.Contains(out, `"source": "runtime"`) || !strings.Contains(out, `"firewall"`) {
		t.Fatalf("live scan output wrong:\n%s", out)
	}
}

func TestLanguageComesFromTheEnvironmentWhenNoFlag(t *testing.T) {
	var out bytes.Buffer
	d := deps{out: &out, version: "t", readFile: os.ReadFile, docker: func() (scan.Docker, func(), error) { return nil, nil, errors.New("x") },
		getenv: func(k string) string {
			if k == "LANG" {
				return "es_ES.UTF-8"
			}
			return ""
		}}
	cmd := newRoot(d)
	cmd.SetArgs([]string{"scan", "--file", example("hardened.yml"), "--no-color"})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Todas las puertas") {
		t.Fatalf("expected Spanish from LANG:\n%s", out.String())
	}
}

func TestVersion(t *testing.T) {
	out, err := run(t, nil, "version")
	if err != nil || !strings.Contains(out, "kagectl test") {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestVersionFlag(t *testing.T) {
	out, err := run(t, nil, "--version")
	if err != nil || out != "kagectl test\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestVersionString(t *testing.T) {
	for _, c := range []struct{ v, commit, date, want string }{
		{"0.4.1", "abc1234", "2026-11-21T10:00:00Z", "0.4.1 (commit abc1234, built 2026-11-21T10:00:00Z)"},
		{"dev", "", "", "dev"},
		{"0.4.1", "abc1234", "", "0.4.1 (commit abc1234)"},
	} {
		if got := versionString(c.v, c.commit, c.date); got != c.want {
			t.Errorf("versionString(%q, %q, %q) = %q, want %q", c.v, c.commit, c.date, got, c.want)
		}
	}
}

func TestRootShowsKageAndHelp(t *testing.T) {
	out, err := run(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0  0", "scan", "doctor", "version"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestDoctorReportsEachCheckAndDoesNotFailWithoutDocker(t *testing.T) {
	out, err := run(t, nil, "doctor", "--no-color")
	if err != nil {
		t.Fatalf("doctor reports problems, it does not fail: %v", err)
	}
	for _, want := range []string{"rules", "10", "docker", "firewall", "config"} {
		if !strings.Contains(strings.ToLower(out), want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "FAIL") {
		t.Errorf("a missing Docker should show as FAIL:\n%s", out)
	}
}

func TestDoctorIsHappyWithDocker(t *testing.T) {
	out, err := run(t, fakeDocker{}, "doctor", "--no-color")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "FAIL") {
		t.Errorf("nothing should fail:\n%s", out)
	}
}
