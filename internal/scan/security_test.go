package scan

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Regression tests for the v0.1 security audit.

func TestHugePortRangesAreRefused(t *testing.T) {
	if _, err := ParsePort("1-65535:1-65535"); err == nil {
		t.Error("a 65535-port range must be refused")
	}
	if _, err := ParsePort("1-65535:80"); err == nil {
		t.Error("a 65535-port host range must be refused")
	}
	if ports, err := ParsePort("8000-8100:8000-8100"); err != nil || len(ports) != 101 {
		t.Errorf("an ordinary range must still work: %d %v", len(ports), err)
	}
	var b strings.Builder
	b.WriteString("services:\n  a:\n    image: x:1\n    ports:\n")
	for i := 0; i < 10; i++ {
		b.WriteString("      - \"1000-2000:1000-2000\"\n")
	}
	if _, err := ParseCompose("c.yml", []byte(b.String())); err == nil {
		t.Error("too many ports in one file must be refused")
	}
}

func TestParseErrorsNeverQuoteTheFile(t *testing.T) {
	for name, data := range map[string]string{
		"an env file":      "DB_PASSWORD=hunter2supersecret\n",
		"a bare secret":    "hunter2supersecret\n",
		"broken yaml":      "services:\n  a:\n    image: hunter2supersecret\n   bad: [\n",
		"services is text": "services: hunter2supersecret\n",
	} {
		_, err := ParseCompose("c.yml", []byte(data))
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "DB_PASS") {
			t.Errorf("%s: the error quotes the file: %v", name, err)
		}
	}
}

func TestOddEnvEntriesAreReportedWithoutTheirContent(t *testing.T) {
	svc := parseOne(t, "    image: x:1\n    environment:\n      - \"API_TOKEN: abc123=zz\"\n      - \"DB PASSWORD hunter2=1\"\n      - API_KEY: abc123\n      - GOOD_KEY=1\n")
	if len(svc.Env) != 1 || svc.Env[0].Key != "GOOD_KEY" {
		t.Fatalf("only the well-formed entry is an env var: %+v", svc.Env)
	}
	if len(svc.Unparsed) != 3 {
		t.Fatalf("the three odd entries must be reported: %+v", svc.Unparsed)
	}
	for _, u := range svc.Unparsed {
		if strings.Contains(u, "abc123") || strings.Contains(u, "hunter2") {
			t.Errorf("an unreadable entry must not carry its content: %q", u)
		}
	}
}

func TestReadRegularDoesNotBlockOnAPipe(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "pipe.yml")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip("cannot create a fifo here")
	}
	if _, err := ReadRegular(fifo); err == nil {
		t.Error("a pipe must be refused")
	}
}
