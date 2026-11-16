package actions

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const maxComposeBytes = 1 << 20

// Change is one line of a compose file before and after the patch (1-based line).
type Change struct {
	Line   int
	Before string
	After  string
}

// BindLoopback binds published ports of the given services to 127.0.0.1. It edits the
// text in place, line by line, so comments, quotes and indentation stay as they were;
// the YAML tree is only used to find where each port is. Ports set with variables,
// already bound to an address, or not in the request are left alone.
func BindLoopback(data []byte, ports map[string][]uint16) ([]byte, []Change, error) {
	if len(data) > maxComposeBytes {
		return nil, nil, fmt.Errorf("compose file larger than %d bytes", maxComposeBytes)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, nil, errors.New("not valid YAML") // never quote the file
	}
	lines := strings.Split(string(data), "\n")
	var edits []edit
	services := mapValue(root(&doc), "services")
	for name, want := range ports {
		seq := mapValue(mapValue(services, name), "ports")
		if seq == nil || seq.Kind != yaml.SequenceNode {
			continue
		}
		for _, item := range seq.Content {
			switch item.Kind {
			case yaml.ScalarNode:
				// Tagged, literal and folded scalars are not rewritten: their text is not where
				// the value starts.
				if item.Style&(yaml.TaggedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 || item.Line < 1 || item.Line > len(lines) {
					continue
				}
				host, everyIP, ok := shortHostPort(item.Value)
				if !ok || !wanted(want, host) {
					continue
				}
				col := byteCol(lines[item.Line-1], item.Column) // yaml.v3 counts runes
				if item.Style == yaml.DoubleQuotedStyle || item.Style == yaml.SingleQuotedStyle {
					col++
				}
				e := edit{line: item.Line, col: col, insert: "127.0.0.1:"}
				if everyIP {
					e = edit{line: item.Line, col: col, insert: "127.0.0.1", cut: len(everyIPPrefix(item.Value))}
				}
				edits = append(edits, e)
			case yaml.MappingNode:
				if item.Style&yaml.FlowStyle != 0 || mapValue(item, "host_ip") != nil {
					continue // a flow mapping cannot take a new line; bind it by hand
				}
				pub := mapValue(item, "published")
				if pub == nil {
					continue
				}
				if n, err := strconv.ParseUint(strings.TrimSpace(pub.Value), 10, 16); err == nil && wanted(want, uint16(n)) {
					first := item.Content[0]
					indent := strings.Repeat(" ", first.Column-1)
					edits = append(edits, edit{line: first.Line, newLine: indent + "host_ip: 127.0.0.1"})
				}
			}
		}
	}
	if len(edits) == 0 {
		return data, nil, nil
	}
	out, changes, err := apply(lines, edits)
	if err != nil {
		return nil, nil, err
	}
	// Check the result: valid YAML, and none of the requested ports still open.
	var check yaml.Node
	if err := yaml.Unmarshal(out, &check); err != nil {
		return nil, nil, errors.New("the change would not be valid YAML; bind the ports by hand")
	}
	if _, again, _ := BindLoopback(out, ports); len(again) > 0 {
		return nil, nil, errors.New("the change did not bind every port; bind them by hand")
	}
	return out, changes, nil
}

// byteCol turns yaml.v3's 1-based rune column into a 0-based byte offset in line.
func byteCol(line string, runeCol int) int {
	n := 0
	for i := range line {
		if n == runeCol-1 {
			return i
		}
		n++
	}
	return len(line)
}

func everyIPPrefix(v string) string {
	for _, p := range []string{"0.0.0.0:", "[::]:"} {
		if strings.HasPrefix(v, p) {
			return strings.TrimSuffix(p, ":")
		}
	}
	return ""
}

type edit struct {
	line    int    // 1-based
	col     int    // 0-based byte column for an insert in that line
	cut     int    // bytes removed at col before inserting (0.0.0.0 -> 127.0.0.1)
	insert  string // text inserted at col
	newLine string // or: a whole line added after line
}

func apply(lines []string, edits []edit) ([]byte, []Change, error) {
	var changes []Change
	added := map[int][]string{}
	for _, e := range edits {
		i := e.line - 1
		if i < 0 || i >= len(lines) {
			return nil, nil, errors.New("position outside the file")
		}
		if e.newLine != "" {
			nl := e.newLine
			if strings.HasSuffix(lines[i], "\r") {
				nl += "\r" // keep CRLF files CRLF
			}
			added[i] = append(added[i], nl)
			changes = append(changes, Change{Line: e.line + 1, After: e.newLine})
			continue
		}
		if e.col+e.cut > len(lines[i]) {
			return nil, nil, errors.New("position outside the line")
		}
		before := lines[i]
		lines[i] = lines[i][:e.col] + e.insert + lines[i][e.col+e.cut:]
		changes = append(changes, Change{Line: e.line, Before: before, After: lines[i]})
	}
	var out []string
	for i, l := range lines {
		out = append(out, l)
		out = append(out, added[i]...)
	}
	return []byte(strings.Join(out, "\n")), changes, nil
}

// shortHostPort returns the host port of a short-syntax entry open to every interface:
// "3306:3306", "8443:443/tcp", or an explicit "0.0.0.0:3306:3306" (everyIP). Ranges,
// variables and entries bound to another address are skipped.
func shortHostPort(v string) (port uint16, everyIP bool, ok bool) {
	spec, _, _ := strings.Cut(v, "/")
	if p := everyIPPrefix(spec); p != "" {
		spec, everyIP = strings.TrimPrefix(spec, p+":"), true
	}
	parts := strings.Split(spec, ":")
	if len(parts) != 2 || strings.ContainsAny(spec, "${}-[]") {
		return 0, false, false
	}
	n, err := strconv.ParseUint(parts[0], 10, 16)
	return uint16(n), everyIP, err == nil && n > 0
}

func wanted(list []uint16, p uint16) bool {
	for _, w := range list {
		if w == p {
			return true
		}
	}
	return false
}

func root(doc *yaml.Node) *yaml.Node {
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0]
	}
	return doc
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// Diff renders changes for the terminal or a Telegram message.
func Diff(name string, changes []Change) string {
	var b strings.Builder
	for _, c := range changes {
		fmt.Fprintf(&b, "%s:%d\n", name, c.Line)
		if c.Before != "" {
			fmt.Fprintf(&b, "-%s\n", c.Before)
		}
		fmt.Fprintf(&b, "+%s\n", c.After)
	}
	return b.String()
}
