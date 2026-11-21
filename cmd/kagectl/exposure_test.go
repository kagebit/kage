package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/scan"
)

// pulseFake stands in for a deployed pulse: everything kagectl exposure is tested against.
type pulseFake struct {
	whoami, exposure string // response bodies
	status           int    // status of /exposure (200 when 0)
	retryAfter       string
	calls            []string // "path body"
}

func (p *pulseFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	p.calls = append(p.calls, r.URL.Path+" "+string(b))
	switch r.URL.Path {
	case "/whoami":
		_, _ = io.WriteString(w, p.whoami)
	case "/exposure":
		if p.retryAfter != "" {
			w.Header().Set("Retry-After", p.retryAfter)
		}
		if p.status != 0 {
			w.WriteHeader(p.status)
		}
		_, _ = io.WriteString(w, p.exposure)
	default:
		w.WriteHeader(404)
	}
}

func newPulse(t *testing.T) (*pulseFake, string) {
	t.Helper()
	p := &pulseFake{
		whoami:   `{"region":"eu-south-2","ip":"203.0.113.7"}`,
		exposure: `{"region":"eu-south-2","ip":"203.0.113.7","results":[{"port":22,"state":"closed"},{"port":8080,"state":"open"}]}`,
	}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	return p, srv.URL
}

