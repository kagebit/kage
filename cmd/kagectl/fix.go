package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kagebit/kage/internal/actions"
	"github.com/kagebit/kage/internal/config"
	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
	"github.com/kagebit/kage/internal/scan"
)

func addFixCommands(root *cobra.Command, d deps, lang func(config.Config) string) {
	var file string
	var yes bool
	// pick returns the text in the user's language (--lang, then the config, then $LANG).
	pick := func() func(en, es string) string {
		cfg, _ := config.Load(config.Path(d.getenv)) // a bad config only costs the language here
		es := lang(cfg) == "es"
		return func(en, esText string) string {
			if es {
				return esText
			}
			return en
		}
	}
	fixCmd := &cobra.Command{
		Use:   "fix",
		Short: "Bind the open ports of a compose file to 127.0.0.1 (shows the diff, keeps a backup)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			t := pick()
			if file == "" {
				return usageError{errors.New(t("say which file: kagectl fix -f docker-compose.yml", "di qué archivo: kagectl fix -f docker-compose.yml"))}
			}
			abs, err := filepath.Abs(file)
			if err != nil {
				return err
			}
			ports, err := openPorts(d, abs)
			if err != nil {
				return err
			}
			if len(ports) == 0 {
				fmt.Fprintln(d.out, t("Nothing to bind: no port of this file is open to every interface.", "Nada que cerrar: ningún puerto de este archivo está abierto a todas las interfaces."))
				return nil
			}
			changes, err := actions.PreviewFix(abs, ports)
			if err != nil {
				return err
			}
			if len(changes) == 0 {
				fmt.Fprintln(d.out, t("The open ports use a syntax kage does not rewrite (variables or ranges); bind them to 127.0.0.1 by hand.", "Los puertos abiertos usan una sintaxis que kage no reescribe (variables o rangos); átalos a 127.0.0.1 a mano."))
				return nil
			}
			fmt.Fprint(d.out, actions.Diff(abs, changes))
			if !yes {
				fmt.Fprint(d.out, t("\nWrite this change? A backup is kept next to the file. [y/N] ", "\n¿Escribo este cambio? Se guarda una copia junto al archivo. [s/N] "))
				answer, _ := bufio.NewReader(d.in).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" && a != "s" && a != "si" && a != "sí" {
					fmt.Fprintln(d.out, t("Nothing written.", "No he escrito nada."))
					return nil
				}
			}
			res, err := actions.FixFile(abs, ports, "cli", fixLog(d), time.Now)
			if err != nil {
				return err
			}
			services := make([]string, 0, len(ports))
			for s := range ports {
				services = append(services, s)
			}
			sort.Strings(services)
			fmt.Fprintf(d.out, t("Written. Backup: %s\nApply it with: docker compose -f %s up -d %s\nUndo with: kagectl undo\n", "Escrito. Copia: %s\nAplícalo con: docker compose -f %s up -d %s\nDeshazlo con: kagectl undo\n"), res.Backup, abs, strings.Join(services, " "))
			return nil
		},
	}
	fixCmd.Flags().StringVarP(&file, "file", "f", "", "compose file to fix")
	fixCmd.Flags().BoolVarP(&yes, "yes", "y", false, "write without asking")

	undoCmd := &cobra.Command{
		Use:   "undo",
		Short: "Undo the last kagectl fix",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			t := pick()
			state := config.StateDir(d.getenv)
			// With sudo, HOME is root's: use the log of the user who ran sudo.
			if user := d.getenv("SUDO_USER"); user != "" && user != "root" && d.guard.lookupHome != nil {
				if home, err := d.guard.lookupHome(user); err == nil {
					state = filepath.Join(home, ".local", "state", "kage")
				}
			}
			var doors actions.Doors
			if state != "" {
				doors = firewallDoors(d, state)
			}
			log := &actions.Log{Path: filepath.Join(state, "actions.log")}
			e, err := actions.UndoLastWith(context.Background(), log, doors, "cli", time.Now)
			if errors.Is(err, actions.ErrNothingToUndo) {
				fmt.Fprintln(d.out, t("Nothing to undo.", "Nada que deshacer."))
				return nil
			}
			if err != nil {
				return err
			}
			if e.Kind == "close" {
				fmt.Fprintf(d.out, t("Reopened the door of %s :%d.\n", "Reabierta la puerta de %s :%d.\n"), e.Service, e.Port)
				return nil
			}
			fmt.Fprintf(d.out, t("Restored %s from %s.\nThe running container still has the fix; recreate it with: docker compose -f %s up -d\n", "Restaurado %s desde %s.\nEl contenedor en marcha sigue con el arreglo; recréalo con: docker compose -f %s up -d\n"), e.Compose, e.Backup, e.Compose)
			return nil
		},
	}
	root.AddCommand(fixCmd, undoCmd)
}

func fixLog(d deps) *actions.Log {
	return &actions.Log{Path: filepath.Join(config.StateDir(d.getenv), "actions.log")}
}

// openPorts lists, per service, the host ports kage would close: R1 and R4 findings on
// every interface that the allowlist does not cover.
func openPorts(d deps, path string) (map[string][]uint16, error) {
	set, err := rules.Default()
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(config.Path(d.getenv))
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	s := scan.Scanner{Rules: set, ReadFile: d.readFile, Now: time.Now, Allow: cfg.Allow}
	report, err := s.Files(path)
	if err != nil {
		return nil, err
	}
	ports := map[string][]uint16{}
	for _, f := range report.Findings {
		if (f.RuleID == "R1" || f.RuleID == "R4") && !f.Allowed && f.Port != nil && f.Port.Exposure == model.ExposureAll && (f.Port.HostPort != 0 || f.Port.FromVariable) {
			ports[f.Service] = append(ports[f.Service], f.Port.HostPort)
		}
	}
	return ports, nil
}
