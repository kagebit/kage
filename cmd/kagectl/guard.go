package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/kagebit/kage/internal/actions"
	"github.com/kagebit/kage/internal/config"
	"github.com/kagebit/kage/internal/firewall"
	"github.com/kagebit/kage/internal/guard"
	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/notify/telegram"
	"github.com/kagebit/kage/internal/rules"
	"github.com/kagebit/kage/internal/service"
)

// guardDocker is what the guard and the stop action need from Docker.
type guardDocker interface {
	guard.Docker
	actions.Stopper
}

// guardDeps are the parts of the outside world only the v0.2 commands touch.
type guardDeps struct {
	readSecret   func(prompt string) (string, error) // hidden terminal input
	bot          func(token string) *telegram.Client
	docker       func() (guardDocker, func(), error)
	systemd      service.Systemd
	lookupHome   func(user string) (string, error)
	executable   func() (string, error)
	errOut       io.Writer
	pairTimeout  time.Duration
	canFirewall  func() bool // iptables present and allowed to change it
	underService func() bool // running as the systemd unit
}

func addGuardCommands(root *cobra.Command, d deps, lang func(config.Config) string) {
	g := d.guard

	pairCmd := &cobra.Command{Use: "pair", Short: "Connect kage to a notification channel"}
	pairTelegram := &cobra.Command{
		Use:   "telegram",
		Short: "Pair your own Telegram bot with this machine",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgPath, secPath := config.Path(d.getenv), config.SecretsPath(d.getenv)
			if cfgPath == "" {
				return errors.New("HOME is not set")
			}
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return fmt.Errorf("config: %w", err)
			}
			es := lang(cfg) == "es"
			say := func(en, esText string) {
				if es {
					fmt.Fprintln(d.out, esText)
				} else {
					fmt.Fprintln(d.out, en)
				}
			}
			token := d.getenv("KAGE_TELEGRAM_TOKEN")
			if token != "" {
				say("Using the token from KAGE_TELEGRAM_TOKEN.", "Uso el token de KAGE_TELEGRAM_TOKEN.")
			} else {
				prompt := "Bot token from @BotFather (input hidden): "
				if es {
					prompt = "Token del bot de @BotFather (no se ve al escribir): "
				}
				if token, err = g.readSecret(prompt); err != nil {
					return err
				}
			}
			token = strings.TrimSpace(token)
			if token == "" || strings.ContainsAny(token, " \n/") {
				return errors.New("that does not look like a bot token")
			}
			bot := g.bot(token)
			name, err := bot.GetMe(cmd.Context())
			if err != nil {
				return err // the client never puts the token in an error
			}
			code, err := guard.PairCode()
			if err != nil {
				return err
			}
			say(fmt.Sprintf("Bot @%s found. In Telegram, open a private chat with it and send:\n\n    /start %s\n\nWaiting up to %s…", name, code, g.pairTimeout),
				fmt.Sprintf("Bot @%s encontrado. En Telegram, abre un chat privado con él y envía:\n\n    /start %s\n\nEspero hasta %s…", name, code, g.pairTimeout))
			chat, err := guard.WaitForPair(cmd.Context(), bot, code, g.pairTimeout)
			if err != nil && strings.Contains(err.Error(), "Conflict") {
				// Telegram allows one reader per bot; the guard is it.
				return errors.New("the guard is reading this bot right now; run sudo kagectl guard off, pair, then sudo kagectl guard on")
			}
			if err != nil {
				return err
			}
			key, err := guard.NewButtonKey()
			if err != nil {
				return err
			}
			if err := config.SaveSecrets(secPath, config.Secrets{TelegramToken: token, ButtonKey: key}); err != nil {
				return err
			}
			if err := config.SetChatID(cfgPath, chat); err != nil {
				return err
			}
			hello := "🥷 Kage is paired with this chat. I will only ever answer here."
			if es {
				hello = "🥷 Kage está emparejado con este chat. Solo responderé aquí."
			}
			if _, err := bot.SendMessage(cmd.Context(), chat, hello, nil); err != nil {
				return err
			}
			say("Paired. The token is in "+secPath+" (mode 600). Next: sudo kagectl guard on",
				"Emparejado. El token está en "+secPath+" (permisos 600). Siguiente: sudo kagectl guard on")
			return nil
		},
	}
	pairCmd.AddCommand(pairTelegram)

	guardCmd := &cobra.Command{Use: "guard", Short: "Watch Docker and alert on Telegram (on, off, status)"}
	onCmd := &cobra.Command{
		Use:   "on",
		Short: "Install and start the guard as a systemd service (needs sudo)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			user := d.getenv("SUDO_USER")
			home, err := g.lookupHome(user)
			if err != nil && g.systemd.Euid == 0 {
				return fmt.Errorf("cannot find the home of %q: %w", user, err)
			}
			exe, err := g.executable()
			if err != nil {
				return err
			}
			if err := g.systemd.On(user, home, exe); err != nil {
				return err
			}
			fmt.Fprintln(d.out, "kagectl guard is on. It runs as "+user+" and alerts the paired Telegram chat.")
			return nil
		},
	}
	offCmd := &cobra.Command{
		Use:   "off",
		Short: "Stop the guard and remove its service (needs sudo)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := g.systemd.Off(); err != nil {
				return err
			}
			fmt.Fprintln(d.out, "kagectl guard is off. Your config, pairing and action log are kept.")
			return nil
		},
	}
	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show whether the guard runs and what it did last",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			env, asSudoUser := d.getenv, false
			// Under sudo, report the user the service runs as, not root.
			if user := d.getenv("SUDO_USER"); user != "" && g.systemd.Euid == 0 && g.lookupHome != nil {
				if home, err := g.lookupHome(user); err == nil && filepath.IsAbs(home) {
					asSudoUser = true
					env = func(k string) string {
						switch k {
						case "HOME":
							return home
						case "XDG_CONFIG_HOME", "XDG_STATE_HOME", "KAGE_TELEGRAM_TOKEN":
							return ""
						}
						return d.getenv(k)
					}
				}
			}
			cfg, err := config.Load(config.Path(env))
			if err != nil {
				return fmt.Errorf("config: %w", err)
			}
			var sec config.Secrets
			var secErr error
			if asSudoUser {
				// Root never reads the user's token: the file being there is enough here.
				if info, err := os.Stat(config.SecretsPath(env)); err == nil && info.Size() > 0 {
					sec.TelegramToken = "present"
				}
			} else {
				sec, secErr = config.LoadSecrets(config.SecretsPath(env), env)
			}
			fmt.Fprintf(d.out, "service    %s\n", g.systemd.Status())
			switch {
			case secErr != nil:
				fmt.Fprintf(d.out, "telegram   %v\n", secErr)
			case cfg.Telegram.ChatID == 0 || sec.TelegramToken == "":
				fmt.Fprintln(d.out, "telegram   not paired (kagectl pair telegram)")
			default:
				fmt.Fprintln(d.out, "telegram   paired") // never print the token or the chat ID
			}
			entries, err := (&actions.Log{Path: filepath.Join(config.StateDir(env), "actions.log")}).Read()
			if err != nil {
				return err
			}
			fmt.Fprintf(d.out, "actions    %d logged", len(entries))
			if n := len(entries); n > 0 {
				e := entries[n-1]
				fmt.Fprintf(d.out, ", last: %s %s %s", e.At.Local().Format("2006-01-02 15:04"), e.Kind, e.Service)
			}
			fmt.Fprintln(d.out)
			return nil
		},
	}
	runCmd := &cobra.Command{
		Use:    "run",
		Short:  "Run the guard in the foreground (what the service runs)",
		Args:   cobra.NoArgs,
		Hidden: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			gd, closeDocker, err := g.docker()
			if err != nil {
				return err
			}
			defer closeDocker()
			gu, err := buildGuard(d, lang, gd)
			if err != nil {
				return err
			}
			fmt.Fprintln(g.errOut, "kagectl guard: watching Docker")
			return gu.Run(cmd.Context())
		},
	}
	guardCmd.AddCommand(onCmd, offCmd, statusCmd, runCmd)

	logCmd := &cobra.Command{
		Use:   "log",
		Short: "Show the actions taken from Telegram",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			entries, err := (&actions.Log{Path: filepath.Join(config.StateDir(d.getenv), "actions.log")}).Read()
			if err != nil {
				return err
			}
			if len(entries) == 0 {
				fmt.Fprintln(d.out, "No actions yet.")
				return nil
			}
			for _, e := range entries {
				port := ""
				if e.Port != 0 {
					port = fmt.Sprintf(":%d", e.Port)
				}
				fmt.Fprintf(d.out, "%s  %-6s  %-4s %s%s  %s\n", e.At.Local().Format("2006-01-02 15:04"), e.Kind, e.RuleID, e.Service, port, e.Result)
			}
			return nil
		},
	}
	root.AddCommand(pairCmd, guardCmd, logCmd)
}

