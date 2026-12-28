// Package rules loads rules.yaml and runs its checks over services.
// A rule is a check implemented here plus the data in the YAML file.
package rules

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/kagebit/kage/internal/model"
	rulesyaml "github.com/kagebit/kage/rules"
)

type Params struct {
	Exposure         []string `yaml:"exposure"`
	Ports            []int    `yaml:"ports"`
	Paths            []string `yaml:"paths"`
	ExcludeRule      string   `yaml:"exclude_rule"`
	WebPorts         []int    `yaml:"web_ports"`
	KeyPatterns      []string `yaml:"key_patterns"`
	IgnoreSuffixes   []string `yaml:"ignore_suffixes"`
	IgnoreValues     []string `yaml:"ignore_values"`
	Tags             []string `yaml:"tags"`
	MissingTagCounts bool     `yaml:"missing_tag_counts"`
	SkipBuildOnly    bool     `yaml:"skip_build_only"`
	Accepted         []string `yaml:"accepted"`
}

type Rule struct {
	ID        string            `yaml:"id"`
	Check     string            `yaml:"check"`
	Severity  string            `yaml:"severity"`
	AppliesTo []string          `yaml:"applies_to"`
	Params    Params            `yaml:"params"`
	Title     map[string]string `yaml:"title"`
	Why       map[string]string `yaml:"why"`
	Fix       map[string]string `yaml:"fix"`
	Autofix   string            `yaml:"autofix"`
}

type Set struct {
	SchemaVersion int            `yaml:"schema_version"`
	Severities    map[string]int `yaml:"severities"`
	Scoring       struct {
		Start       int            `yaml:"start"`
		OncePerRule []string       `yaml:"once_per_rule"`
		Grades      map[string]int `yaml:"grades"`
	} `yaml:"scoring"`
	Rules []Rule `yaml:"rules"`
}

type check func(s *Set, r Rule, svc model.Service) []model.Finding

var checks = map[string]check{
	"db_port_published":     checkDBPort,
	"docker_socket_mounted": checkSocket,
	"privileged":            checkPrivileged,
	"port_published":        checkPort,
	"host_network":          checkHostNetwork,
	"plaintext_secret":      checkSecret,
	"image_tag_latest":      checkLatest,
	"no_memory_limit":       checkMemory,
	"no_healthcheck":        checkHealth,
	"no_restart_policy":     checkRestart,
}

// Default loads the rule set embedded in the binary.
func Default() (*Set, error) { return Load(rulesyaml.YAML) }

// Load parses and validates a rule file. A file that loads is safe to evaluate.
func Load(data []byte) (*Set, error) {
	var s Set
	if err := yaml.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	if s.SchemaVersion != 1 {
		return nil, fmt.Errorf("rules: schema_version %d is not supported", s.SchemaVersion)
	}
	seen := map[string]bool{}
	for _, r := range s.Rules {
		if seen[r.ID] {
			return nil, fmt.Errorf("rules: duplicate id %s", r.ID)
		}
		seen[r.ID] = true
		if _, ok := checks[r.Check]; !ok {
			return nil, fmt.Errorf("rules: %s uses unknown check %q", r.ID, r.Check)
		}
		if _, ok := s.Severities[r.Severity]; !ok {
			return nil, fmt.Errorf("rules: %s uses unknown severity %q", r.ID, r.Severity)
		}
		for name, text := range map[string]map[string]string{"title": r.Title, "why": r.Why, "fix": r.Fix} {
			if text["en"] == "" || text["es"] == "" {
				return nil, fmt.Errorf("rules: %s needs %s in en and es", r.ID, name)
			}
		}
	}
	for _, r := range s.Rules {
		if len(r.AppliesTo) == 0 {
			return nil, fmt.Errorf("rules: %s applies to nothing", r.ID)
		}
		for _, src := range r.AppliesTo {
			if src != string(model.SourceCompose) && src != string(model.SourceRuntime) {
				return nil, fmt.Errorf("rules: %s applies to unknown source %q", r.ID, src)
			}
		}
		if r.Params.ExcludeRule != "" && !seen[r.Params.ExcludeRule] {
			return nil, fmt.Errorf("rules: %s excludes unknown rule %s", r.ID, r.Params.ExcludeRule)
		}
	}
	return &s, nil
}

