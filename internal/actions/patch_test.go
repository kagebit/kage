package actions

import (
	"strings"
	"testing"
)

const composeIn = `# my homelab
services:
  db:
    image: mariadb:11.4   # keep this comment
    ports:
      - "3306:3306"
      - 127.0.0.1:3307:3306
  web:
    image: nginx:1.27
    ports:
      - 8080:80
      - '8443:443/tcp'
      - target: 9000
        published: 9000
      - "${PORT}:80"
  cache:
    image: redis:7
    ports: ["6379:6379"]
`

func TestBindLoopbackPatchesOnlyTheRequestedPortsAndKeepsTheRest(t *testing.T) {
	out, changes, err := BindLoopback([]byte(composeIn), map[string][]uint16{"db": {3306}, "web": {8080, 8443, 9000}, "cache": {6379}})
	if err != nil {
		t.Fatal(err)
	}
	want := `# my homelab
services:
  db:
    image: mariadb:11.4   # keep this comment
    ports:
      - "127.0.0.1:3306:3306"
      - 127.0.0.1:3307:3306
  web:
    image: nginx:1.27
    ports:
      - 127.0.0.1:8080:80
      - '127.0.0.1:8443:443/tcp'
      - target: 9000
        host_ip: 127.0.0.1
        published: 9000
      - "${PORT}:80"
  cache:
    image: redis:7
    ports: ["127.0.0.1:6379:6379"]
`
	if string(out) != want {
		t.Fatalf("got:\n%s", out)
	}
	if len(changes) != 5 {
		t.Fatalf("changes %v", changes)
	}
	for _, c := range changes {
		if !strings.HasPrefix(c.Before, "") || c.Line == 0 {
			t.Fatalf("change %+v", c)
		}
	}
}

func TestBindLoopbackLeavesOtherServicesAndPortsAlone(t *testing.T) {
	out, changes, err := BindLoopback([]byte(composeIn), map[string][]uint16{"web": {8080}})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || !strings.Contains(string(out), `- "3306:3306"`) || !strings.Contains(string(out), "- 127.0.0.1:8080:80") || !strings.Contains(string(out), "- '8443:443/tcp'") {
		t.Fatalf("changes %v\n%s", changes, out)
	}
}

func TestBindLoopbackIsIdempotent(t *testing.T) {
	once, _, _ := BindLoopback([]byte(composeIn), map[string][]uint16{"db": {3306}})
	twice, changes, err := BindLoopback(once, map[string][]uint16{"db": {3306}})
	if err != nil || len(changes) != 0 || string(once) != string(twice) {
		t.Fatalf("a second run changed something: %v %v", changes, err)
	}
}

func TestBindLoopbackRefusesBadInput(t *testing.T) {
	if _, _, err := BindLoopback([]byte("services: ["), map[string][]uint16{"db": {1}}); err == nil {
		t.Fatal("broken YAML must fail")
	}
	if _, _, err := BindLoopback([]byte(strings.Repeat("a", 2<<20)), nil); err == nil {
		t.Fatal("oversized input must fail")
	}
	if _, ch, err := BindLoopback([]byte(composeIn), map[string][]uint16{"nope": {1}}); err != nil || len(ch) != 0 {
		t.Fatal("an unknown service changes nothing")
	}
}

func TestDiffShowsEachChangedLine(t *testing.T) {
	_, changes, _ := BindLoopback([]byte(composeIn), map[string][]uint16{"db": {3306}})
	d := Diff("compose.yml", changes)
	if !strings.Contains(d, `-      - "3306:3306"`) || !strings.Contains(d, `+      - "127.0.0.1:3306:3306"`) || !strings.Contains(d, "compose.yml:6") {
		t.Fatalf("diff:\n%s", d)
	}
}
