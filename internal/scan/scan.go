package scan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
		findings[i].Allowed = slices.ContainsFunc(s.Allow, func(a model.AllowEntry) bool {
			return a.RuleID == f.RuleID && a.Service == f.Service &&
				(a.Port == 0 || (f.Port != nil && (f.Port.HostPort == a.Port || f.Port.ContainerPort == a.Port)))
		})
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
