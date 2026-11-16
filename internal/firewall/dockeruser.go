package firewall

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Runner runs a program without a shell, with optional stdin.
type Runner func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)

// ExecRunner is the real Runner.
func ExecRunner(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	return cmd.CombinedOutput()
}

// DockerUser closes and reopens "doors" with rules of its own in Docker's DOCKER-USER
// chain, which Docker evaluates before its own rules. Docker has already rewritten the
// destination (DNAT), so a rule matches the original port with conntrack
// (--ctorigdstport), as Docker's documentation says. Every rule carries the comment
// kage:<id>; a rule without it is never touched (THREAT_MODEL T-T3).
//
// Before a change the whole table is saved with iptables-save and a marker is written;
// if a step fails, or the process dies before the marker is removed, iptables-restore
// puts the saved table back (Recover runs at start-up).
type DockerUser struct {
	Run      Runner
	StateDir string // 0700, holds the backup and the in-progress marker
}

var idRE = regexp.MustCompile(`^[0-9a-f]{6,32}$`)

func (d *DockerUser) paths(id string) (backup, marker string) {
	return filepath.Join(d.StateDir, "iptables-"+id+".rules"), filepath.Join(d.StateDir, "pending-"+id)
}

func (d *DockerUser) cmd(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	out, err := d.Run(ctx, stdin, name, args...)
	if err != nil {
		return out, fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// CloseDoor lets the given networks reach port and drops everyone else.
func (d *DockerUser) CloseDoor(ctx context.Context, id string, port uint16, proto string, allow []netip.Prefix) error {
	if !idRE.MatchString(id) {
		return errors.New("invalid door id")
	}
	if port == 0 || (proto != "tcp" && proto != "udp") {
		return fmt.Errorf("invalid port %d/%s", port, proto)
	}
	base := []string{"-p", proto, "-m", "conntrack", "--ctorigdstport", strconv.Itoa(int(port)), "--ctdir", "ORIGINAL"}
	tag := []string{"-m", "comment", "--comment", "kage:" + id}
	// Inserted at the top one by one, so the drop goes first and the allowed networks
	// end up above it.
	specs := [][]string{append(append(append([]string{}, base...), tag...), "-j", "DROP")}
	for _, p := range allow {
		spec := append([]string{"-s", p.Masked().String()}, base...)
		specs = append(specs, append(append(spec, tag...), "-j", "RETURN"))
	}

	backup, marker := d.paths(id)
	saved, err := d.cmd(ctx, nil, "iptables-save")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.StateDir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(backup, saved, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		return err
	}
	rollback := func(cause error) error {
		if _, err := d.cmd(ctx, saved, "iptables-restore"); err != nil {
			return fmt.Errorf("%v; and the rollback failed too, the saved rules are in %s: %v", cause, backup, err)
		}
		_ = os.Remove(marker)
		_ = os.Remove(backup)
		return fmt.Errorf("%v (rules restored)", cause)
	}
	for _, spec := range specs {
		if _, err := d.cmd(ctx, nil, "iptables", append([]string{"-I", "DOCKER-USER", "1"}, spec...)...); err != nil {
			return rollback(err)
		}
	}
	// Verify: every rule is there.
	if got, err := d.rulesOf(ctx, id); err != nil {
		return rollback(err)
	} else if len(got) != len(specs) {
		return rollback(fmt.Errorf("expected %d rules for door %s, found %d", len(specs), id, len(got)))
	}
	_ = os.Remove(marker)
	_ = os.Remove(backup)
	return nil
}

// OpenDoor removes the rules of one door and nothing else.
func (d *DockerUser) OpenDoor(ctx context.Context, id string) error {
	if !idRE.MatchString(id) {
		return errors.New("invalid door id")
	}
	rules, err := d.rulesOf(ctx, id)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if _, err := d.cmd(ctx, nil, "iptables", append([]string{"-D", "DOCKER-USER"}, strings.Fields(r)...)...); err != nil {
			return err
		}
	}
	return nil
}

// rulesOf lists the DOCKER-USER rule specs tagged kage:<id>.
func (d *DockerUser) rulesOf(ctx context.Context, id string) ([]string, error) {
	out, err := d.cmd(ctx, nil, "iptables", "-S", "DOCKER-USER")
	if err != nil {
		return nil, err
	}
	var rules []string
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "-A DOCKER-USER ") && strings.Contains(l, "--comment kage:"+id+" ") {
			rules = append(rules, strings.TrimPrefix(l, "-A DOCKER-USER "))
		}
	}
	return rules, nil
}

// Recover restores the saved table for every change that did not finish (the process
// died between the backup and the end). It returns how many it restored.
func (d *DockerUser) Recover(ctx context.Context) (int, error) {
	markers, err := filepath.Glob(filepath.Join(d.StateDir, "pending-*"))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, m := range markers {
		id := strings.TrimPrefix(filepath.Base(m), "pending-")
		if !idRE.MatchString(id) {
			continue
		}
		backup, _ := d.paths(id)
		saved, err := os.ReadFile(backup)
		if err != nil {
			return n, fmt.Errorf("door %s was being changed but its backup is missing: %w", id, err)
		}
		if _, err := d.cmd(ctx, saved, "iptables-restore"); err != nil {
			return n, err
		}
		_ = os.Remove(m)
		_ = os.Remove(backup)
		n++
	}
	return n, nil
}
