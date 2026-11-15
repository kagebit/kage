package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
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
	if len(svc.Ports) != 1 || svc.Ports[0].HostPort != 3306 {
		t.Fatalf("the readable port must still be parsed: %+v", svc.Ports)
	}
	if len(svc.Unparsed) != 2 || !strings.Contains(svc.Unparsed[0], "HTTP_PORT") {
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
