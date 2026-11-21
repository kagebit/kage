//go:build vmtest

// Command vmtool drives the production DockerUser directly, for scripts/vm-run.sh on a
// disposable VM. It writes firewall rules: never run it on a machine you care about.
//
//	vmtool [-state DIR] close <id> <port> <proto> <cidr,cidr,...>
//	vmtool [-state DIR] open <id>
//	vmtool [-state DIR] recover
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/kagebit/kage/internal/firewall"
)

func main() {
	state := flag.String("state", os.Getenv("VMTOOL_STATE"), "door state directory (or VMTOOL_STATE)")
	flag.Parse()
	if err := run(context.Background(), *state, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "vmtool:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, state string, args []string) error {
	if state == "" {
		return errors.New("-state or VMTOOL_STATE is required")
	}
	// Exactly what cmd/kagectl/guard.go builds for the service.
	d := &firewall.DockerUser{Run: firewall.Trusted(firewall.ExecRunner, firewall.SystemDirs), StateDir: state}
	switch {
	case len(args) == 5 && args[0] == "close":
		port, err := strconv.ParseUint(args[2], 10, 16)
		if err != nil {
			return fmt.Errorf("port: %w", err)
		}
		var allow []netip.Prefix
		for _, s := range strings.Split(args[4], ",") {
			p, err := netip.ParsePrefix(s)
			if err != nil {
				return err
			}
			allow = append(allow, p)
		}
		return d.CloseDoor(ctx, args[1], uint16(port), args[3], allow)
	case len(args) == 2 && args[0] == "open":
		return d.OpenDoor(ctx, args[1])
	case len(args) == 1 && args[0] == "recover":
		n, err := d.Recover(ctx)
		fmt.Printf("recovered %d\n", n)
		return err
	}
	return errors.New("usage: vmtool [-state DIR] close <id> <port> <proto> <cidr,...> | open <id> | recover")
}