// SwitchValues returns ignore_values of the plaintext_secret rule: values that are
// settings, not secrets. The parser matches them trimmed and case-insensitive.
func (s *Set) SwitchValues() []string {
	for _, r := range s.Rules {
		if r.Check == "plaintext_secret" {
			return r.Params.IgnoreValues
		}
	}
	return nil
}

func (s *Set) rule(id string) (Rule, bool) {
	for _, r := range s.Rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// Evaluate runs every applicable rule and returns findings sorted by severity, service and rule.
func (s *Set) Evaluate(services []model.Service) []model.Finding {
	var out []model.Finding
	for _, svc := range services {
		for _, r := range s.Rules {
			if !slices.Contains(r.AppliesTo, string(svc.Source)) {
				continue
			}
			for _, f := range checks[r.Check](s, r, svc) {
				f.RuleID, f.Severity, f.Autofix = r.ID, r.Severity, r.Autofix
				f.Service, f.Source, f.ComposeFile = svc.Name, svc.Source, svc.ComposeFile
				f.Container = svc.Container
				out = append(out, f)
			}
		}
	}
	s.Sort(out)
	return out
}

// Sort orders findings by severity, then service, then rule number.
func (s *Set) Sort(out []model.Finding) {
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if pa, pb := s.Severities[a.Severity], s.Severities[b.Severity]; pa != pb {
			return pa > pb
		}
		if a.Service != b.Service {
			return a.Service < b.Service
		}
		return ruleNumber(a.RuleID) < ruleNumber(b.RuleID)
	})
}

func ruleNumber(id string) int {
	n, _ := strconv.Atoi(strings.TrimLeft(id, "R"))
	return n
}

// Penalty adds up what the findings cost. Allowed findings cost nothing, and a severity in
// scoring.once_per_rule costs once per rule, however many services repeat it.
func (s *Set) Penalty(findings []model.Finding) int {
	total := 0
	counted := map[string]bool{}
	for _, f := range findings {
		if f.Allowed || counted[f.RuleID] {
			continue
		}
		counted[f.RuleID] = slices.Contains(s.Scoring.OncePerRule, f.Severity)
		total += s.Severities[f.Severity]
	}
	return total
}

// Score subtracts the penalty from the start, floors at zero and maps to a grade.
func (s *Set) Score(findings []model.Finding) (int, string) {
	score := max(s.Scoring.Start-s.Penalty(findings), 0)
	grade, best := "F", -1
	for g, minimum := range s.Scoring.Grades {
		if score >= minimum && minimum > best {
			grade, best = g, minimum
		}
	}
	return score, grade
}

// Text returns a rule's title, why or fix in the given language (English if missing),
// with {placeholders} filled from vars.
func (s *Set) Text(ruleID, field, lang string, vars map[string]string) string {
	r, ok := s.rule(ruleID)
	if !ok {
		return ""
	}
	texts := map[string]map[string]string{"title": r.Title, "why": r.Why, "fix": r.Fix}[field]
	text := texts[lang]
	if text == "" {
		text = texts["en"]
	}
	for k, v := range vars {
		text = strings.ReplaceAll(text, "{"+k+"}", v)
	}
	return text
}

func portVars(p model.Port) map[string]string {
	host := p.HostPort
	if host == 0 {
		host = p.ContainerPort
	}
	return map[string]string{"host_port": strconv.Itoa(int(host)), "container_port": strconv.Itoa(int(p.ContainerPort))}
}

func isDBPort(r Rule, p model.Port) bool {
	return slices.Contains(r.Params.Exposure, string(p.Exposure)) &&
		(slices.Contains(r.Params.Ports, int(p.ContainerPort)) || slices.Contains(r.Params.Ports, int(p.HostPort)))
}

