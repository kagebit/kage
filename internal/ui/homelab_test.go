package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

// Seen on a real homelab: six containers called "yema" were listed as "yema · yema · yema",
// and the firewall warning stayed in English in Spanish output.
func TestRepeatedNamesAndSpanishFirewallWarning(t *testing.T) {
	set, err := rules.Default()
	if err != nil {
		t.Fatal(err)
	}
	services := []model.Service{
		{Name: "yema", Container: "yema-1", Source: model.SourceRuntime},
		{Name: "yema", Container: "yema-2", Source: model.SourceRuntime},
		{Name: "db", Container: "stack-db-1", Source: model.SourceRuntime},
	}
	findings := set.Evaluate(services)
	var b bytes.Buffer
	err = Render(&b, model.Report{Host: "h", Services: services, Findings: findings, Grade: "A",
		Firewall: &model.FirewallStatus{Backend: "ufw", Unsupported: model.UnsupportedDistro}}, set, Options{Lang: "es", NoColor: true})
	if err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"yema-1 · yema-2", "kage solo entiende UFW en Debian y Ubuntu"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "stack-db-1") || strings.Contains(out, model.UnsupportedDistro) {
		t.Errorf("unique names must stay short and no English warning:\n%s", out)
	}
}
