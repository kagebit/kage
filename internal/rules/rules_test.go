package rules

import (
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

func mustDefault(t *testing.T) *Set {
	t.Helper()
	s, err := Default()
	if err != nil {
		t.Fatalf("Default(): %v", err)
	}
	return s
}

func port(ip string, host, cont uint16, exp model.Exposure) model.Port {
	return model.Port{HostIP: ip, HostPort: host, ContainerPort: cont, Proto: "tcp", Exposure: exp}
}

// A service no rule complains about. Each case below breaks exactly one thing.
func clean() model.Service {
	return model.Service{
		Name: "app", Source: model.SourceCompose, Image: "ghcr.io/acme/app:2.3.1",
		MemoryLimit: 256 << 20, HasHealthcheck: true, RestartPolicy: "unless-stopped",
	}
}

func ids(fs []model.Finding) string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.RuleID
	}
	return strings.Join(out, ",")
}

func TestDefaultLoadsTenRules(t *testing.T) {
	s := mustDefault(t)
	if len(s.Rules) != 10 {
		t.Fatalf("got %d rules, want 10", len(s.Rules))
	}
}

func TestCleanServiceHasNoFindings(t *testing.T) {
	if got := mustDefault(t).Evaluate([]model.Service{clean()}); len(got) != 0 {
		t.Fatalf("clean service produced findings: %s", ids(got))
	}
}

func TestChecks(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*model.Service)
		want string
	}{
		{"R1 db container port on all interfaces", func(s *model.Service) { s.Ports = []model.Port{port("", 3306, 3306, model.ExposureAll)} }, "R1"},
		{"R1 matches the host port too", func(s *model.Service) { s.Ports = []model.Port{port("", 5432, 9999, model.ExposureAll)} }, "R1"},
		{"R1 not on loopback", func(s *model.Service) { s.Ports = []model.Port{port("127.0.0.1", 3306, 3306, model.ExposureLoopback)} }, ""},
		{"R1 not on a specific address", func(s *model.Service) { s.Ports = []model.Port{port("10.0.0.5", 3306, 3306, model.ExposureSpecific)} }, ""},
		{"R2 docker socket", func(s *model.Service) {
			s.Mounts = []model.Mount{{Source: "/var/run/docker.sock", Target: "/var/run/docker.sock", ReadOnly: true}}
		}, "R2"},
		{"R2 ignores other mounts", func(s *model.Service) { s.Mounts = []model.Mount{{Source: "data", Target: "/data"}} }, ""},
		{"R3 privileged", func(s *model.Service) { s.Privileged = true }, "R3"},
		{"R4 other port on all interfaces", func(s *model.Service) { s.Ports = []model.Port{port("", 8080, 80, model.ExposureAll)} }, "R4"},
		{"R4 skips web ports", func(s *model.Service) {
			s.Ports = []model.Port{port("", 80, 80, model.ExposureAll), port("", 443, 443, model.ExposureAll)}
		}, ""},
		{"R4 reports a port Docker picks", func(s *model.Service) { s.Ports = []model.Port{port("", 0, 8080, model.ExposureAll)} }, "R4"},
		{"R4 does not repeat an R1 port", func(s *model.Service) { s.Ports = []model.Port{port("", 6379, 6379, model.ExposureAll)} }, "R1"},
		{"R5 host network", func(s *model.Service) { s.NetworkMode = "host" }, "R5"},
		{"R6 plaintext secret", func(s *model.Service) { s.Env = []model.EnvVar{{Key: "MYSQL_PASSWORD", HasValue: true}} }, "R6"},
		{"R6 is case insensitive", func(s *model.Service) { s.Env = []model.EnvVar{{Key: "api_key", HasValue: true}} }, "R6"},
		{"R6 skips references", func(s *model.Service) {
			s.Env = []model.EnvVar{{Key: "DB_PASSWORD", HasValue: true, Reference: true}}
		}, ""},
		{"R6 skips empty values", func(s *model.Service) { s.Env = []model.EnvVar{{Key: "DB_PASSWORD"}} }, ""},
		{"R6 skips _FILE variables", func(s *model.Service) { s.Env = []model.EnvVar{{Key: "DB_PASSWORD_FILE", HasValue: true}} }, ""},
		{"R6 skips ordinary variables", func(s *model.Service) { s.Env = []model.EnvVar{{Key: "TZ", HasValue: true}} }, ""},
		{"R7 latest tag", func(s *model.Service) { s.Image = "nginx:latest" }, "R7"},
		{"R7 missing tag", func(s *model.Service) { s.Image = "redis" }, "R7"},
		{"R7 registry port is not a tag", func(s *model.Service) { s.Image = "localhost:5000/app" }, "R7"},
		{"R7 digest counts as pinned", func(s *model.Service) { s.Image = "nginx@sha256:abc" }, ""},
		{"R7 skips build-only services", func(s *model.Service) { s.Image = ""; s.Build = true }, ""},
		{"R8 no memory limit", func(s *model.Service) { s.MemoryLimit = 0 }, "R8"},
		{"R9 no healthcheck", func(s *model.Service) { s.HasHealthcheck = false }, "R9"},
		{"R10 no restart policy", func(s *model.Service) { s.RestartPolicy = "" }, "R10"},
		{"R10 restart no", func(s *model.Service) { s.RestartPolicy = "no" }, "R10"},
		{"R10 accepts on-failure with a count", func(s *model.Service) { s.RestartPolicy = "on-failure:3" }, ""},
	}
	set := mustDefault(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := clean()
			c.mut(&s)
			if got := ids(set.Evaluate([]model.Service{s})); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestRuntimeServicesSkipComposeOnlyRules(t *testing.T) {
	s := clean()
	s.Source = model.SourceRuntime
	s.Env = []model.EnvVar{{Key: "DB_PASSWORD", HasValue: true}}
	if got := ids(mustDefault(t).Evaluate([]model.Service{s})); got != "" {
		t.Fatalf("R6 must not run on runtime services, got %q", got)
	}
}

func TestFindingsAreSortedBySeverityThenService(t *testing.T) {
	a := clean()
	a.Name, a.HasHealthcheck = "zeta", false
	b := clean()
	b.Name, b.Privileged = "alpha", true
	got := mustDefault(t).Evaluate([]model.Service{a, b})
	if ids(got) != "R3,R9" {
		t.Fatalf("got %s, want R3,R9", ids(got))
	}
}

func TestScoreAndGrade(t *testing.T) {
	set := mustDefault(t)
	f := func(sev string, n int) []model.Finding {
		out := make([]model.Finding, n)
		for i := range out {
			out[i].Severity = sev
		}
		return out
	}
	cases := []struct {
		name      string
		findings  []model.Finding
		wantScore int
		wantGrade string
	}{
		{"nothing", nil, 100, "A"},
		{"one low keeps A", f("low", 1), 98, "A"},
		{"one high is B", f("high", 1), 88, "B"},
		{"one critical is C", f("critical", 1), 75, "C"},
		{"two critical is E", f("critical", 2), 50, "E"},
		{"three critical is F", f("critical", 3), 25, "F"},
		{"score never goes below zero", f("critical", 9), 0, "F"},
		{"D band", append(f("critical", 1), f("high", 1)...), 63, "D"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			score, grade := set.Score(c.findings)
			if score != c.wantScore || grade != c.wantGrade {
				t.Fatalf("got %d %s, want %d %s", score, grade, c.wantScore, c.wantGrade)
			}
		})
	}
}

