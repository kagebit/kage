package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

// Regression tests for the v0.1 code review.

func render(t *testing.T, r model.Report, o Options) string {
	t.Helper()
	_, set := report(t)
	var buf bytes.Buffer
	if err := Render(&buf, r, set, o); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestFirewallLineUsesTheContainerPortWhenDockerPicksTheHostPort(t *testing.T) {
	r := model.Report{Grade: "A", Score: 100, Firewall: &model.FirewallStatus{Backend: "ufw", UFWActive: true,
		Bypassed: []model.Port{{HostPort: 0, ContainerPort: 5432}}}}
	out := render(t, r, Options{NoColor: true, Lang: "en"})
	if !strings.Contains(out, "5432") || strings.Contains(out, ": 0") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestUnknownFirewallIsNotReportedAsAbsent(t *testing.T) {
	r := model.Report{Grade: "A", Score: 100, Firewall: &model.FirewallStatus{Backend: "unknown", Unsupported: "read /etc/ufw/ufw.conf: permission denied"}}
	out := render(t, r, Options{NoColor: true, Lang: "en"})
	if strings.Contains(out, "No UFW found") || !strings.Contains(out, "could not read the firewall") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestAllowedFindingsAreNotCalledClosedDoors(t *testing.T) {
	r, _ := report(t)
	for i := range r.Findings {
		r.Findings[i].Allowed = true
	}
	out := render(t, r, Options{NoColor: true, Lang: "en"})
	if strings.Contains(out, "Every door is closed") || !strings.Contains(out, "3 marked as intended") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestUnreadablePortsAreShown(t *testing.T) {
	r := model.Report{Grade: "A", Score: 100, Services: []model.Service{{Name: "web", Unparsed: []string{"${HTTP_PORT}:80"}}}}
	out := render(t, r, Options{NoColor: true, Lang: "en"})
	if !strings.Contains(out, "web") || !strings.Contains(out, "${HTTP_PORT}:80") || strings.Contains(out, "Every door is closed") {
		t.Fatalf("got:\n%s", out)
	}
	js := render(t, r, Options{JSON: true, Lang: "en"})
	if !strings.Contains(js, `"warnings"`) || !strings.Contains(js, "HTTP_PORT") {
		t.Fatalf("JSON should carry the warning:\n%s", js)
	}
}

func TestControlCharactersInNamesAreStripped(t *testing.T) {
	r, _ := report(t)
	r.Findings[0].Service = "evil\x1b[2Jname\x07"
	out := render(t, r, Options{NoColor: true, Lang: "en"})
	if strings.ContainsAny(out, "\x1b\x07") || !strings.Contains(out, "evil[2Jname") {
		t.Fatalf("got:\n%q", out)
	}
}
