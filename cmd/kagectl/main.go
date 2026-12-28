// kage: your Docker port guardian.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/spf13/cobra"

	"github.com/kagebit/kage/internal/config"
	"github.com/kagebit/kage/internal/dockerx"
	"github.com/kagebit/kage/internal/firewall"
	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/notify/telegram"
	"github.com/kagebit/kage/internal/rules"
	"github.com/kagebit/kage/internal/scan"
	"github.com/kagebit/kage/internal/service"
	"github.com/kagebit/kage/internal/ui"
)

// Set at build time with -ldflags "-X main.version=... -X main.commit=... -X main.date=..." (GoReleaser).
var (
	version = "dev"
	commit  = ""
	date    = ""
)

// versionString is what `kagectl version` and `kagectl --version` print after "kagectl ".
func versionString(v, commit, date string) string {
	var extra []string
	if commit != "" {
		extra = append(extra, "commit "+commit)
	}
	if date != "" {
		extra = append(extra, "built "+date)
	}
	if len(extra) == 0 {
		return v
	}
	return v + " (" + strings.Join(extra, ", ") + ")"
}

const ascii = `       .
     ,' \
   ,'    \
  /  0  0 \
 (        )==~~
  ` + "`" + `-.__.-'
`

// deps is everything kage touches outside its own process, so tests can replace it.
type deps struct {
	out      io.Writer
	in       io.Reader // answers to confirmations
	version  string
	getenv   func(string) string
	readFile func(string) ([]byte, error)
	docker   func() (scan.Docker, func(), error)
	guard    guardDeps
	runFW    firewall.Runner // read-only firewall commands; nil runs nothing
	netAdmin func() bool     // whether this process may list firewall rules
}

func main() {
	d := deps{
		out: os.Stdout, in: os.Stdin, version: versionString(version, commit, date), getenv: os.Getenv, readFile: scan.ReadRegular,
		runFW: firewall.Trusted(firewall.ReadOutput, firewall.SystemDirs), netAdmin: hasNetAdmin,
		docker: func() (scan.Docker, func(), error) {
			c, err := dockerx.New()
			if err != nil {
				return nil, nil, err
			}
			return c, c.Close, nil
		},
		guard: guardDeps{
			readSecret: func(prompt string) (string, error) {
				fmt.Fprint(os.Stderr, prompt)
				b, err := term.ReadPassword(int(os.Stdin.Fd())) // nothing is echoed or stored in history
				fmt.Fprintln(os.Stderr)
				return string(b), err
			},
			bot: func(token string) *telegram.Client {
				return &telegram.Client{Token: token, HTTP: &http.Client{Timeout: 70 * time.Second}}
			},
			docker: func() (guardDocker, func(), error) {
				c, err := dockerx.New()
				if err != nil {
					return nil, nil, err
				}
				return c, c.Close, nil
			},
			systemd: service.Systemd{
				Run:       service.Exec,
				WriteFile: func(p string, data []byte) error { return os.WriteFile(p, data, 0o644) },
				Remove:    os.Remove,
				MkdirAll:  func(p string) error { return os.MkdirAll(p, 0o700) },
				Euid:      os.Geteuid(),
				Owner:     ownerOf,
			},
			lookupHome: func(name string) (string, error) {
				u, err := user.Lookup(name)
				if err != nil {
					return "", err
				}
				return u.HomeDir, nil
			},
			executable: func() (string, error) {
				exe, err := os.Executable()
				if err != nil {
					return "", err
				}
				return filepath.EvalSymlinks(exe)
			},
			errOut:      os.Stderr,
			pairTimeout: 5 * time.Minute,
			canFirewall: func() bool {
				ipt, err := firewall.FindTool("iptables", firewall.SystemDirs)
				if err != nil || !hasNetAdmin() {
					return false
				}
				out, err := exec.Command(ipt, "--version").Output()
				return err == nil && firewall.DoorsSupported(string(out), os.Geteuid())
			},
			underService: func() bool { return os.Getenv("KAGE_SERVICE") == "1" },
		},
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := newRoot(d).ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "kagectl:", err)
		os.Exit(exitCode(err))
	}
}

