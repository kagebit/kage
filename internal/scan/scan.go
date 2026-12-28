package scan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
)

// ErrNoDocker means a live scan was asked for and the Docker daemon could not be reached.
var ErrNoDocker = errors.New("docker is not reachable")

type Docker interface {
	Ping(ctx context.Context) error
	ListServices(ctx context.Context) ([]model.Service, error)
}

type Firewall interface {
	Status(ctx context.Context, published []model.Port) (model.FirewallStatus, error)
}

// Scanner builds reports. Docker and Firewall may be nil; static scans need neither.
type Scanner struct {
	Rules    *rules.Set
	Docker   Docker
	Firewall Firewall
	ReadFile func(string) ([]byte, error)
	Now      func() time.Time
	Host     string
	Allow    []model.AllowEntry
}

// Files scans compose files without touching Docker, the firewall or the network.
func (s Scanner) Files(paths ...string) (model.Report, error) {
	var services []model.Service
	for _, path := range paths {
		data, err := s.ReadFile(path)
		if err != nil {
			return model.Report{}, err
		}
		// The absolute path is what an allowlist entry names, whatever the user typed.
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
			if real, err := filepath.EvalSymlinks(abs); err == nil {
				path = real
			}
		}
		parsed, err := ParseCompose(path, data)
		if err != nil {
			return model.Report{}, err
		}
		services = append(services, parsed...)
	}
	return s.report(services, s.Rules.Evaluate(services), nil), nil
}

// Live scans running containers. Rules that only make sense on a compose file
// (plain-text secrets) are evaluated on the file each container was started from.
func (s Scanner) Live(ctx context.Context) (model.Report, error) {
	if s.Docker == nil {
		return model.Report{}, ErrNoDocker
	}
	if err := s.Docker.Ping(ctx); err != nil {
		return model.Report{}, fmt.Errorf("%w: %v", ErrNoDocker, err)
	}
	services, err := s.Docker.ListServices(ctx)
	if err != nil {
		return model.Report{}, err
	}
	for i := range services {
		VerifyCompose(&services[i], s.ReadFile)
	}
	findings := s.Rules.Evaluate(services)

	var published []model.Port
	var seenFiles []string
	for _, svc := range services {
		published = append(published, svc.Ports...)
		if svc.ComposeFile == "" || slices.Contains(seenFiles, svc.ComposeFile) {
			continue
		}
		seenFiles = append(seenFiles, svc.ComposeFile)
		data, err := s.ReadFile(svc.ComposeFile)
		if err != nil {
			continue // the file moved or is not readable: the container is still reported
		}
		fromFile, err := ParseCompose(svc.ComposeFile, data)
		if err != nil {
			continue
		}
		for _, f := range s.Rules.Evaluate(fromFile) {
			if !s.Rules.AppliesTo(f.RuleID, model.SourceRuntime) {
				findings = append(findings, f)
			}
		}
	}

	s.Rules.Sort(findings) // the compose-only findings were appended after the live ones

	var fw *model.FirewallStatus
	if s.Firewall != nil {
		st, err := s.Firewall.Status(ctx, published)
		if err != nil {
			st = model.FirewallStatus{Backend: "unknown", Unsupported: err.Error()}
		}
		fw = &st
	}
	return s.report(services, findings, fw), nil
}

func (s Scanner) report(services []model.Service, findings []model.Finding, fw *model.FirewallStatus) model.Report {
	for i, f := range findings {
		findings[i].Allowed = slices.ContainsFunc(s.Allow, func(a model.AllowEntry) bool { return Covers(a, f) })
	}
	score, grade := s.Rules.Score(findings)
	return model.Report{Host: s.Host, At: s.Now(), Services: services, Findings: findings, Score: score, Grade: grade, Firewall: fw}
}

// ReadRegular reads a compose file safely: the path may come from a container label,
// so devices, pipes and oversized files are refused before anything is read into memory.
func ReadRegular(path string) ([]byte, error) {
	// Stat before opening: opening a pipe would block forever.
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxComposeBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxComposeBytes {
		return nil, fmt.Errorf("%s: larger than %d bytes", path, MaxComposeBytes)
	}
	return data, nil
}

// Covers reports whether an allowlist entry applies to a finding. A finding with no
// compose file (a container started with docker run) is never covered: there is nothing
// stable to bind the permission to.
func Covers(a model.AllowEntry, f model.Finding) bool {
	if f.ComposeFile == "" || a.Compose == "" || filepath.Clean(a.Compose) != filepath.Clean(f.ComposeFile) {
		return false
	}
	return a.RuleID == f.RuleID && a.Service == f.Service &&
		(a.Port == 0 || (f.Port != nil && f.Port.HostPort == a.Port))
}

// VerifyCompose keeps a running service's compose file only if that file exists, can be
// read, defines a service of that name and publishes one of its host ports. Labels are
// set by whoever starts the container, so they are a claim, not a fact.
func VerifyCompose(svc *model.Service, readFile func(string) ([]byte, error)) {
	if svc.ComposeFile == "" {
		return
	}
	data, err := readFile(svc.ComposeFile)
	if err != nil {
		svc.ComposeFile = ""
		return
	}
	parsed, err := ParseCompose(svc.ComposeFile, data)
	if err != nil {
		svc.ComposeFile = ""
		return
	}
	for _, def := range parsed {
		if def.Name != svc.Name {
			continue
		}
		if len(svc.Ports) == 0 || len(def.Ports) == 0 && len(def.Unparsed) > 0 {
			return // nothing to compare, or ports set by variables kage does not expand
		}
		for _, run := range svc.Ports {
			for _, p := range def.Ports {
				if p.ContainerPort == run.ContainerPort && (p.HostPort == run.HostPort || p.FromVariable) {
					return
				}
			}
		}
		break
	}
	svc.ComposeFile = ""
}
