package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

func TestParsePort(t *testing.T) {
	p := func(ip string, host, cont uint16, proto string, exp model.Exposure) model.Port {
		return model.Port{HostIP: ip, HostPort: host, ContainerPort: cont, Proto: proto, Exposure: exp}
	}
	cases := []struct {
		name string
		in   any
		want []model.Port
	}{
		{"host and container", "3306:3306", []model.Port{p("", 3306, 3306, "tcp", model.ExposureAll)}},
		{"loopback", "127.0.0.1:6333:6333", []model.Port{p("127.0.0.1", 6333, 6333, "tcp", model.ExposureLoopback)}},
		{"container only", "8080", []model.Port{p("", 0, 8080, "tcp", model.ExposureAll)}},
		{"container only as number", 5432, []model.Port{p("", 0, 5432, "tcp", model.ExposureAll)}},
		{"explicit all interfaces", "0.0.0.0:80:80", []model.Port{p("0.0.0.0", 80, 80, "tcp", model.ExposureAll)}},
		{"ipv6 loopback in brackets", "[::1]:80:80", []model.Port{p("::1", 80, 80, "tcp", model.ExposureLoopback)}},
		{"ipv6 all in brackets", "[::]:80:80", []model.Port{p("::", 80, 80, "tcp", model.ExposureAll)}},
		{"specific address and udp", "192.168.1.10:53:53/udp", []model.Port{p("192.168.1.10", 53, 53, "udp", model.ExposureSpecific)}},
		{"other loopback address", "127.0.0.2:80:80", []model.Port{p("127.0.0.2", 80, 80, "tcp", model.ExposureLoopback)}},
		{"range", "8000-8002:9000-9002", []model.Port{
			p("", 8000, 9000, "tcp", model.ExposureAll), p("", 8001, 9001, "tcp", model.ExposureAll), p("", 8002, 9002, "tcp", model.ExposureAll),
		}},
		{"container range only", "9000-9001", []model.Port{p("", 0, 9000, "tcp", model.ExposureAll), p("", 0, 9001, "tcp", model.ExposureAll)}},
		{"long syntax", map[string]any{"target": 80, "published": "8080", "host_ip": "127.0.0.1", "protocol": "tcp"},
			[]model.Port{p("127.0.0.1", 8080, 80, "tcp", model.ExposureLoopback)}},
		{"long syntax without published", map[string]any{"target": 80}, []model.Port{p("", 0, 80, "tcp", model.ExposureAll)}},
		{"long syntax numeric published", map[string]any{"target": 5432, "published": 5432}, []model.Port{p("", 5432, 5432, "tcp", model.ExposureAll)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParsePort(c.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestParsePortRejectsGarbage(t *testing.T) {
	for _, in := range []any{"abc", "70000:80", "1:2:3:4:5", "80-70:80-70", "8000-8001:9000-9005", map[string]any{"published": 80}, true} {
		if _, err := ParsePort(in); err == nil {
			t.Errorf("%v: expected an error", in)
		}
	}
}

const featureCompose = `
services:
  web:
    image: nginx:1.27
    ports:
      - "8080:80"
      - target: 443
        published: 8443
        host_ip: 127.0.0.1
    environment:
      - DB_PASSWORD=hunter2
      - API_TOKEN=${API_TOKEN}
      - LEGACY=$LEGACY
      - PASSED_THROUGH
      - EMPTY=
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - type: bind
        source: /srv/data
        target: /data
        read_only: true
    privileged: true
    network_mode: host
    mem_limit: 256m
    restart: on-failure:3
    healthcheck:
      test: ["CMD", "true"]
  worker:
    build: .
    environment:
      SECRET_KEY: abc
      FROM_ENV: ${X:-default}
      NOTHING:
    deploy:
      resources:
        limits:
          memory: 1G
    healthcheck:
      disable: true
`

func service(t *testing.T, services []model.Service, name string) model.Service {
	t.Helper()
	for _, s := range services {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("service %s not found", name)
	return model.Service{}
}

func TestParseComposeReadsEveryFieldTheRulesNeed(t *testing.T) {
	services, err := ParseCompose("compose.yml", []byte(featureCompose))
	if err != nil {
		t.Fatal(err)
	}
	web := service(t, services, "web")
	if web.Source != model.SourceCompose || web.ComposeFile != "compose.yml" || web.Image != "nginx:1.27" {
		t.Errorf("identity wrong: %+v", web)
	}
	if len(web.Ports) != 2 || web.Ports[1].Exposure != model.ExposureLoopback {
		t.Errorf("ports wrong: %+v", web.Ports)
	}
	wantEnv := []model.EnvVar{
		{Key: "DB_PASSWORD", HasValue: true},
		{Key: "API_TOKEN", HasValue: true, Reference: true},
		{Key: "LEGACY", HasValue: true, Reference: true},
		{Key: "PASSED_THROUGH"},
		{Key: "EMPTY"},
	}
	if !reflect.DeepEqual(web.Env, wantEnv) {
		t.Errorf("env got %+v\nwant %+v", web.Env, wantEnv)
	}
	wantMounts := []model.Mount{
		{Source: "/var/run/docker.sock", Target: "/var/run/docker.sock", ReadOnly: true},
		{Source: "/srv/data", Target: "/data", ReadOnly: true},
	}
	if !reflect.DeepEqual(web.Mounts, wantMounts) {
		t.Errorf("mounts got %+v", web.Mounts)
	}
	if !web.Privileged || web.NetworkMode != "host" || web.MemoryLimit != 256<<20 || web.RestartPolicy != "on-failure:3" || !web.HasHealthcheck {
		t.Errorf("flags wrong: %+v", web)
	}

	worker := service(t, services, "worker")
	if !worker.Build || worker.Image != "" || worker.MemoryLimit != 1<<30 || worker.HasHealthcheck {
		t.Errorf("worker wrong: %+v", worker)
	}
	wantWorkerEnv := []model.EnvVar{{Key: "FROM_ENV", HasValue: true, Reference: true}, {Key: "NOTHING"}, {Key: "SECRET_KEY", HasValue: true}}
	if !reflect.DeepEqual(worker.Env, wantWorkerEnv) {
		t.Errorf("worker env got %+v", worker.Env)
	}
}

func TestParseComposeErrors(t *testing.T) {
	bad := map[string]string{
		"not yaml":           "{{{",
		"no services key":    "version: '3'\n",
		"services not a map": "services: [a, b]\n",
		"no services at all": "services: {}\n",
		"bad port":           "services:\n  a:\n    image: x:1\n    ports: ['nope']\n",
		"too large":          "services:\n  a:\n    image: x:1\n#" + strings.Repeat("x", MaxComposeBytes),
		"service not a map":  "services:\n  a: 3\n",
	}
	for name, data := range bad {
		if _, err := ParseCompose("c.yml", []byte(data)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// The three reference examples and their expected results are shared with compose-city.
func TestReferenceCases(t *testing.T) {
	root := filepath.Join("..", "..", "testdata")
	raw, err := os.ReadFile(filepath.Join(root, "cases", "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		Cases []struct {
			File    string         `json:"file"`
			Name    string         `json:"name"`
			ByRule  map[string]int `json:"by_rule"`
			Penalty int            `json:"penalty"`
			Score   int            `json:"score"`
			Grade   string         `json:"grade"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected.Cases) != 3 {
		t.Fatalf("want the 3 reference cases, got %d", len(expected.Cases))
	}
	set, err := rules.Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range expected.Cases {
		t.Run(c.Name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, c.File))
			if err != nil {
				t.Fatal(err)
			}
			services, err := ParseCompose(c.File, data)
			if err != nil {
				t.Fatal(err)
			}
			findings := set.Evaluate(services)
			byRule, penalty := map[string]int{}, 0
			for _, f := range findings {
				byRule[f.RuleID]++
				penalty += set.Severities[f.Severity]
			}
			if !reflect.DeepEqual(byRule, c.ByRule) {
				t.Errorf("findings by rule: got %v, want %v", byRule, c.ByRule)
			}
			if penalty != c.Penalty {
				t.Errorf("penalty: got %d, want %d", penalty, c.Penalty)
			}
			if score, grade := set.Score(findings); score != c.Score || grade != c.Grade {
				t.Errorf("got %d %s, want %d %s", score, grade, c.Score, c.Grade)
			}
		})
	}
}
