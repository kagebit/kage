package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kagebit/kage/internal/config"
	"github.com/kagebit/kage/internal/exposure"
	"github.com/kagebit/kage/internal/model"
)

// addExposureCommand adds `kagectl exposure`: pulse connects from the internet to ports of this
// machine's public IPv4 address. Tested against a fake pulse only (pulse is not deployed yet).
func addExposureCommand(root *cobra.Command, d deps, lang func(config.Config) string) {
	var portsFlag string
	var asJSON, yes bool
	cmd := &cobra.Command{
		Use:   "exposure",
		Short: "Ask pulse which ports of this machine's public IPv4 address answer from the internet",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load(config.Path(d.getenv))
			if err != nil {
				return fmt.Errorf("config: %w", err)
			}
			es := lang(cfg) == "es"
			t := func(en, esText string) string {
				if es {
					return esText
				}
				return en
			}
			if asJSON && !yes {
				return usageError{errors.New(t("--json asks nothing: add --yes to confirm the test", "--json no pregunta nada: añade --yes para confirmar la prueba"))}
			}
			if cfg.Pulse.Endpoint == "" {
				return errors.New(t("no pulse endpoint configured. pulse is not deployed yet; once it is, set [pulse] endpoint = \"https://…\" in config.toml",
					"no hay endpoint de pulse configurado. pulse aún no está desplegado; cuando lo esté, pon [pulse] endpoint = \"https://…\" en config.toml"))
			}
			client, err := exposure.NewClient(cfg.Pulse.Endpoint)
			if err != nil {
				return fmt.Errorf("config [pulse]: %w", err)
			}

			ports, names, err := exposurePorts(d, c, portsFlag, t)
			if err != nil || ports == nil {
				return err
			}

			ip, region, err := client.WhoAmI(c.Context())
			if err != nil {
				return pulseErr(err, t)
			}
			if !asJSON { // shown with --yes too: the warning matters more than the question
				fmt.Fprintf(d.out, t(
					"kagectl exposure asks pulse (%s, region %s) to connect from the internet to:\n  IP to test: %s (IPv4 only)\n  Ports: %s\nWhat leaves this machine: the list of ports, and your public IP, which pulse sees because the requests\ncome from it (kagectl already asked pulse which address it sees; nothing was probed yet).\nThe result describes the public IP of this machine as pulse sees it: a VPN, a Tailscale exit node or a network\ndifferent from your server's make it describe another address.\n",
					"kagectl exposure pide a pulse (%s, región %s) que se conecte desde Internet a:\n  IP que se prueba: %s (solo IPv4)\n  Puertos: %s\nQué sale de esta máquina: la lista de puertos y tu IP pública, que pulse ve porque las peticiones salen de ella\n(kagectl ya preguntó a pulse qué dirección ve; aún no se ha sondeado nada).\nEl resultado habla de la IP pública de esta máquina tal como la ve pulse: una VPN, un nodo de salida de Tailscale\no una red distinta a la de tu servidor hacen que hable de otra dirección.\n"),
					client.Base.Host, region, ip, joinPorts(ports))
			}
			if !yes {
				fmt.Fprint(d.out, t("Test now? [y/N] ", "¿Lo pruebo ahora? [s/N] "))
				answer, err := bufio.NewReader(d.in).ReadString('\n')
				if err != nil && strings.TrimSpace(answer) == "" {
					return errors.New(t("no answer on stdin: add --yes to test without asking", "sin respuesta en la entrada: añade --yes para probar sin preguntar"))
				}
				if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" && a != "s" && a != "si" && a != "sí" {
					fmt.Fprintln(d.out, t("Nothing probed.", "No he sondeado nada."))
					return nil
				}
			}

			r, err := client.Probe(c.Context(), ports)
			if err != nil {
				return pulseErr(err, t)
			}
			if asJSON {
				enc := json.NewEncoder(d.out)
				enc.SetIndent("", "  ")
				return enc.Encode(r)
			}
			if r.IP != ip.String() {
				fmt.Fprintf(d.out, t("Note: pulse tested %s, not %s: your public address changed between the two requests.\n",
					"Ojo: pulse probó %s, no %s: tu dirección pública cambió entre las dos peticiones.\n"), r.IP, ip)
			}
			fmt.Fprintf(d.out, t("Exposure of %s seen from pulse %s (IPv4 only):\n", "Exposición de %s vista desde pulse %s (solo IPv4):\n"), r.IP, r.Region)
			for _, res := range r.Results {
				state := res.State
				if state == "open" {
					state = t("OPEN", "ABIERTO")
				}
				fmt.Fprintf(d.out, "  %5d/tcp  %-11s %s\n", res.Port, state, names[res.Port])
			}
			fmt.Fprintln(d.out, t("open: reachable from the internet · closed: refused · filtered: no answer · unreachable: no conclusion",
				"open: se llega desde Internet · closed: rechazado · filtered: sin respuesta · unreachable: sin conclusión"))
			return nil
		},
	}
	cmd.Flags().StringVar(&portsFlag, "ports", "", "ports to test, e.g. 22,80,443 (default: the published ports of running containers)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print pulse's answer as JSON (needs --yes; contract: internal/exposure/testdata/contract)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "test without asking")
	root.AddCommand(cmd)
}