func newRoot(d deps) *cobra.Command {
	var noColor bool
	var langFlag string

	root := &cobra.Command{
		Use:           "kagectl",
		Short:         "Your Docker port guardian",
		Long:          "kage finds the Docker ports your firewall thinks it is blocking.",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs, // "kagectl scna" is a usage error, not a silent help page
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprint(d.out, ascii)
			cmd.SetOut(d.out)
			return cmd.Help()
		},
		Version: d.version, // adds --version (and -v); prints the same line as `kagectl version`
	}
	root.SetVersionTemplate("kagectl {{.Version}}\n")
	root.PersistentFlags().BoolVar(&noColor, "no-color", false, "plain output without colours")
	root.PersistentFlags().StringVar(&langFlag, "lang", "", "language: en or es (default: config, then $LANG)")

	// lang resolves flag > config file > $LANG > English.
	lang := func(cfg config.Config) string {
		for _, v := range []string{langFlag, cfg.Lang, d.getenv("LANG")} {
			if v == "" {
				continue
			}
			if strings.HasPrefix(strings.ToLower(v), "es") {
				return "es"
			}
			return "en"
		}
		return "en"
	}

	var files []string
	var asJSON bool
	var failOn string
	scanCmd := &cobra.Command{
		Use:   "scan",
		Short: "Check running containers, or compose files with --file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			minRank, err := severityRank(failOn)
			if err != nil {
				return err
			}
			report, set, cfg, err := d.report(cmd.Context(), files, lang)
			if err != nil {
				return err
			}
			opts := ui.Options{JSON: asJSON, NoColor: noColor, Lang: lang(cfg)}
			return verdict(ui.Render(d.out, report, set, opts), report, minRank)
		},
	}
	scanCmd.Flags().StringArrayVarP(&files, "file", "f", nil, "compose file to check without Docker (repeatable)")
	scanCmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output (schema: docs/json-schema.json)")
	scanCmd.Flags().StringVar(&failOn, "fail-on", "", "exit with code 3 if a finding is at or above: critical, high, med or low")

	doctorCmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check what kage needs on this machine",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := ui.Writer(d.out, noColor)
			line := func(status, name, detail string) { fmt.Fprintf(out, "%-4s %-9s %s\n", status, name, detail) }

			if set, err := rules.Default(); err != nil {
				line("FAIL", "rules", err.Error())
			} else {
				line("OK", "rules", fmt.Sprintf("%d rules loaded", len(set.Rules)))
			}

			if docker, closeDocker, err := d.docker(); err != nil {
				line("FAIL", "docker", err.Error()+" (scan --file still works)")
			} else {
				defer closeDocker()
				if err := docker.Ping(cmd.Context()); err != nil {
					line("FAIL", "docker", err.Error()+" (scan --file still works)")
				} else {
					line("OK", "docker", "daemon reachable")
				}
			}

			path := config.Path(d.getenv)
			cfg, cfgErr := config.Load(path)
			var docker any
			if dk, closeDocker, err := d.docker(); err == nil {
				defer closeDocker()
				docker = dk
			}
			switch fw, err := d.firewall(docker).Status(cmd.Context(), nil); {
			case err != nil:
				line("WARN", "firewall", err.Error())
			default:
				backend, rulesLine, why := ui.FirewallText(&fw, lang(cfg))
				switch {
				case fw.Unsupported != "":
					line("WARN", "firewall", ui.Unsupported(&fw, lang(cfg)))
				case fw.Backend == "none" || fw.Backend == "ufw" && !fw.UFWActive:
					line("WARN", "firewall", backend)
				default:
					line("OK", "firewall", backend)
				}
				status := map[string]string{firewall.RulesRead: "OK", firewall.RulesNeedRoot: "INFO"}[fw.Rules]
				if status == "" {
					status = "WARN"
				}
				line(status, "fw rules", rulesLine)
				fmt.Fprintf(out, "%-14s %s\n", "", why)
			}

			switch err := cfgErr; {
			case err != nil:
				line("FAIL", "config", path+": "+err.Error())
			case config.Loose(path):
				line("WARN", "config", path+" is readable by other users; run: chmod 600 "+path)
			default:
				line("OK", "config", path)
			}
			return nil
		},
	}

	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		Run:   func(*cobra.Command, []string) { fmt.Fprintln(d.out, "kagectl", d.version) },
	}

	root.AddCommand(scanCmd, doctorCmd, versionCmd)
	addGuardCommands(root, d, lang)
	addFixCommands(root, d, lang)
	addExposureCommand(root, d, lang)
	addMCPCommand(root, d)
	markUsageErrors(root)
	return root
}

// report runs one scan, of the compose files or else of the running containers. `scan`
// and the MCP tool share it; hint is the language of the "no Docker" message.
func (d deps) report(ctx context.Context, files []string, hint func(config.Config) string) (model.Report, *rules.Set, config.Config, error) {
	var none model.Report
	set, err := rules.Default()
	if err != nil {
		return none, nil, config.Config{}, err
	}
	cfg, err := config.Load(config.Path(d.getenv))
	if err != nil {
		return none, nil, cfg, fmt.Errorf("config: %w", err)
	}
	host, _ := os.Hostname()
	s := scan.Scanner{Rules: set, ReadFile: d.readFile, Now: time.Now, Host: host, Allow: cfg.Allow}
	if len(files) > 0 {
		report, err := s.Files(files...)
		return report, set, cfg, err
	}
	docker, closeDocker, err := d.docker()
	if err == nil {
		defer closeDocker()
		s.Docker = docker
		s.Firewall = d.firewall(docker)
	}
	report, liveErr := s.Live(ctx)
	if errors.Is(liveErr, scan.ErrNoDocker) {
		if hint(cfg) == "es" {
			return none, set, cfg, errors.New("no llego a Docker. Para revisar un compose sin Docker: kagectl scan --file docker-compose.yml")
		}
		return none, set, cfg, errors.New("cannot reach Docker. To check a compose file without it: kagectl scan --file docker-compose.yml")
	}
	return report, set, cfg, liveErr
}

// firewall reads the host firewall; the Docker client, when it can, says which backend
// Docker itself runs on.
func (d deps) firewall(docker any) firewall.Host {
	h := firewall.Host{ReadFile: d.readFile, Run: d.runFW, NetAdmin: d.netAdmin}
	if fb, ok := docker.(interface{ FirewallBackend(context.Context) string }); ok {
		h.DockerBackend = fb.FirewallBackend
	}
	return h
}

// verdict turns a rendered report into the scan's result: errFindings when --fail-on is hit.
func verdict(renderErr error, r model.Report, minRank int) error {
	if renderErr != nil {
		return renderErr
	}
	if failsAt(r, minRank) {
		return errFindings
	}
	return nil
}

// ownerOf reports a path's owner and mode without following a symlink.
func ownerOf(path string) (int, fs.FileMode, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, errors.New("cannot read the owner of " + path)
	}
	return int(st.Uid), info.Mode().Perm(), nil
}

// hasNetAdmin reads the effective capabilities of this process (CAP_NET_ADMIN is bit 12).
func hasNetAdmin() bool {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "CapEff:"); ok {
			caps, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			return err == nil && caps&(1<<12) != 0
		}
	}
	return false
}
