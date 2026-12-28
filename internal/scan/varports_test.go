package scan

import (
	"testing"

	"github.com/kagebit/kage/internal/model"
)

// A variable in the host port does not change who can reach the port: with no
// address written, Docker opens it to every interface.
func TestAVariableHostPortStillCountsAsOpen(t *testing.T) {
	cases := []struct {
		entry           string
		host, container uint16
		exposure        model.Exposure
	}{
		{`"${DB_PORT}:5432"`, 0, 5432, model.ExposureAll},
		{`"$DB_PORT:5432"`, 0, 5432, model.ExposureAll},
		{`"${WEB_PORT:-8080}:80"`, 8080, 80, model.ExposureAll},
		{`"${DB_PORT}:${PG:-5432}"`, 0, 5432, model.ExposureAll},
		{`"127.0.0.1:${DB_PORT}:5432"`, 0, 5432, model.ExposureLoopback},
		{"target: 5432\n        published: \"${DB_PORT}\"", 0, 5432, model.ExposureAll},
	}
	for _, c := range cases {
		svc := parseOne(t, "    image: x:1\n    ports:\n      - "+c.entry+"\n")
		if len(svc.Ports) != 1 || len(svc.Unparsed) != 0 {
			t.Errorf("%s: ports %+v, unparsed %q", c.entry, svc.Ports, svc.Unparsed)
			continue
		}
		p := svc.Ports[0]
		if p.HostPort != c.host || p.ContainerPort != c.container || p.Exposure != c.exposure || !p.FromVariable {
			t.Errorf("%s: got %+v", c.entry, p)
		}
	}
}

// When the address or the container port is a variable, kage cannot tell: it says so.
func TestAVariableAddressOrContainerPortStaysUnread(t *testing.T) {
	for _, entry := range []string{
		`"${BIND_IP:-127.0.0.1}:5432:5432"`,
		`"${PORT}"`,
		`"5432:${PGPORT}"`,
		`"${SPEC}:5432:5432"`,
		"target: 5432\n        published: 5432\n        host_ip: \"${BIND}\"",
	} {
		svc := parseOne(t, "    image: x:1\n    ports:\n      - "+entry+"\n")
		if len(svc.Ports) != 0 || len(svc.Unparsed) != 1 {
			t.Errorf("%s: ports %+v, unparsed %q", entry, svc.Ports, svc.Unparsed)
		}
	}
}

// The value of the variable may differ from its default, so a running container on
// another host port still belongs to this file.
func TestAVariableHostPortMatchesTheRunningContainer(t *testing.T) {
	file := []byte("services:\n  web:\n    image: x:1\n    ports:\n      - \"${WEB_PORT:-8080}:80\"\n")
	svc := model.Service{Name: "web", ComposeFile: "/x/compose.yml", Ports: []model.Port{{HostPort: 9090, ContainerPort: 80}}}
	VerifyCompose(&svc, func(string) ([]byte, error) { return file, nil })
	if svc.ComposeFile == "" {
		t.Fatal("the compose file was dropped")
	}
}