// exposurePorts returns the ports from --ports, or the TCP ports running containers publish beyond
// this machine, with the services that publish them. nil ports and nil error: nothing to test.
func exposurePorts(d deps, c *cobra.Command, flag string, t func(en, es string) string) ([]uint16, map[uint16]string, error) {
	names := map[uint16]string{}
	if flag != "" {
		var in []int
		for _, s := range strings.Split(flag, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				return nil, nil, usageError{fmt.Errorf(t("--ports: %q is not a port", "--ports: %q no es un puerto"), s)}
			}
			in = append(in, n)
		}
		ports, err := exposure.Ports(in)
		if err != nil {
			return nil, nil, usageError{fmt.Errorf("--ports: %w", err)}
		}
		return ports, names, nil
	}
	docker, closeDocker, err := d.docker()
	if err != nil {
		return nil, nil, errors.New(t("cannot reach Docker; say which ports: kagectl exposure --ports 22,80", "no llego a Docker; di qué puertos: kagectl exposure --ports 22,80"))
	}
	defer closeDocker()
	services, err := docker.ListServices(c.Context())
	if err != nil {
		return nil, nil, err
	}
	var in []int
	for _, s := range services {
		for _, p := range s.Ports {
			if p.HostPort == 0 || p.Exposure == model.ExposureLoopback || (p.Proto != "" && p.Proto != "tcp") {
				continue
			}
			if !slices.Contains(in, int(p.HostPort)) {
				in = append(in, int(p.HostPort))
			}
			if !strings.Contains(names[p.HostPort], s.Name) {
				names[p.HostPort] = strings.TrimPrefix(names[p.HostPort]+", "+s.Name, ", ")
			}
		}
	}
	if len(in) == 0 {
		fmt.Fprintln(d.out, t("No running container publishes a TCP port beyond this machine: nothing to test. Use --ports for others.",
			"Ningún contenedor publica un puerto TCP fuera de esta máquina: nada que probar. Usa --ports para otros."))
		return nil, nil, nil
	}
	if len(in) > exposure.MaxPorts {
		return nil, nil, usageError{fmt.Errorf(t("%d published ports, pulse tests at most %d: pick them with --ports", "%d puertos publicados, pulse prueba como mucho %d: elige con --ports"), len(in), exposure.MaxPorts)}
	}
	ports, err := exposure.Ports(in)
	return ports, names, err
}

func joinPorts(ports []uint16) string {
	s := make([]string, len(ports))
	for i, p := range ports {
		s[i] = strconv.Itoa(int(p))
	}
	return strings.Join(s, ", ")
}

// pulseErr turns limits into a sentence with the wait; everything else passes through.
func pulseErr(err error, t func(en, es string) string) error {
	var apiErr *exposure.APIError
	if errors.As(err, &apiErr) && apiErr.Status == 429 {
		wait := t("later", "más tarde")
		if apiErr.RetryAfter > 0 {
			wait = t("in ", "en ") + apiErr.RetryAfter.Round(time.Second).String()
		}
		if apiErr.Code == "daily_limit" {
			return fmt.Errorf(t("pulse has used today's exposure checks for this region; try again %s", "pulse ha gastado las pruebas de exposición de hoy en esta región; vuelve a probar %s"), wait)
		}
		return fmt.Errorf(t("pulse: too many requests; try again %s", "pulse: demasiadas peticiones; vuelve a probar %s"), wait)
	}
	return err
}
