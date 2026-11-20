package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kagebit/kage/internal/model"
)

// Exit codes. They are part of the CLI contract: scripts and CI depend on them, so they
// never change meaning.
const (
	exitOK       = 0 // done; with --fail-on, nothing at or above the threshold
	exitError    = 1 // kage could not do its job (no Docker, unreadable file, ...)
	exitUsage    = 2 // bad command line: unknown flag or command, invalid value
	exitFindings = 3 // the scan worked and found something at or above --fail-on
)

var errFindings = errors.New("findings at or above the --fail-on threshold")

// usageError marks a mistake in the command line.
type usageError struct{ error }

func (u usageError) Unwrap() error { return u.error }

func exitCode(err error) int {
	var usage usageError
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, errFindings):
		return exitFindings
	case errors.As(err, &usage):
		return exitUsage
	}
	return exitError
}

var severities = map[string]int{"low": 1, "med": 2, "medium": 2, "high": 3, "critical": 4}

// severityRank turns a --fail-on value into a rank; "" means no threshold (rank 0).
func severityRank(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	if r, ok := severities[s]; ok {
		return r, nil
	}
	return 0, usageError{fmt.Errorf("--fail-on %q: use critical, high, med or low", s)}
}

// failsAt reports whether a finding that is not marked as intended reaches the rank.
func failsAt(r model.Report, min int) bool {
	for _, f := range r.Findings {
		if !f.Allowed && min > 0 && severities[f.Severity] >= min {
			return true
		}
	}
	return false
}

// markUsageErrors makes every argument and flag mistake, in every command, a usageError.
func markUsageErrors(c *cobra.Command) {
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	if args := c.Args; args != nil {
		c.Args = func(cmd *cobra.Command, a []string) error {
			if err := args(cmd, a); err != nil {
				return usageError{err}
			}
			return nil
		}
	}
	for _, sub := range c.Commands() {
		markUsageErrors(sub)
	}
}
