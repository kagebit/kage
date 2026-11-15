package rules

import (
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

// Regression tests for the v0.1 code review.

func TestDockerSocketIsFoundHoweverItIsMounted(t *testing.T) {
	set := mustDefault(t)
	for _, source := range []string{
		"/var/run/docker.sock", "//var/run/docker.sock", "/var/run/docker.sock/", "/run/docker.sock",
		"/var/run", "/run", "/", "/run/user/1000/docker.sock", "${DOCKER_SOCK:-/var/run/docker.sock}",
	} {
		s := clean()
		s.Mounts = []model.Mount{{Source: source, Target: "/x"}}
		if got := ids(set.Evaluate([]model.Service{s})); got != "R2" {
			t.Errorf("%q: got %q, want R2", source, got)
		}
	}
	for _, source := range []string{"/var/lib/data", "data", "/var/running", "./run"} {
		s := clean()
		s.Mounts = []model.Mount{{Source: source, Target: "/x"}}
		if got := ids(set.Evaluate([]model.Service{s})); got != "" {
			t.Errorf("%q: got %q, want nothing", source, got)
		}
	}
}

func TestImageSetByAVariableIsNotJudged(t *testing.T) {
	set := mustDefault(t)
	for _, image := range []string{"${APP_IMAGE}", "app:${TAG:-latest}", "$IMAGE"} {
		s := clean()
		s.Image = image
		if got := ids(set.Evaluate([]model.Service{s})); got != "" {
			t.Errorf("%q: got %q, want nothing", image, got)
		}
	}
}

func TestSortTieBreaksByServiceThenRuleNumber(t *testing.T) {
	a := clean()
	a.Name, a.HasHealthcheck, a.RestartPolicy = "b", false, "" // R9 and R10, both low
	b := clean()
	b.Name, b.HasHealthcheck = "a", false // R9
	got := mustDefault(t).Evaluate([]model.Service{a, b})
	var order []string
	for _, f := range got {
		order = append(order, f.Service+":"+f.RuleID)
	}
	if strings.Join(order, " ") != "a:R9 b:R9 b:R10" {
		t.Fatalf("got %v", order)
	}
}

func TestLoadRejectsUnknownSourcesAndExcludedRules(t *testing.T) {
	base := "schema_version: 1\nseverities: {low: 2}\nscoring: {start: 100, grades: {A: 90}}\nrules:\n" +
		"  - id: R1\n    check: privileged\n    severity: low\n    applies_to: [compose]\n" +
		"    title: {en: a, es: b}\n    why: {en: a, es: b}\n    fix: {en: a, es: b}\n    autofix: none\n"
	for name, data := range map[string]string{
		"typo in applies_to":   strings.Replace(base, "applies_to: [compose]", "applies_to: [runtme]", 1),
		"empty applies_to":     strings.Replace(base, "applies_to: [compose]", "applies_to: []", 1),
		"unknown exclude_rule": strings.Replace(base, "autofix: none", "autofix: none\n    params: {exclude_rule: R99}", 1),
	} {
		if _, err := Load([]byte(data)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
