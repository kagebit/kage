# kage

> Your Docker port guardian. · [Español](README.es.md)

**Status: v0.1.0, built locally. Not published yet.**

Docker publishes ports in its own firewall chain, ahead of the rules UFW manages. A line like
`"3306:3306"` in a compose file puts your database on every interface even when UFW says "deny incoming".
kage reads your compose files and your running containers, tells you which doors are open and how to close them.

A terminal recording will go here once there is a release to record.

## Demo
Coming soon.

## Install
There is no installer or published binary yet. Build it from source with Go 1.27 or newer:

```
go build -o kage ./cmd/kage
```

## Usage
```
kage scan --file docker-compose.yml   # check a compose file; needs no Docker
kage scan                             # check running containers and the firewall
kage scan --file compose.yml --json   # for scripts and CI
kage doctor                           # what kage can see on this machine
kage version
```
Flags: `--no-color`, `--lang en|es` (default: config file, then `$LANG`), `--file` can be repeated.

Each finding carries a penalty (critical 25, high 12, medium 6, low 2). The score starts at 100 and maps to a
grade from A to F. Rules, texts and thresholds live in [`rules/rules.yaml`](rules/rules.yaml).

| Rule | Checks |
|---|---|
| R1 | Database port published on every interface |
| R2 | Docker socket mounted in a container |
| R3 | Privileged container |
| R4 | Any other port published on every interface (80 and 443 excepted) |
| R5 | Host network mode |
| R6 | Secret written in plain text in the compose file |
| R7 | Image tagged `latest` or untagged |
| R8 | No memory limit |
| R9 | No healthcheck |
| R10 | No restart policy |

To mark a finding as intended, add it to `~/.config/kage/config.toml`:

```toml
lang = "en"

[[allow]]
rule = "R4"
service = "proxy"
port = 8080
note = "public on purpose"
```

## Architecture
```mermaid
flowchart LR
  compose[compose files] --> scan
  docker[Docker daemon] --> dockerx --> scan
  scan --> rules --> report
  ufw[UFW config] --> firewall --> report
  report --> ui[terminal or JSON]
```
Details: [`docs/architecture.md`](docs/architecture.md). Only `internal/dockerx` talks to Docker.

## Security
- Compose files are read locally. kage has no network calls of its own, no cloud service and no telemetry.
- kage never reads the environment of a running container, and never prints the value of a variable: only its name. Parse errors do not quote the file either.
- A live scan needs access to the Docker socket. Membership of the `docker` group is equivalent to root.
- v0.1 only reads. It does not change firewall rules, containers or files.
- Threat model: [`THREAT_MODEL.md`](THREAT_MODEL.md). Reporting a problem: [`SECURITY.md`](SECURITY.md).

## Limits of v0.1
- Firewall support is UFW on Debian and Ubuntu. Other setups are reported as unsupported.
- **The live scan (`kage scan` without `--file`) has only been tested against a simulated Docker.** No real daemon was available where kage was built. Treat its results as unverified until you have compared them with `docker ps`.
- A port set by a variable (`"${PORT}:80"`) is shown as unreadable, not evaluated: kage does not expand variables or read `.env`.
- An allowlist entry matches by rule and service name. In a live scan, any container using that service name is covered.
- A port bound to one specific address (not `0.0.0.0`) is not reported by R1 or R4.
- No guardian, no Telegram alerts, no `fix` or `undo`: those come in v0.2 and v0.3.

## Cost
Nothing. kage runs on your machine.

## License
Apache-2.0. See [`LICENSE`](LICENSE). The names "Kage" and "kagebit" and the mascot are not covered by the code license.

## Credits
Built with [cobra](https://github.com/spf13/cobra), [Lip Gloss](https://github.com/charmbracelet/lipgloss),
the [Moby](https://github.com/moby/moby) client, [go.yaml.in/yaml](https://go.yaml.in/yaml/v3) and [BurntSushi/toml](https://github.com/BurntSushi/toml).
