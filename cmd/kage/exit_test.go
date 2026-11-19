package main

import (
	"errors"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

func TestFailOnSetsTheExitCode(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"findings without --fail-on still exit 0", []string{"scan", "--file", example("homelab.yml"), "--no-color"}, exitOK},
		{"findings at or above high", []string{"scan", "--file", example("homelab.yml"), "--fail-on", "high", "--no-color"}, exitFindings},
		{"json keeps the exit code", []string{"scan", "--file", example("homelab.yml"), "--fail-on", "low", "--json"}, exitFindings},
		{"a clean file passes the strictest threshold", []string{"scan", "--file", example("hardened.yml"), "--fail-on", "low"}, exitOK},
		{"unknown threshold", []string{"scan", "--file", example("hardened.yml"), "--fail-on", "urgent"}, exitUsage},
		{"unknown flag", []string{"scan", "--nope"}, exitUsage},
		{"stray argument", []string{"scan", "extra"}, exitUsage},
		{"unknown command", []string{"scna"}, exitUsage},
		{"fix without a file", []string{"fix"}, exitUsage},
		{"no Docker is a runtime error", []string{"scan", "--fail-on", "high"}, exitError},
		{"missing file is a runtime error", []string{"scan", "--file", "does-not-exist.yml"}, exitError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := run(t, nil, tc.args...)
			if got := exitCode(err); got != tc.want {
				t.Fatalf("exit %d, want %d (err %v)\n%s", got, tc.want, err, out)
			}
			if tc.want == exitFindings && out == "" {
				t.Fatal("the report must still be printed when the threshold is hit")
			}
		})
	}
}

func TestFailOnLiveScan(t *testing.T) {
	docker := fakeDocker{services: []model.Service{{
		Name: "db", Source: model.SourceRuntime, Image: "postgres:16", MemoryLimit: 1, HasHealthcheck: true, RestartPolicy: "always",
		Ports: []model.Port{{HostPort: 5432, ContainerPort: 5432, Proto: "tcp", Exposure: model.ExposureAll}},
	}}}
	_, err := run(t, docker, "scan", "--fail-on", "med")
	if exitCode(err) != exitFindings {
		t.Fatalf("live scan with an open database must fail: %v", err)
	}
}

func TestThresholdCountsOnlyFindingsThatAreNotAllowed(t *testing.T) {
	low := model.Report{Findings: []model.Finding{{RuleID: "R9", Severity: "low"}}}
	allowed := model.Report{Findings: []model.Finding{{RuleID: "R1", Severity: "critical", Allowed: true}}}
	for _, tc := range []struct {
		r      model.Report
		failOn string
		want   bool
	}{
		{low, "low", true},
		{low, "med", false},
		{low, "medium", false},
		{allowed, "low", false},
		{model.Report{Findings: []model.Finding{{Severity: "critical"}}}, "high", true},
		{model.Report{Findings: []model.Finding{{Severity: "high"}}}, "critical", false},
	} {
		min, err := severityRank(tc.failOn)
		if err != nil {
			t.Fatal(err)
		}
		if got := failsAt(tc.r, min); got != tc.want {
			t.Errorf("%v with --fail-on %s: got %v", tc.r.Findings, tc.failOn, got)
		}
	}
}

func TestExitCodeOfWrappedErrors(t *testing.T) {
	if exitCode(nil) != exitOK || exitCode(errors.New("boom")) != exitError ||
		exitCode(usageError{errors.New("bad")}) != exitUsage || exitCode(errFindings) != exitFindings {
		t.Fatal("exit codes are part of the CLI contract")
	}
}
