// Package ui prints reports: a readable one for people and JSON for scripts.
package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

type Options struct {
	JSON    bool
	NoColor bool
	Lang    string // "en" or "es"
}

// Brand colours (see _hq/BRAND.md).
var (
	scarf = lipgloss.Color("#FF3B5C")
	warn  = lipgloss.Color("#F5B700")
	safe  = lipgloss.Color("#22C55E")
	kage  = lipgloss.Color("#A99BFF")
	muted = lipgloss.Color("#8A8A99")
)

var words = map[string]map[string]string{
	"en": {
		"services": "services", "grade": "Grade", "clean": "Every door is closed. Nothing to report.",
		"allowed":  "marked as intended",
		"unparsed": "could not read this port (it uses a variable); check it by hand:", "fw_unknown": "kage could not read the firewall configuration.",
		"fw_bypass": "UFW is active, but Docker publishes past it:", "fw_ok": "UFW is active and no published port gets past it.",
		"fw_off": "UFW is installed but not enabled.", "fw_none": "No UFW found on this host.",
		"fw_backend": "No UFW; the firewall is %s.",
		"distro":     model.UnsupportedDistro,
		"rules_root": "kage cannot read the live rules without root (CAP_NET_ADMIN). To see them: sudo kagectl scan (if sudo says \"command not found\", first run: sudo install -m 0755 ~/.local/bin/kagectl /usr/local/bin/kagectl)",
		"rules_du":   "DOCKER-USER has %d rule(s) of your own.",
		"rules_nft":  "nftables ruleset read. Docker runs on its nftables backend, which has no DOCKER-USER chain.",
		"rules_fail": "kage could not list the rules (is there a DOCKER-USER chain?).",
		"fw_why": "Why: Docker rewrites the destination of a published port in PREROUTING (nat table), so the packet goes through FORWARD, not INPUT. " +
			"UFW and most INPUT rules never see it, and Docker adds its own accept rules. Your own rules belong in the DOCKER-USER chain: " + dockerDocs,
	},
	"es": {
		"services": "servicios", "grade": "Nota", "clean": "Todas las puertas están cerradas. Nada que contar.",
		"allowed":  "marcado(s) como intencionado(s)",
		"unparsed": "no pude leer este puerto (usa una variable); revísalo a mano:", "fw_unknown": "kage no pudo leer la configuración del firewall.",
		"fw_bypass": "UFW está activo, pero Docker publica saltándoselo:", "fw_ok": "UFW está activo y ningún puerto publicado se lo salta.",
		"fw_off": "UFW está instalado pero no activado.", "fw_none": "No hay UFW en este host.",
		"fw_backend": "Sin UFW; el firewall es %s.",
		"distro":     "kage solo entiende UFW en Debian y Ubuntu",
		"rules_root": "kage no puede leer las reglas en vivo sin root (CAP_NET_ADMIN). Para verlas: sudo kagectl scan (si sudo dice \"command not found\", antes: sudo install -m 0755 ~/.local/bin/kagectl /usr/local/bin/kagectl)",
		"rules_du":   "DOCKER-USER tiene %d regla(s) tuya(s).",
		"rules_nft":  "Leído el ruleset de nftables. Docker usa su backend nftables, que no tiene cadena DOCKER-USER.",
		"rules_fail": "kage no pudo listar las reglas (¿existe la cadena DOCKER-USER?).",
		"fw_why": "Por qué: Docker reescribe el destino de un puerto publicado en PREROUTING (tabla nat), así que el paquete pasa por FORWARD, no por INPUT. " +
			"UFW y la mayoría de reglas de INPUT nunca lo ven, y Docker añade sus propias reglas de aceptación. Tus reglas van en la cadena DOCKER-USER: " + dockerDocs,
	},
}

const dockerDocs = "https://docs.docker.com/engine/network/packet-filtering-firewalls/"

var backendNames = map[string]string{"iptables-nft": "iptables (nf_tables)", "iptables-legacy": "iptables (legacy)", "nftables": "nftables"}

var badges = map[string]string{"critical": "CRIT", "high": "HIGH", "medium": "MED ", "low": "LOW "}

// Writer wraps w so colours are dropped when asked, or when w is not a terminal.
func Writer(w io.Writer, noColor bool) io.Writer {
	profile := colorprofile.NoTTY
	if !noColor {
		profile = colorprofile.Detect(w, os.Environ())
	}
	return &colorprofile.Writer{Forward: w, Profile: profile}
}

