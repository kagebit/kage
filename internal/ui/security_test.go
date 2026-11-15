package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

// Regression test for the v0.1 security audit: text filled into rule messages is cleaned too.
func TestControlCharactersInImagesHostAndNotesAreStripped(t *testing.T) {
	set, err := rules.Default()
	if err != nil {
		t.Fatal(err)
	}
	svc := model.Service{Name: "a", Source: model.SourceCompose, Image: "evil\x1b[2J\x1b]0;PWNED\x07:latest", MemoryLimit: 1, HasHealthcheck: true, RestartPolicy: "always"}
	findings := set.Evaluate([]model.Service{svc})
	r := model.Report{Host: "host\x1b[2J", Services: []model.Service{svc}, Findings: findings, Grade: "A", Score: 94,
		Firewall: &model.FirewallStatus{Backend: "unknown", Unsupported: "note\u009b2J\u202e"}}
	var buf bytes.Buffer
	if err := Render(&buf, r, set, Options{Lang: "en"}); err != nil { // colours on: the cleaning must not depend on --no-color
		t.Fatal(err)
	}
	out := buf.String()
	for _, bad := range []string{"\x1b[2J", "\x1b]0;", "\x07", "\u009b", "\u202e"} {
		if strings.Contains(out, bad) {
			t.Errorf("output still carries %q:\n%q", bad, out)
		}
	}
	if !strings.Contains(out, "evil[2J") {
		t.Errorf("the printable part of the image should remain:\n%q", out)
	}
}