// A big homelab repeats the same hygiene finding in every service; that must not sink the grade.
func TestHygieneScoresOncePerRuleAndDoorsEveryTime(t *testing.T) {
	set := mustDefault(t)
	f := func(rule, sev string, n int) (out []model.Finding) {
		for range n {
			out = append(out, model.Finding{RuleID: rule, Severity: sev})
		}
		return out
	}
	if score, grade := set.Score(append(f("R8", "medium", 30), f("R9", "low", 30)...)); score != 92 || grade != "A" {
		t.Fatalf("hygiene: got %d %s, want 92 A", score, grade)
	}
	if score, _ := set.Score(f("R4", "high", 3)); score != 64 {
		t.Fatalf("doors: got %d, want 64", score)
	}
}

func TestAllowedFindingsDoNotScore(t *testing.T) {
	score, grade := mustDefault(t).Score([]model.Finding{{Severity: "critical", Allowed: true}})
	if score != 100 || grade != "A" {
		t.Fatalf("got %d %s, want 100 A", score, grade)
	}
}

func TestTextFillsPlaceholdersInBothLanguages(t *testing.T) {
	set := mustDefault(t)
	vars := map[string]string{"host_port": "3306", "container_port": "3306"}
	en := set.Text("R1", "fix", "en", vars)
	if !strings.Contains(en, `"127.0.0.1:3306:3306"`) {
		t.Fatalf("en fix not filled: %s", en)
	}
	es := set.Text("R1", "title", "es", nil)
	if !strings.Contains(es, "base de datos") {
		t.Fatalf("es title wrong: %s", es)
	}
	if got := set.Text("R6", "fix", "en", map[string]string{"key": "DB_PASSWORD"}); !strings.Contains(got, "${DB_PASSWORD}") {
		t.Fatalf("R6 fix should show the reference form: %s", got)
	}
	if set.Text("R1", "title", "fr", nil) != set.Text("R1", "title", "en", nil) {
		t.Fatal("unknown language should fall back to English")
	}
}

func TestLoadRejectsBrokenRuleFiles(t *testing.T) {
	base := "schema_version: 1\nseverities: {low: 2}\nscoring: {start: 100, grades: {A: 90}}\nrules:\n"
	rule := func(extra string) string {
		return base + "  - id: R1\n    check: privileged\n    severity: low\n    applies_to: [compose]\n" +
			"    title: {en: a, es: b}\n    why: {en: a, es: b}\n    fix: {en: a, es: b}\n    autofix: none\n" + extra
	}
	if _, err := Load([]byte(rule(""))); err != nil {
		t.Fatalf("valid file rejected: %v", err)
	}
	bad := map[string]string{
		"unknown check":    strings.Replace(rule(""), "check: privileged", "check: nope", 1),
		"unknown severity": strings.Replace(rule(""), "severity: low", "severity: huge", 1),
		"missing spanish":  strings.Replace(rule(""), "why: {en: a, es: b}", "why: {en: a}", 1),
		"duplicate id":     rule("  - id: R1\n    check: privileged\n    severity: low\n    applies_to: [compose]\n    title: {en: a, es: b}\n    why: {en: a, es: b}\n    fix: {en: a, es: b}\n    autofix: none\n"),
		"wrong schema":     strings.Replace(rule(""), "schema_version: 1", "schema_version: 2", 1),
		"not yaml":         "{{{",
	}
	for name, data := range bad {
		if _, err := Load([]byte(data)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