func Render(w io.Writer, r model.Report, set *rules.Set, o Options) error {
	if o.JSON {
		return renderJSON(w, r, set, o.Lang)
	}
	t := words[o.Lang]
	if t == nil {
		t = words["en"]
	}
	out := Writer(w, o.NoColor)
	bold := lipgloss.NewStyle().Bold(true)
	dim := lipgloss.NewStyle().Foreground(muted)

	fmt.Fprintf(out, "%s %s\n", bold.Foreground(kage).Render("kage"), dim.Render(fmt.Sprintf("· %s · %d %s", clean(r.Host), len(r.Services), t["services"])))
	fmt.Fprintf(out, "%s %s  %s\n\n", t["grade"], bold.Foreground(gradeColor(r.Grade)).Render(r.Grade), dim.Render(strconv.Itoa(r.Score)+"/100"))

	// One block per rule: the title once, then every service it found.
	var order []string
	groups := map[string][]model.Finding{}
	allowed := 0
	for _, f := range r.Findings {
		if f.Allowed {
			allowed++
			continue
		}
		if _, seen := groups[f.RuleID]; !seen {
			order = append(order, f.RuleID)
		}
		groups[f.RuleID] = append(groups[f.RuleID], f)
	}
	unparsed := 0
	for _, svc := range r.Services {
		for _, spec := range svc.Unparsed {
			unparsed++
			fmt.Fprintf(out, " %s  %s %s %s\n", bold.Foreground(warn).Render("?   "), clean(svc.Name), dim.Render(t["unparsed"]), clean(spec))
		}
	}
	if len(order) == 0 && allowed == 0 && unparsed == 0 {
		fmt.Fprintf(out, "%s\n", lipgloss.NewStyle().Foreground(safe).Render(t["clean"]))
	}
	repeated := repeatedNames(r.Services)
	const indent = "           "
	for _, id := range order {
		fs := groups[id]
		first := fs[0]
		first.Vars = cleanVars(first.Vars)
		badge := bold.Foreground(severityColor(first.Severity)).Render(badges[first.Severity])
		fmt.Fprintf(out, " %s  %-3s %s\n", badge, id, bold.Render(set.Text(id, "title", o.Lang, first.Vars)))
		targets := make([]string, len(fs))
		for i, f := range fs {
			if repeated[f.Service] && f.Container != "" {
				f.Service = f.Container // "yema · yema · yema" says nothing
			}
			targets[i] = target(f)
		}
		fmt.Fprintf(out, "%s%s\n", indent, strings.Join(targets, " · "))
		fmt.Fprintf(out, "%s%s\n", indent, dim.Render(set.Text(id, "why", o.Lang, first.Vars)))
		fmt.Fprintf(out, "%s%s\n\n", indent, set.Text(id, "fix", o.Lang, first.Vars))
	}
	if allowed > 0 {
		fmt.Fprintf(out, "%s\n", dim.Render(fmt.Sprintf("%d %s", allowed, t["allowed"])))
	}
	if fw := r.Firewall; fw != nil {
		backend, rulesLine, why := FirewallText(fw, o.Lang)
		fmt.Fprintf(out, "%s\n", backend)
		if rulesLine != "" {
			fmt.Fprintf(out, "%s\n", rulesLine)
		}
		if fw.Unsupported != "" {
			fmt.Fprintf(out, "%s\n", dim.Render(clean(Unsupported(fw, o.Lang))))
		}
		if anyExposed(r.Services) {
			fmt.Fprintf(out, "%s\n", dim.Render(why))
		}
	}
	return nil
}

// FirewallText says, in lang, which firewall runs, what kage could read of its rules
// ("" when it did not try) and why Docker's published ports get past INPUT rules.
func FirewallText(fw *model.FirewallStatus, lang string) (backend, rulesLine, why string) {
	t := words[lang]
	if t == nil {
		t = words["en"]
	}
	switch fw.Rules {
	case "needs_root":
		rulesLine = t["rules_root"]
	case "failed":
		rulesLine = t["rules_fail"]
	case "read":
		if fw.DockerBackend == "nftables" || fw.IPTables == "" && fw.Backend == "nftables" {
			rulesLine = t["rules_nft"]
		} else if fw.DockerUserRules != nil {
			rulesLine = fmt.Sprintf(t["rules_du"], *fw.DockerUserRules)
		}
	}
	return firewallLine(fw, t), rulesLine, t["fw_why"]
}

