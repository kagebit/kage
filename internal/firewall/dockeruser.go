package firewall

import (
	"bytes"
	"context"
	"encoding/json"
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
// (--ctorigdstport, --ctstate DNAT), as Docker's documentation says; --ctstate DNAT also
// keeps the rule off containers' own outgoing traffic to that port elsewhere.
//
// kage only ever deletes the exact rules it inserted, by their full spec, which it keeps
// on disk per door. It never restores or flushes the table (that would undo whatever
// Docker changed meanwhile) and never touches a rule it did not write (THREAT_MODEL T-T3).
// A door being written is marked on disk first; if the process dies half-way, Recover
// removes what was inserted.
type DockerUser struct {
	Run      Runner
	StateDir string // 0700: one JSON file per door with its rule specs
}

var idRE = regexp.MustCompile(`^[0-9a-f]{6,32}$`)

type doorFile struct {
	Specs   [][]string `json:"specs"`
	Pending bool       `json:"pending"` // set while the rules are being inserted
}

func (d *DockerUser) path(id string) string { return filepath.Join(d.StateDir, "door-"+id+".json") }

func (d *DockerUser) save(id string, f doorFile) error {
	if err := os.MkdirAll(d.StateDir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp := d.path(id) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.path(id))
}

func (d *DockerUser) load(id string) (doorFile, error) {
	var f doorFile
	data, err := os.ReadFile(d.path(id))
	if err != nil {
		return f, err
	}
	return f, json.Unmarshal(data, &f)
}

// iptables runs iptables waiting for the xtables lock (-w): Docker holds it at times.
func (d *DockerUser) iptables(ctx context.Context, args ...string) error {
	out, err := d.Run(ctx, nil, "iptables", append([]string{"-w"}, args...)...)
	if err != nil {
		return fmt.Errorf("iptables %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Specs returns the rules CloseDoor inserts, top first: the allowed networks RETURN to
// FORWARD (where Docker accepts them), everyone else is dropped.
func Specs(id string, port uint16, proto string, allow []netip.Prefix) ([][]string, error) {
	if !idRE.MatchString(id) {
		return nil, errors.New("invalid door id")
	}
	if port == 0 || (proto != "tcp" && proto != "udp") {
		return nil, fmt.Errorf("invalid port %d/%s", port, proto)
	}
	match := []string{"-p", proto, "-m", "conntrack", "--ctstate", "DNAT", "--ctorigdstport", strconv.Itoa(int(port)), "--ctdir", "ORIGINAL",
		"-m", "comment", "--comment", "kage:" + id}
	var specs [][]string
	for _, p := range allow {
		if !p.Addr().Is4() {
			continue // iptables is IPv4; IPv6 is not handled in v0.3
		}
		specs = append(specs, append(append([]string{"-s", p.Masked().String()}, match...), "-j", "RETURN"))
	}
	return append(specs, append(append([]string{}, match...), "-j", "DROP")), nil
}

// CloseDoor lets the given networks reach port and drops everyone else.
func (d *DockerUser) CloseDoor(ctx context.Context, id string, port uint16, proto string, allow []netip.Prefix) error {
	specs, err := Specs(id, port, proto, allow)
	if err != nil {
		return err
	}
	if err := d.save(id, doorFile{Specs: specs, Pending: true}); err != nil {
		return err
	}
	// Inserted at the top, last spec first, so they end up in order above Docker's own
	// final "-j RETURN".
	for i := len(specs) - 1; i >= 0; i-- {
		if err := d.iptables(ctx, append([]string{"-I", "DOCKER-USER", "1"}, specs[i]...)...); err != nil {
			return d.undoInserted(ctx, id, specs, err)
		}
	}
	for _, s := range specs { // verify with -C, which needs no parsing of iptables output
		if err := d.iptables(ctx, append([]string{"-C", "DOCKER-USER"}, s...)...); err != nil {
			return d.undoInserted(ctx, id, specs, fmt.Errorf("verification: %w", err))
		}
	}
	return d.save(id, doorFile{Specs: specs})
}

// undoInserted deletes whichever of specs are present and forgets the door.
func (d *DockerUser) undoInserted(ctx context.Context, id string, specs [][]string, cause error) error {
	var left []string
	for _, s := range specs {
		if d.iptables(ctx, append([]string{"-C", "DOCKER-USER"}, s...)...) != nil {
			continue // not there
		}
		if err := d.iptables(ctx, append([]string{"-D", "DOCKER-USER"}, s...)...); err != nil {
			left = append(left, strings.Join(s, " "))
		}
	}
	if len(left) > 0 {
		return fmt.Errorf("%v; and %d rule(s) could not be removed, kept in %s", cause, len(left), d.path(id))
	}
	_ = os.Remove(d.path(id))
	return fmt.Errorf("%v (nothing was left in the firewall)", cause)
}

// OpenDoor removes the rules of one door, by the exact specs it inserted.
func (d *DockerUser) OpenDoor(ctx context.Context, id string) error {
	if !idRE.MatchString(id) {
		return errors.New("invalid door id")
	}
	f, err := d.load(id)
	if err != nil {
		return fmt.Errorf("door %s: %w", id, err)
	}
	for _, s := range f.Specs {
		if d.iptables(ctx, append([]string{"-C", "DOCKER-USER"}, s...)...) != nil {
			continue // already gone (a reboot without persistent rules, for example)
		}
		if err := d.iptables(ctx, append([]string{"-D", "DOCKER-USER"}, s...)...); err != nil {
			return err
		}
	}
	return os.Remove(d.path(id))
}

// Recover removes the rules of every door whose closing did not finish (the process died
// half-way). It returns how many it cleaned up.
func (d *DockerUser) Recover(ctx context.Context) (int, error) {
	files, err := filepath.Glob(filepath.Join(d.StateDir, "door-*.json"))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range files {
		id := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), "door-"), ".json")
		if !idRE.MatchString(id) {
			continue
		}
		f, err := d.load(id)
		if err != nil || !f.Pending {
			continue
		}
		if err := d.undoInserted(ctx, id, f.Specs, errors.New("recovered")); err != nil && !strings.Contains(err.Error(), "nothing was left") {
			return n, err
		}
		n++
	}
	return n, nil
}
