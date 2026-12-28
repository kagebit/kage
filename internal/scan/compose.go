// Package scan turns compose files and running containers into a report.
package scan

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

// Bounds on what the parser accepts (THREAT_MODEL T-T5).
const (
	MaxComposeBytes  = 1 << 20
	maxPortsPerEntry = 1024
	maxPortsPerFile  = 4096
)

var (
	lineRE      = regexp.MustCompile(`line \d+`)
	envKeyRE    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	plainRefRE  = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z0-9_]*$`)
	bracedRefRE = regexp.MustCompile(`^\$\{[A-Za-z_][A-Za-z0-9_]*(:?[-+?])?(.*)\}$`)
	// numberRefRE matches a variable that can only be standing for a number: no default, a
	// numeric default, or an error message.
	numberRefRE = regexp.MustCompile(`\$(?:\{[A-Za-z_][A-Za-z0-9_]*(?::?-([0-9]+)|:?\?[^}]*)?\}|[A-Za-z_][A-Za-z0-9_]*)`)
)

// isReference reports whether a value only points at a variable. ${VAR:-secret}
// carries a real default, so it is a value, not a reference.
func isReference(s string) bool {
	if plainRefRE.MatchString(s) {
		return true
	}
	m := bracedRefRE.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	return !strings.HasSuffix(m[1], "-") || m[2] == ""
}

func isTrue(v any) bool {
	s := strings.ToLower(str(v))
	return s == "true" || s == "yes" || s == "on"
}

// ParseCompose reads the subset of a compose file the rules need.
// It never reads .env files or the environment, so a variable is judged only by what the file says.
func ParseCompose(path string, data []byte) ([]model.Service, error) {
	if len(data) > MaxComposeBytes {
		return nil, fmt.Errorf("%s: larger than %d bytes", path, MaxComposeBytes)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		// Never pass the parser's message on: it quotes the file, and the file may be a secret.
		if line := lineRE.FindString(err.Error()); line != "" {
			return nil, fmt.Errorf("%s: not valid YAML (%s)", path, line)
		}
		return nil, fmt.Errorf("%s: not a compose file: the top level must be a mapping with services", path)
	}
	raw, ok := doc["services"].(map[string]any)
	if !ok || len(raw) == 0 {
		return nil, fmt.Errorf("%s: no services found", path)
	}
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]model.Service, 0, len(names))
	totalPorts := 0
	for _, name := range names {
		def, ok := raw[name].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: service %s is not a mapping", path, name)
		}
		svc := model.Service{
			Name: name, Source: model.SourceCompose, ComposeFile: path,
			Image:         str(def["image"]),
			Build:         def["build"] != nil,
			Privileged:    isTrue(def["privileged"]),
			NetworkMode:   str(def["network_mode"]),
			RestartPolicy: str(def["restart"]),
			MemoryLimit:   parseBytes(def["mem_limit"]),
			Mounts:        parseMounts(def["volumes"]),
		}
		svc.Env, svc.Unparsed = parseEnv(def["environment"])
		if svc.MemoryLimit == 0 {
			svc.MemoryLimit = parseBytes(dig(def, "deploy", "resources", "limits", "memory"))
		}
		if hc, ok := def["healthcheck"].(map[string]any); ok && !isTrue(hc["disable"]) {
			test, _ := hc["test"].([]any)
			svc.HasHealthcheck = len(test) == 0 || str(test[0]) != "NONE"
		}
		ports, _ := def["ports"].([]any)
		for _, p := range ports {
			parsed, err := ParsePort(p)
			if err != nil {
				if !strings.Contains(fmt.Sprint(p), "$") {
					return nil, fmt.Errorf("%s: service %s: %w", path, name, err)
				}
				if parsed = variablePorts(p); parsed == nil {
					// Who can reach it depends on the variable: report it instead of guessing.
					svc.Unparsed = append(svc.Unparsed, fmt.Sprint(p))
					continue
				}
			}
			svc.Ports = append(svc.Ports, parsed...)
			if totalPorts += len(parsed); totalPorts > maxPortsPerFile {
				return nil, fmt.Errorf("%s: more than %d published ports", path, maxPortsPerFile)
			}
		}
		out = append(out, svc)
	}
	return out, nil
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int:
		return strconv.Itoa(t)
	case bool, float64:
		return fmt.Sprint(t)
	}
	return ""
}

func dig(m map[string]any, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		next, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = next[k]
	}
	return cur
}

// parseBytes reads "256m", "1G" or a plain number of bytes. A value it cannot
// read still counts as a limit (1), because the rule only asks whether one is set.
func parseBytes(v any) int64 {
	s := strings.ToLower(strings.TrimSpace(str(v)))
	if s == "" {
		return 0
	}
	s = strings.TrimSuffix(s, "b")
	mult := int64(1)
	if n := len(s); n > 0 {
		switch s[n-1] {
		case 'k':
			mult, s = 1<<10, s[:n-1]
		case 'm':
			mult, s = 1<<20, s[:n-1]
		case 'g':
			mult, s = 1<<30, s[:n-1]
		}
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 1
	}
	if n <= 0 {
		return 0 // 0 and -1 mean "no limit"
	}
	return int64(n * float64(mult))
}

func envVar(key string, value any, present bool) model.EnvVar {
	s := str(value)
	return model.EnvVar{Key: key, HasValue: present && s != "", Reference: isReference(s), Switch: isSwitch(s)}
}

// parseEnv returns the variables it understood and a note for each entry it did not.
// The note never carries the entry's text: a malformed line may be a secret.
func parseEnv(v any) (out []model.EnvVar, odd []string) {
	switch env := v.(type) {
	case []any:
		for i, item := range env {
			key, value, hasValue := strings.Cut(str(item), "=")
			if !envKeyRE.MatchString(key) {
				odd = append(odd, fmt.Sprintf("environment entry %d", i+1))
				continue
			}
			out = append(out, envVar(key, value, hasValue))
		}
	case map[string]any:
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			if !envKeyRE.MatchString(k) {
				odd = append(odd, fmt.Sprintf("environment entry %d", i+1))
				continue
			}
			out = append(out, envVar(k, env[k], env[k] != nil))
		}
	}
	return out, odd
}

func parseMounts(v any) []model.Mount {
	list, _ := v.([]any)
	var out []model.Mount
	for _, item := range list {
		switch m := item.(type) {
		case string:
			parts := strings.Split(m, ":")
			if len(parts) < 2 {
				continue // anonymous volume: no source to judge
			}
			out = append(out, model.Mount{Source: parts[0], Target: parts[1], ReadOnly: len(parts) > 2 && strings.Contains(parts[2], "ro")})
		case map[string]any:
			out = append(out, model.Mount{Source: str(m["source"]), Target: str(m["target"]), ReadOnly: m["read_only"] == true})
		}
	}
	return out
}

// ParsePort reads one entry of `ports:` in short or long syntax. Ranges expand to one Port each.
func ParsePort(v any) ([]model.Port, error) {
	switch p := v.(type) {
	case int:
		return buildPorts("", "", strconv.Itoa(p), "tcp")
	case string:
		return parseShortPort(p)
	case map[string]any:
		if p["target"] == nil {
			return nil, errors.New("port needs a target")
		}
		proto := str(p["protocol"])
		if proto == "" {
			proto = "tcp"
		}
		return buildPorts(str(p["host_ip"]), str(p["published"]), str(p["target"]), proto)
	}
	return nil, fmt.Errorf("port %v: unsupported form", v)
}

func parseShortPort(s string) ([]model.Port, error) {
	ip, host, container, proto, err := splitShortPort(s)
	if err != nil {
		return nil, err
	}
	return buildPorts(ip, host, container, proto)
}

// variablePorts reads an entry whose variables only decide port numbers: Docker opens a
// port with no address to every interface whatever the number is. nil means the address
// or the container port is unknown.
func variablePorts(v any) []model.Port {
	// "${X}" becomes "var" and "${X:-8080}" becomes "var8080".
	mark := func(s string) string { return numberRefRE.ReplaceAllString(s, "var$1") }
	var ip, host, container, proto string
	switch p := v.(type) {
	case string:
		var err error
		if ip, host, container, proto, err = splitShortPort(mark(p)); err != nil {
			return nil
		}
	case map[string]any:
		ip, host, container, proto = str(p["host_ip"]), mark(str(p["published"])), mark(str(p["target"])), str(p["protocol"])
		if proto == "" {
			proto = "tcp"
		}
	}
	host, hostVar := strings.CutPrefix(host, "var")
	container, containerVar := strings.CutPrefix(container, "var")
	if !hostVar && !containerVar {
		return nil
	}
	ports, err := buildPorts(ip, host, container, proto)
	if err != nil {
		return nil
	}
	for i := range ports {
		ports[i].FromVariable = true
	}
	return ports
}

func splitShortPort(s string) (ip, host, container, proto string, err error) {
	spec, proto, hasProto := strings.Cut(s, "/")
	if !hasProto {
		proto = "tcp"
	}
	if strings.HasPrefix(spec, "[") { // [::1]:80:80
		end := strings.Index(spec, "]")
		if end < 0 || !strings.HasPrefix(spec[end+1:], ":") {
			return "", "", "", "", fmt.Errorf("port %q: bad IPv6 address", s)
		}
		ip, spec = spec[1:end], spec[end+2:]
	}
	parts := strings.Split(spec, ":")
	switch {
	case len(parts) == 1:
		return ip, "", parts[0], proto, nil
	case len(parts) == 2:
		return ip, parts[0], parts[1], proto, nil
	case len(parts) == 3 && ip == "":
		return parts[0], parts[1], parts[2], proto, nil
	}
	return "", "", "", "", fmt.Errorf("port %q: too many parts", s)
}

func parseRange(s string) (first, last int, err error) {
	a, b, isRange := strings.Cut(s, "-")
	if first, err = strconv.Atoi(a); err != nil {
		return 0, 0, fmt.Errorf("port %q is not a number", s)
	}
	last = first
	if isRange {
		if last, err = strconv.Atoi(b); err != nil {
			return 0, 0, fmt.Errorf("port %q is not a number", s)
		}
	}
	if first < 1 || last > 65535 || last < first {
		return 0, 0, fmt.Errorf("port %q is out of range", s)
	}
	return first, last, nil
}

func exposure(ip string) (model.Exposure, error) {
	if ip == "" {
		return model.ExposureAll, nil
	}
	addr, err := netip.ParseAddr(ip)
	switch {
	case err != nil:
		return "", fmt.Errorf("host address %q is not an IP", ip)
	case addr.IsUnspecified():
		return model.ExposureAll, nil
	case addr.IsLoopback():
		return model.ExposureLoopback, nil
	}
	return model.ExposureSpecific, nil
}

func buildPorts(ip, host, container, proto string) ([]model.Port, error) {
	exp, err := exposure(ip)
	if err != nil {
		return nil, err
	}
	cFirst, cLast, err := parseRange(container)
	if err != nil {
		return nil, err
	}
	if cLast-cFirst >= maxPortsPerEntry {
		return nil, fmt.Errorf("port range %s is larger than %d ports", container, maxPortsPerEntry)
	}
	hFirst := 0
	if host != "" {
		var hLast int
		if hFirst, hLast, err = parseRange(host); err != nil {
			return nil, err
		}
		if hLast-hFirst >= maxPortsPerEntry {
			return nil, fmt.Errorf("port range %s is larger than %d ports", host, maxPortsPerEntry)
		}
		if cLast == cFirst { // a host range onto one container port
			out := make([]model.Port, 0, hLast-hFirst+1)
			for hp := hFirst; hp <= hLast; hp++ {
				out = append(out, model.Port{HostIP: ip, HostPort: uint16(hp), ContainerPort: uint16(cFirst), Proto: proto, Exposure: exp})
			}
			return out, nil
		}
		if hLast-hFirst != cLast-cFirst {
			return nil, fmt.Errorf("port ranges %s and %s differ in length", host, container)
		}
	}
	out := make([]model.Port, 0, cLast-cFirst+1)
	for i := 0; i <= cLast-cFirst; i++ {
		hp := 0
		if host != "" {
			hp = hFirst + i
		}
		out = append(out, model.Port{HostIP: ip, HostPort: uint16(hp), ContainerPort: uint16(cFirst + i), Proto: proto, Exposure: exp})
	}
	return out, nil
}

// switchValues is R6 ignore_values from the embedded rules.yaml. If the file
// does not load the list is empty: R6 reports more, never less (kage then exits on rules.Default).
var switchValues = defaultSwitchValues()

func defaultSwitchValues() []string {
	set, err := rules.Default()
	if err != nil {
		return nil
	}
	return set.SwitchValues()
}

// isSwitch reports a value that turns something on or off, such as
// MARIADB_RANDOM_ROOT_PASSWORD: "1". It is a setting, never a secret.
func isSwitch(s string) bool {
	s = strings.TrimSpace(s)
	return slices.ContainsFunc(switchValues, func(v string) bool { return strings.EqualFold(s, strings.TrimSpace(v)) })
}