// buildGuard wires the guard from config, secrets and the state directory.
func buildGuard(d deps, lang func(config.Config) string, gd guardDocker) (*guard.Guard, error) {
	cfgPath := config.Path(d.getenv)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	sec, err := config.LoadSecrets(config.SecretsPath(d.getenv), d.getenv)
	if err != nil {
		return nil, err
	}
	if cfg.Telegram.ChatID == 0 || sec.TelegramToken == "" {
		return nil, errors.New("not paired; run kagectl pair telegram first")
	}
	key, err := hex.DecodeString(sec.ButtonKey)
	if err != nil || len(key) < 32 {
		return nil, errors.New("the button key in the secrets file is missing or damaged; run kagectl pair telegram again")
	}
	state := config.StateDir(d.getenv)
	if state == "" {
		return nil, errors.New("HOME is not set")
	}
	pending, err := actions.OpenPending(filepath.Join(state, "pending.json"))
	if err != nil {
		return nil, err
	}
	snooze, err := actions.OpenSnooze(filepath.Join(state, "snooze.json"))
	if err != nil {
		return nil, err
	}
	set, err := rules.Default()
	if err != nil {
		return nil, err
	}
	nets, err := cfg.AllowNets()
	if err != nil {
		return nil, err
	}
	doors := firewallDoors(d, state)
	if doors != nil {
		if n, err := doors.(*firewall.DockerUser).Recover(context.Background()); err != nil {
			fmt.Fprintf(d.guard.errOut, "kagectl guard: firewall recovery: %v\n", err)
		} else if n > 0 {
			fmt.Fprintf(d.guard.errOut, "kagectl guard: restored the firewall after %d unfinished change(s)\n", n)
		}
	}
	host, _ := os.Hostname()
	lastAllow := &struct {
		sync.Mutex
		v []model.AllowEntry
	}{v: cfg.Allow}
	logf := func(format string, args ...any) { fmt.Fprintf(d.guard.errOut, "kagectl guard: "+format+"\n", args...) }
	return &guard.Guard{
		Docker: gd,
		Bot:    d.guard.bot(sec.TelegramToken),
		Rules:  set,
		Allow: func() []model.AllowEntry {
			c, err := config.Load(cfgPath)
			lastAllow.Lock()
			defer lastAllow.Unlock()
			if err != nil {
				logf("config: %v", err)
				return lastAllow.v // the last good allowlist, rather than alerting on everything
			}
			lastAllow.v = c.Allow
			return c.Allow
		},
		Tokens: &actions.Tokens{Key: key, Now: time.Now, Store: pending},
		Exec: &actions.Executor{Docker: gd, Snooze: snooze, Now: time.Now, Log: &actions.Log{Path: filepath.Join(state, "actions.log")},
			Doors: doors, AllowNets: nets, Compose: composerUnlessService(d),
			Allow: func(a model.AllowEntry) error { return config.AppendAllow(cfgPath, a) }},
		ChatID: cfg.Telegram.ChatID,
		Host:   host,
		Lang:   lang(cfg),
		Now:    time.Now,
		Logf:   logf,
		Sleep: func(ctx context.Context, dur time.Duration) {
			select {
			case <-ctx.Done():
			case <-time.After(dur):
			}
		},
		Settle:   2 * time.Second,
		ReadFile: d.readFile,
	}, nil
}

