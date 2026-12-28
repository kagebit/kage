package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
	rulesyaml "github.com/kagebit/kage/rules"
)

// Regression tests for the v0.1 code review.

func parseOne(t *testing.T, body string) model.Service {
	t.Helper()
	services, err := ParseCompose("c.yml", []byte("services:\n  a:\n"+body))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return services[0]
}

func TestSecretWithADefaultValueIsNotAReference(t *testing.T) {
	svc := parseOne(t, "    image: x:1\n    environment:\n      A_PASSWORD: ${DB_PASSWORD:-hunter2}\n      B_PASSWORD: ${DB_PASSWORD:-}\n      C_PASSWORD: ${DB_PASSWORD-hunter2}\n      D_PASSWORD: ${DB_PASSWORD:?must be set}\n")
	want := map[string]bool{"A_PASSWORD": false, "B_PASSWORD": true, "C_PASSWORD": false, "D_PASSWORD": true}
	for _, e := range svc.Env {
		if e.Reference != want[e.Key] || !e.HasValue {
			t.Errorf("%s: reference=%v hasValue=%v, want reference=%v", e.Key, e.Reference, e.HasValue, want[e.Key])
		}
	}
}

func TestNonStringEnvValuesCountAsValues(t *testing.T) {
	svc := parseOne(t, "    image: x:1\n    environment:\n      API_TOKEN: true\n      SECRET_RATIO: 1.5\n")
	for _, e := range svc.Env {
		if !e.HasValue {
			t.Errorf("%s should count as having a value", e.Key)
		}
	}
}

func TestPortsWithVariablesDoNotAbortTheScan(t *testing.T) {
	svc := parseOne(t, "    image: x:1\n    ports:\n      - \"${HTTP_PORT:-8080}:80\"\n      - \"${BIND_IP:-127.0.0.1}:5432:5432\"\n      - \"3306:3306\"\n")
	if len(svc.Ports) != 2 || svc.Ports[0].HostPort != 8080 || svc.Ports[1].HostPort != 3306 {
		t.Fatalf("the readable port must still be parsed: %+v", svc.Ports)
	}
	if len(svc.Unparsed) != 1 || !strings.Contains(svc.Unparsed[0], "BIND_IP") {
		t.Fatalf("unreadable ports must be kept for the report: %+v", svc.Unparsed)
	}
}

func TestHostRangeOntoOneContainerPort(t *testing.T) {
	ports, err := ParsePort("8000-8002:80")
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) != 3 || ports[2].HostPort != 8002 || ports[2].ContainerPort != 80 {
		t.Fatalf("got %+v", ports)
	}
}

func TestTruthyAndUnlimitedValues(t *testing.T) {
	for _, v := range []string{"true", "yes", `"true"`, `"yes"`} {
		if svc := parseOne(t, "    image: x:1\n    privileged: "+v+"\n"); !svc.Privileged {
			t.Errorf("privileged: %s should be on", v)
		}
	}
	for _, v := range []string{"0", "-1", `"0"`} {
		if svc := parseOne(t, "    image: x:1\n    mem_limit: "+v+"\n"); svc.MemoryLimit != 0 {
			t.Errorf("mem_limit: %s means no limit, got %d", v, svc.MemoryLimit)
		}
	}
	if svc := parseOne(t, "    image: x:1\n    healthcheck:\n      test: [\"NONE\"]\n"); svc.HasHealthcheck {
		t.Error("healthcheck test NONE disables the healthcheck")
	}
}

func TestReadRegularRefusesDevicesAndHugeFiles(t *testing.T) {
	if _, err := ReadRegular("/dev/zero"); err == nil {
		t.Error("a device must be refused")
	}
	big := filepath.Join(t.TempDir(), "big.yml")
	if err := os.WriteFile(big, make([]byte, MaxComposeBytes+10), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRegular(big); err == nil {
		t.Error("a file over the limit must be refused")
	}
	ok := filepath.Join(t.TempDir(), "ok.yml")
	if err := os.WriteFile(ok, []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := ReadRegular(ok); err != nil || len(data) == 0 {
		t.Errorf("a normal file must be read: %v", err)
	}
}

// A switch such as MARIADB_RANDOM_ROOT_PASSWORD: "1" is not a secret (found in a manual test).
func TestSwitchValuesAreNotSecrets(t *testing.T) {
	s := newScanner(t)
	svcs, err := ParseCompose("c.yml", []byte("services:\n  db:\n    image: x:1\n    environment:\n      MARIADB_RANDOM_ROOT_PASSWORD: \"1\"\n      ALLOW_EMPTY_PASSWORD: yes\n      SKIP_TOKEN: \"off\"\n      DB_PASSWORD: hunter2\n"))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, f := range s.Rules.Evaluate(svcs) {
		if f.RuleID == "R6" {
			keys = append(keys, f.Vars["key"])
		}
	}
	if len(keys) != 1 || keys[0] != "DB_PASSWORD" {
		t.Fatalf("R6 keys = %v, want only DB_PASSWORD", keys)
	}
}

// The switch list is R6 ignore_values in rules.yaml, not code: change it in a set and the parser follows.
func TestSwitchValuesComeFromRulesYAML(t *testing.T) {
	if got := newScanner(t).Rules.SwitchValues(); len(got) != 8 {
		t.Fatalf("embedded R6 ignore_values = %v, want the 8 switch values", got)
	}
	data := strings.Replace(string(rulesyaml.YAML), `ignore_values: ["0", "1",`, `ignore_values: [" ENABLED ", "1",`, 1)
	set, err := rules.Load([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.SwitchValues()) != 8 {
		t.Fatal("test set did not change ignore_values: rules.yaml format changed?")
	}
	old := switchValues
	switchValues = set.SwitchValues()
	t.Cleanup(func() { switchValues = old })

	svcs, err := ParseCompose("c.yml", []byte("services:\n  db:\n    image: x:1\n    environment:\n      A_PASSWORD: \"0\"\n      B_PASSWORD: enabled\n      C_PASSWORD: \"1\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, f := range set.Evaluate(svcs) {
		if f.RuleID == "R6" {
			keys = append(keys, f.Vars["key"])
		}
	}
	if len(keys) != 1 || keys[0] != "A_PASSWORD" {
		t.Fatalf("R6 keys = %v, want only A_PASSWORD (\"0\" removed from the list, \"enabled\" added)", keys)
	}
}

// Findings from the compose file are merged into the live ones: the order must still be by severity.
func TestLiveFindingsStaySortedBySeverity(t *testing.T) {
	s := newScanner(t)
	path := filepath.Join(t.TempDir(), "docker-compose.yml")
	if err := os.WriteFile(path, []byte("services:\n  db:\n    image: x:1\n    environment:\n      DB_PASSWORD: hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Docker = fakeDocker{services: []model.Service{{Name: "db", Source: model.SourceRuntime, Image: "x:1", ComposeFile: path}}}
	r, err := s.Live(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(r.Findings); i++ {
		if s.Rules.Severities[r.Findings[i].Severity] > s.Rules.Severities[r.Findings[i-1].Severity] {
			t.Fatalf("not sorted by severity: %s after %s", r.Findings[i].RuleID, r.Findings[i-1].RuleID)
		}
	}
}