// Unsupported is fw's warning in lang; other errors are passed through as they came.
func Unsupported(fw *model.FirewallStatus, lang string) string {
	if t := words[lang]; t != nil && fw.Unsupported == model.UnsupportedDistro {
		return t["distro"]
	}
	return fw.Unsupported
}

func repeatedNames(services []model.Service) map[string]bool {
	seen, repeated := map[string]bool{}, map[string]bool{}
	for _, svc := range services {
		repeated[svc.Name] = seen[svc.Name] || repeated[svc.Name]
		seen[svc.Name] = true
	}
	return repeated
}

func anyExposed(services []model.Service) bool {
	for _, svc := range services {
		for _, p := range svc.Ports {
			if p.Exposure != model.ExposureLoopback {
				return true
			}
		}
	}
	return false
}

// clean drops control characters: service names and keys come from files and labels
// other people wrote, and must not be able to drive the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) { // C0, C1 and bidi/format characters
			return -1
		}
		return r
	}, s)
}

func cleanVars(vars map[string]string) map[string]string {
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		out[k] = clean(v)
	}
	return out
}

func shownPort(p model.Port) int {
	if p.HostPort != 0 {
		return int(p.HostPort)
	}
	return int(p.ContainerPort) // Docker picks the host port
}

func target(f model.Finding) string {
	switch {
	case f.Port != nil:
		return fmt.Sprintf("%s :%d", clean(f.Service), shownPort(*f.Port))
	case f.Vars["key"] != "":
		return clean(f.Service) + " " + clean(f.Vars["key"])
	}
	return clean(f.Service)
}

func firewallLine(fw *model.FirewallStatus, t map[string]string) string {
	switch {
	case fw.Backend == "unknown":
		return t["fw_unknown"]
	case backendNames[fw.Backend] != "":
		return fmt.Sprintf(t["fw_backend"], backendNames[fw.Backend])
	case fw.Backend != "ufw":
		return t["fw_none"]
	case !fw.UFWActive:
		return t["fw_off"]
	case len(fw.Bypassed) == 0:
		return t["fw_ok"]
	}
	ports := make([]string, len(fw.Bypassed))
	for i, p := range fw.Bypassed {
		ports[i] = strconv.Itoa(shownPort(p))
	}
	return t["fw_bypass"] + " " + strings.Join(ports, ", ")
}

func severityColor(sev string) interface{ RGBA() (r, g, b, a uint32) } {
	switch sev {
	case "critical":
		return scarf
	case "high":
		return warn
	case "medium":
		return kage
	}
	return muted
}

func gradeColor(grade string) interface{ RGBA() (r, g, b, a uint32) } {
	switch grade {
	case "A", "B":
		return safe
	case "C", "D":
		return warn
	}
	return scarf
}

type jsonFinding struct {
	model.Finding
	Title string `json:"title"`
	Why   string `json:"why"`
	Fix   string `json:"fix"`
}

func renderJSON(w io.Writer, r model.Report, set *rules.Set, lang string) error {
	findings := make([]jsonFinding, len(r.Findings))
	for i, f := range r.Findings {
		findings[i] = jsonFinding{
			Finding: f,
			Title:   set.Text(f.RuleID, "title", lang, f.Vars),
			Why:     set.Text(f.RuleID, "why", lang, f.Vars),
			Fix:     set.Text(f.RuleID, "fix", lang, f.Vars),
		}
	}
	var warnings []string
	for _, svc := range r.Services {
		for _, spec := range svc.Unparsed {
			warnings = append(warnings, fmt.Sprintf("%s: could not read port %q", svc.Name, spec))
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(struct {
		Host     string                `json:"host"`
		At       time.Time             `json:"at"`
		Score    int                   `json:"score"`
		Grade    string                `json:"grade"`
		Services int                   `json:"services"`
		Findings []jsonFinding         `json:"findings"`
		Warnings []string              `json:"warnings,omitempty"`
		Firewall *model.FirewallStatus `json:"firewall,omitempty"`
	}{r.Host, r.At, r.Score, r.Grade, len(r.Services), findings, warnings, r.Firewall})
}
