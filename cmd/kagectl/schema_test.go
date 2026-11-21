package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/scan"
)

// validate checks v against the subset of JSON Schema docs/json-schema.json uses: type,
// enum, required, properties, additionalProperties: false, items, $ref, minimum, maximum.
// shortcut: hand-rolled to avoid a dependency for one test; switch to a real validator if
// the schema grows beyond this subset.
func validate(root, s map[string]any, v any, at string) error {
	if ref, ok := s["$ref"].(string); ok {
		s = root["$defs"].(map[string]any)[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
	}
	if t, ok := s["type"]; ok {
		types := []any{t}
		if list, ok := t.([]any); ok {
			types = list
		}
		if !slices.ContainsFunc(types, func(t any) bool { return jsonType(v, t.(string)) }) {
			return fmt.Errorf("%s: %T is not %v", at, v, t)
		}
	}
	if enum, ok := s["enum"].([]any); ok && !slices.Contains(enum, v) {
		return fmt.Errorf("%s: %v not in %v", at, v, enum)
	}
	if n, ok := v.(float64); ok {
		if lo, ok := s["minimum"].(float64); ok && n < lo {
			return fmt.Errorf("%s: %v < %v", at, n, lo)
		}
		if hi, ok := s["maximum"].(float64); ok && n > hi {
			return fmt.Errorf("%s: %v > %v", at, n, hi)
		}
	}
	switch v := v.(type) {
	case map[string]any:
		props, _ := s["properties"].(map[string]any)
		required, _ := s["required"].([]any)
		for _, r := range required {
			if _, ok := v[r.(string)]; !ok {
				return fmt.Errorf("%s: missing %s", at, r)
			}
		}
		for k, val := range v {
			sub, ok := props[k].(map[string]any)
			if !ok {
				return fmt.Errorf("%s: %s is not in the schema", at, k)
			}
			if err := validate(root, sub, val, at+"."+k); err != nil {
				return err
			}
		}
	case []any:
		if lo, ok := s["minItems"].(float64); ok && float64(len(v)) < lo {
			return fmt.Errorf("%s: %d items < %v", at, len(v), lo)
		}
		if hi, ok := s["maxItems"].(float64); ok && float64(len(v)) > hi {
			return fmt.Errorf("%s: %d items > %v", at, len(v), hi)
		}
		if items, ok := s["items"].(map[string]any); ok {
			for i, item := range v {
				if err := validate(root, items, item, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func jsonType(v any, t string) bool {
	switch v := v.(type) {
	case nil:
		return t == "null"
	case bool:
		return t == "boolean"
	case string:
		return t == "string"
	case float64:
		return t == "number" || t == "integer" && v == float64(int64(v))
	case []any:
		return t == "array"
	case map[string]any:
		return t == "object"
	}
	return false
}

func loadSchema(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "json-schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestJSONOutputMatchesTheDocumentedSchema(t *testing.T) {
	schema := loadSchema(t)
	live := fakeDocker{services: []model.Service{{
		Name: "db", Source: model.SourceRuntime, Image: "postgres:16",
		Ports: []model.Port{{HostPort: 5432, ContainerPort: 5432, Proto: "tcp", Exposure: model.ExposureAll}},
	}}}
	for name, tc := range map[string]struct {
		docker scan.Docker
		args   []string
	}{
		"file":  {args: []string{"scan", "--json", "--file", example("homelab.yml"), "--file", example("ai-stack.yml")}},
		"clean": {args: []string{"scan", "--json", "--file", example("hardened.yml")}},
		"live":  {docker: live, args: []string{"scan", "--json"}},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := run(t, tc.docker, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			var doc any
			if err := json.Unmarshal([]byte(out), &doc); err != nil {
				t.Fatal(err)
			}
			if err := validate(schema, schema, doc, "$"); err != nil {
				t.Fatalf("output does not match docs/json-schema.json: %v\n%s", err, out)
			}
		})
	}
}

// Live scans as root, through the fake read-only firewall, fill every firewall field and
// the warnings; they must match the schema too.
func TestJSONOutputWithFirewallRulesMatchesTheSchema(t *testing.T) {
	schema := loadSchema(t)
	withVariable := fakeDocker{services: append([]model.Service{{Name: "app", Source: model.SourceRuntime, Image: "nginx:1.27",
		Unparsed: []string{"${PORT}:80"}}}, open.services...)}
	for name, docker := range map[string]scan.Docker{"iptables": withVariable, "nftables": nftDocker{withVariable}} {
		t.Run(name, func(t *testing.T) {
			out, _ := runFirewall(t, docker, true, "scan", "--json")
			for _, want := range []string{`"rules": "read"`, `"iptables": "nf_tables"`, `"warnings"`} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %s, so the schema test would not cover it:\n%s", want, out)
				}
			}
			if name == "iptables" && !strings.Contains(out, `"docker_user_rules": 0`) || name == "nftables" && !strings.Contains(out, `"docker_backend": "nftables"`) {
				t.Fatalf("firewall fields missing:\n%s", out)
			}
			var doc any
			if err := json.Unmarshal([]byte(out), &doc); err != nil {
				t.Fatal(err)
			}
			if err := validate(schema, schema, doc, "$"); err != nil {
				t.Fatalf("output does not match docs/json-schema.json: %v\n%s", err, out)
			}
		})
	}
}

func TestSchemaValidatorRejectsUndocumentedFields(t *testing.T) {
	schema := loadSchema(t)
	bad := map[string]any{"host": "h", "at": "x", "score": 1.0, "grade": "A", "services": 0.0, "findings": []any{}, "surprise": true}
	if validate(schema, schema, bad, "$") == nil {
		t.Fatal("an undocumented field must fail, or the schema test proves nothing")
	}
	delete(bad, "surprise")
	bad["grade"] = "Z"
	if validate(schema, schema, bad, "$") == nil {
		t.Fatal("a value outside an enum must fail")
	}
}