// firewallDoors returns the DOCKER-USER closer when iptables is there and the process may
// change it (root, or the service with CAP_NET_ADMIN); nil otherwise, and the Close door
// button is not offered.
func firewallDoors(d deps, state string) actions.Doors {
	if d.guard.canFirewall == nil || !d.guard.canFirewall() {
		return nil
	}
	return &firewall.DockerUser{Run: firewall.Trusted(firewall.ExecRunner, firewall.SystemDirs), StateDir: filepath.Join(state, "firewall")}
}

// composeCLI recreates one service with the docker compose plugin, without a shell, with
// the project name, directory and every file compose used, so it touches that project
// and no other.
type composeCLI struct{}

func (composeCLI) Up(ctx context.Context, t actions.ComposeTarget) error {
	var args []string
	if t.Project != "" {
		args = append(args, "-p", t.Project)
	}
	if t.WorkDir != "" {
		args = append(args, "--project-directory", t.WorkDir)
	}
	for _, f := range t.Files {
		args = append(args, "-f", f)
	}
	args = append(append([]string{"compose"}, args...), "up", "-d", "--", t.Service)
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker compose up: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// composerUnlessService offers "Fix at the root" only when the guard runs in a terminal:
// under the systemd unit the home directory is read-only (ProtectHome), so a fix from
// Telegram could not write the compose file. kagectl fix in a terminal does it there.
func composerUnlessService(d deps) actions.Composer {
	if d.guard.underService != nil && d.guard.underService() {
		return nil
	}
	return composeCLI{}
}
