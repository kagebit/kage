package firewall

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// MaxRuleBytes caps what kage reads from a rule listing: an nft ruleset can be huge.
const MaxRuleBytes = 64 << 10

// SystemDirs is where kage looks for iptables and nft, never in $PATH.
var SystemDirs = []string{"/usr/sbin", "/sbin", "/usr/bin", "/bin"}

// ReadOutput is a Runner for read-only listings: stdout only (stderr goes to the error),
// at most MaxRuleBytes of it.
func ReadOutput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out := &capped{max: MaxRuleBytes}
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &capped{w: &stderr, max: 4 << 10}
	if err := cmd.Run(); err != nil {
		return out.buf.Bytes(), fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return out.buf.Bytes(), nil
}

// capped keeps the first max bytes and discards the rest, so the command never blocks.
type capped struct {
	buf bytes.Buffer
	w   *bytes.Buffer
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	dst := c.w
	if dst == nil {
		dst = &c.buf
	}
	if room := c.max - dst.Len(); room > 0 {
		dst.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// Trusted makes run execute a tool by its absolute path in dirs, refusing one that root
// does not own or that others can write: kage may run it with CAP_NET_ADMIN or as root.
func Trusted(run Runner, dirs []string) Runner {
	return func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		path, err := FindTool(name, dirs)
		if err != nil {
			return nil, err
		}
		return run(ctx, stdin, path, args...)
	}
}

// FindTool returns the absolute path of a root-owned tool in dirs.
func FindTool(name string, dirs []string) (string, error) {
	if name != filepath.Base(name) {
		return "", fmt.Errorf("%s: a tool name, not a path", name)
	}
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path) // follows the alternatives symlinks to the real binary
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 || info.Mode().Perm()&0o022 != 0 || !info.Mode().IsRegular() {
			return "", fmt.Errorf("%s: not a root-owned binary that only root can change", path)
		}
		return path, nil // run the name found, not the target: multi-call binaries read argv[0]
	}
	return "", fmt.Errorf("%s: not found in %s", name, strings.Join(dirs, ", "))
}
