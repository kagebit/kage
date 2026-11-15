package ui

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

func report(t *testing.T) (model.Report, *rules.Set) {
	t.Helper()
	set, err := rules.Default()
	if err != nil {
		t.Fatal(err)
	}
	services := []model.Service{
		{Name: "db", Source: model.SourceCompose, Image: "mariadb:11.4", MemoryLimit: 1, HasHealthcheck: true, RestartPolicy: "always",
			Ports: []model.Port{{HostPort: 3306, ContainerPort: 3306, Proto: "tcp", Exposure: model.ExposureAll}},
			Env:   []model.EnvVar{{Key: "MARIADB_ROOT_PASSWORD", HasValue: true}}},
		{Name: "cache", Source: model.SourceCompose, Image: "redis:7.4", MemoryLimit: 1, HasHealthcheck: true, RestartPolicy: "always",
			Ports: []model.Port{{HostPort: 6379, ContainerPort: 6379, Proto: "tcp", Exposure: model.ExposureAll}}},
	}
	findings := set.Evaluate(services)
	score, grade := set.Score(findings)
	return model.Report{Host: "homelab", At: time.Unix(0, 0).UTC(), Services: services, Findings: findings, Score: score, Grade: grade}, set
}

func TestJSONOutput(t *testing.T) {
	r, set := report(t)
	var buf bytes.Buffer
	if err := Render(&buf, r, set, Options{JSON: true, Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Host     string `json:"host"`
		Score    int    `json:"score"`
		Grade    string `json:"grade"`
		Services int    `json:"services"`
		Findings []struct {
			Rule, Severity, Service, Title, Why, Fix string
			Port                                     *model.Port
		} `json:"findings"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, buf.String())
	}
	if got.Host != "homelab" || got.Grade != "F" || got.Score != 38 || got.Services != 2 || len(got.Findings) != 3 {
		t.Fatalf("summary wrong: %+v", got)
	}
	first := got.Findings[0]
	if first.Rule != "R1" || first.Severity != "critical" || first.Service != "cache" || first.Port == nil || first.Port.HostPort != 6379 {
		t.Fatalf("first finding wrong: %+v", first)
	}
	if !strings.Contains(first.Fix, "127.0.0.1:6379:6379") || first.Title == "" || first.Why == "" {
		t.Fatalf("texts not filled: %+v", first)
	}
	if strings.Contains(buf.String(), "\x1b") {
		t.Fatal("JSON must not contain escape codes")
	}
}

func TestPrettyOutputWithoutColor(t *testing.T) {
	r, set := report(t)
	var buf bytes.Buffer
	if err := Render(&buf, r, set, Options{NoColor: true, Lang: "es"}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "\x1b") {
		t.Fatalf("--no-color output contains escape codes:\n%q", out)
	}
	for _, want := range []string{
		"homelab", "F", "38/100",
		"R1", "Puerto de base de datos abierto en todas las interfaces",
		"cache :6379", "db :3306", // one rule, both services on one line
		"R6", "MARIADB_ROOT_PASSWORD",
		"127.0.0.1:6379:6379",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "Puerto de base de datos abierto"); n != 1 {
		t.Errorf("a rule with several findings should print its title once, got %d", n)
	}
}

func TestPrettyOutputForACleanReport(t *testing.T) {
	_, set := report(t)
	var buf bytes.Buffer
	clean := model.Report{Host: "h", Score: 100, Grade: "A", Services: make([]model.Service, 3)}
	if err := Render(&buf, clean, set, Options{NoColor: true, Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); !strings.Contains(out, "100/100") || !strings.Contains(out, "Every door is closed") {
		t.Fatalf("clean report wrong:\n%s", out)
	}
}

func TestPrettyOutputShowsFirewallAndAllowed(t *testing.T) {
	r, set := report(t)
	r.Findings[0].Allowed = true
	r.Firewall = &model.FirewallStatus{Backend: "ufw", UFWActive: true, Bypassed: []model.Port{{HostPort: 3306, ContainerPort: 3306}}}
	var buf bytes.Buffer
	if err := Render(&buf, r, set, Options{NoColor: true, Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "UFW is active") || !strings.Contains(out, "3306") || !strings.Contains(out, "1 marked as intended") {
		t.Fatalf("firewall or allowed line missing:\n%s", out)
	}
}

func TestSecretValuesNeverReachTheOutput(t *testing.T) {
	// The model cannot carry a value; this guards against someone adding one later.
	r, set := report(t)
	for _, o := range []Options{{JSON: true, Lang: "en"}, {NoColor: true, Lang: "en"}} {
		var buf bytes.Buffer
		if err := Render(&buf, r, set, o); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), "HasValue") || strings.Contains(strings.ToLower(buf.String()), "\"env\"") {
			t.Fatalf("environment leaked into output: %s", buf.String())
		}
	}
}