func checkDBPort(_ *Set, r Rule, svc model.Service) []model.Finding {
	var out []model.Finding
	for _, p := range svc.Ports {
		if isDBPort(r, p) {
			out = append(out, model.Finding{Port: &p, Vars: portVars(p)})
		}
	}
	return out
}

func checkPort(s *Set, r Rule, svc model.Service) []model.Finding {
	excluded, hasExcluded := s.rule(r.Params.ExcludeRule)
	var out []model.Finding
	for _, p := range svc.Ports {
		if !slices.Contains(r.Params.Exposure, string(p.Exposure)) ||
			(hasExcluded && isDBPort(excluded, p)) ||
			(p.HostPort != 0 && slices.Contains(r.Params.WebPorts, int(p.HostPort))) {
			continue
		}
		out = append(out, model.Finding{Port: &p, Vars: portVars(p)})
	}
	return out
}

func checkSocket(_ *Set, r Rule, svc model.Service) []model.Finding {
	for _, m := range svc.Mounts {
		// Any spelling of the socket, a rootless one, or one behind a variable default.
		if strings.Contains(m.Source, "docker.sock") {
			return []model.Finding{{}}
		}
		if !strings.HasPrefix(m.Source, "/") {
			continue // a named volume or a relative path
		}
		// Mounting a parent directory (/, /run, /var/run) hands over the socket too.
		parent := strings.TrimSuffix(path.Clean(m.Source), "/") + "/"
		if slices.ContainsFunc(r.Params.Paths, func(p string) bool { return strings.HasPrefix(p, parent) }) {
			return []model.Finding{{}}
		}
	}
	return nil
}

func when(cond bool) []model.Finding {
	if cond {
		return []model.Finding{{}}
	}
	return nil
}

func checkPrivileged(_ *Set, _ Rule, svc model.Service) []model.Finding { return when(svc.Privileged) }

func checkHostNetwork(_ *Set, _ Rule, svc model.Service) []model.Finding {
	return when(svc.NetworkMode == "host")
}

func checkMemory(_ *Set, _ Rule, svc model.Service) []model.Finding {
	return when(svc.MemoryLimit == 0)
}

func checkHealth(_ *Set, _ Rule, svc model.Service) []model.Finding { return when(!svc.HasHealthcheck) }

func checkRestart(_ *Set, r Rule, svc model.Service) []model.Finding {
	policy, _, _ := strings.Cut(svc.RestartPolicy, ":") // on-failure:3
	return when(!slices.Contains(r.Params.Accepted, policy))
}

func checkSecret(_ *Set, r Rule, svc model.Service) []model.Finding {
	var out []model.Finding
	for _, e := range svc.Env {
		key := strings.ToUpper(e.Key)
		if !e.HasValue || e.Reference || e.Switch || !containsAny(key, r.Params.KeyPatterns) || hasAnySuffix(key, r.Params.IgnoreSuffixes) {
			continue
		}
		out = append(out, model.Finding{Vars: map[string]string{"key": e.Key}})
	}
	return out
}

func containsAny(s string, subs []string) bool {
	return slices.ContainsFunc(subs, func(sub string) bool { return strings.Contains(s, sub) })
}

func hasAnySuffix(s string, suffixes []string) bool {
	return slices.ContainsFunc(suffixes, func(suf string) bool { return strings.HasSuffix(s, suf) })
}

func checkLatest(_ *Set, r Rule, svc model.Service) []model.Finding {
	if svc.Image == "" || strings.ContainsAny(svc.Image, "@$") { // nothing to judge, pinned by digest, or set by a variable
		return nil
	}
	name := svc.Image[strings.LastIndex(svc.Image, "/")+1:] // a colon before the last slash is a registry port
	_, tag, hasTag := strings.Cut(name, ":")
	if (!hasTag && r.Params.MissingTagCounts) || (hasTag && slices.Contains(r.Params.Tags, tag)) {
		return []model.Finding{{Vars: map[string]string{"image": strings.TrimSuffix(svc.Image, ":"+tag)}}}
	}
	return nil
}