// runExposure runs kagectl with a config file holding endpoint ("" = no [pulse] section) and answer on stdin.
func runExposure(t *testing.T, endpoint, answer string, docker scan.Docker, args ...string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "kage"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := ""
	if endpoint != "" {
		cfg = "[pulse]\nendpoint = \"" + endpoint + "\"\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "kage", "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	d := deps{
		out: &out, in: strings.NewReader(answer), version: "test", readFile: os.ReadFile,
		getenv: func(k string) string {
			if k == "XDG_CONFIG_HOME" || k == "HOME" {
				return dir
			}
			return ""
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

func TestExposureWithoutEndpointSendsNothing(t *testing.T) {
	_, err := runExposure(t, "", "y\n", nil, "exposure", "--ports", "22")
	if err == nil || !strings.Contains(err.Error(), "not deployed") {
		t.Fatalf("got %v", err)
	}
}

func TestExposureRefusesPlainHTTPToARealHost(t *testing.T) {
	_, err := runExposure(t, "http://pulse.example", "y\n", nil, "exposure", "--ports", "22")
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("got %v", err)
	}
}

func TestExposureShowsWhatLeavesAndWhichIPBeforeAsking(t *testing.T) {
	p, url := newPulse(t)
	out, err := runExposure(t, url, "n\n", nil, "exposure", "--ports", "8080,22")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"203.0.113.7", "IPv4 only", "22, 8080", "the list of ports", "already asked pulse", "VPN", "Tailscale exit node", "Nothing probed."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if len(p.calls) != 1 || p.calls[0] != "/whoami {}" {
		t.Fatalf("calls %v: a no must send nothing but the whoami", p.calls)
	}
}

func TestExposureAfterYesPrintsTheTable(t *testing.T) {
	p, url := newPulse(t)
	out, err := runExposure(t, url, "y\n", nil, "exposure", "--ports", "22,8080")
	if err != nil {
		t.Fatal(err)
	}
	if p.calls[1] != `/exposure {"ports":[22,8080]}` {
		t.Fatalf("sent %q", p.calls[1])
	}
	if !strings.Contains(out, "8080/tcp  OPEN") || !strings.Contains(out, "22/tcp  closed") {
		t.Fatalf("table:\n%s", out)
	}
}

func TestExposureSpanish(t *testing.T) {
	_, url := newPulse(t)
	out, err := runExposure(t, url, "n\n", nil, "exposure", "--ports", "22", "--lang", "es")
	if err != nil || !strings.Contains(out, "solo IPv4") || !strings.Contains(out, "No he sondeado nada.") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestExposureJSONNeedsYesAndMatchesTheContract(t *testing.T) {
	_, url := newPulse(t)
	if _, err := runExposure(t, url, "", nil, "exposure", "--ports", "22", "--json"); !errors.As(err, &usageError{}) {
		t.Fatalf("--json without --yes: %v", err)
	}
	out, err := runExposure(t, url, "", nil, "exposure", "--ports", "22,8080", "--json", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "exposure", "testdata", "contract", "exposure.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	var doc any
	if json.Unmarshal(b, &schema) != nil || json.Unmarshal([]byte(out), &doc) != nil {
		t.Fatalf("not JSON:\n%s", out)
	}
	if err := validate(schema, map[string]any{"$ref": "#/$defs/exposure_response"}, doc, "$"); err != nil {
		t.Fatalf("output does not match the pulse contract: %v\n%s", err, out)
	}
}

func TestExposureDefaultsToPortsPublishedBeyondThisMachine(t *testing.T) {
	p, url := newPulse(t)
	docker := fakeDocker{services: []model.Service{
		{Name: "web", Ports: []model.Port{{HostPort: 8080, Proto: "tcp", Exposure: model.ExposureAll}}},
		{Name: "db", Ports: []model.Port{{HostPort: 5432, Proto: "tcp", Exposure: model.ExposureLoopback}}},
		{Name: "dns", Ports: []model.Port{{HostPort: 53, Proto: "udp", Exposure: model.ExposureAll}}},
		{Name: "ssh", Ports: []model.Port{{HostPort: 22, Proto: "tcp", Exposure: model.ExposureSpecific}}},
	}}
	out, err := runExposure(t, url, "y\n", docker, "exposure")
	if err != nil {
		t.Fatal(err)
	}
	if p.calls[1] != `/exposure {"ports":[22,8080]}` || !strings.Contains(out, "web") {
		t.Fatalf("sent %v\n%s", p.calls, out)
	}
}

func TestExposureWithoutDockerOrPortsAsksForPorts(t *testing.T) {
	p, url := newPulse(t)
	_, err := runExposure(t, url, "y\n", nil, "exposure")
	if err == nil || !strings.Contains(err.Error(), "--ports") || len(p.calls) != 0 {
		t.Fatalf("%v, calls %v", err, p.calls)
	}
}

func TestExposureRefusesBadPortListsLocally(t *testing.T) {
	p, url := newPulse(t)
	for _, bad := range []string{"0", "65536", "ssh", "1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17"} {
		if _, err := runExposure(t, url, "y\n", nil, "exposure", "--ports", bad); !errors.As(err, &usageError{}) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	many := make([]model.Port, 17)
	for i := range many {
		many[i] = model.Port{HostPort: uint16(9000 + i), Proto: "tcp", Exposure: model.ExposureAll}
	}
	if _, err := runExposure(t, url, "y\n", fakeDocker{services: []model.Service{{Name: "x", Ports: many}}}, "exposure"); !errors.As(err, &usageError{}) {
		t.Errorf("17 published ports: %v", err)
	}
	if len(p.calls) != 0 {
		t.Fatalf("bad input reached pulse: %v", p.calls)
	}
}

func TestExposureDailyLimitSaysWhenToRetry(t *testing.T) {
	p, url := newPulse(t)
	p.status, p.retryAfter = 429, "3600"
	p.exposure = `{"error":"daily_limit","message":"This region has used its exposure checks for today. Try again tomorrow."}`
	_, err := runExposure(t, url, "", nil, "exposure", "--ports", "22", "--yes")
	if err == nil || !strings.Contains(err.Error(), "in 1h0m0s") {
		t.Fatalf("got %v", err)
	}
}

func TestExposureWarnsWhenTheProbedIPIsNotTheConfirmedOne(t *testing.T) {
	p, url := newPulse(t)
	p.exposure = `{"region":"eu-south-2","ip":"198.51.100.9","results":[{"port":22,"state":"closed"}]}`
	out, err := runExposure(t, url, "y\n", nil, "exposure", "--ports", "22")
	if err != nil || !strings.Contains(out, "pulse tested 198.51.100.9, not 203.0.113.7") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestExposureRefusesAnIPv6Caller(t *testing.T) {
	p, url := newPulse(t)
	p.whoami = `{"region":"eu-south-2","ip":"2001:db8::7"}`
	_, err := runExposure(t, url, "y\n", nil, "exposure", "--ports", "22")
	if err == nil || !strings.Contains(err.Error(), "IPv4 only") || len(p.calls) != 1 {
		t.Fatalf("%v, calls %v", err, p.calls)
	}
}

func TestExposureWithYesStillShowsTheIPAndTheWarning(t *testing.T) {
	_, url := newPulse(t)
	out, err := runExposure(t, url, "", nil, "exposure", "--ports", "22,8080", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"IP to test: 203.0.113.7", "IPv4 only", "Tailscale exit node", "8080/tcp  OPEN"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "[y/N]") {
		t.Fatalf("asked despite --yes:\n%s", out)
	}
}

func TestExposureWithoutAnswerOnStdinFails(t *testing.T) {
	p, url := newPulse(t)
	_, err := runExposure(t, url, "", nil, "exposure", "--ports", "22")
	if err == nil || !strings.Contains(err.Error(), "--yes") || len(p.calls) != 1 {
		t.Fatalf("%v, calls %v", err, p.calls)
	}
}
