<p align="center">
  <img src="docs/media/kage.svg" width="120" alt="Kage, the mascot: a small dark guardian shape with a mist rim">
</p>

<h1 align="center">Kage</h1>

<p align="center"><strong>Finds the Docker ports your firewall thinks it is blocking.</strong></p>

<p align="center">English · <a href="README.es.md">Español</a></p>

> Kage / `kagectl` is not related to tamnd/kage, a tool to clone websites.

**Status: v0.6.2.** Download it from [kagebit-kage.pages.dev](https://kagebit-kage.pages.dev), which also has the documentation (EN/ES). Only linux/amd64 is tested. `kagectl exposure` is tested with mocks, not live.

<p align="center">
  <a href="docs/media/demo-en.mp4"><img src="docs/media/demo-en.webp" alt="Video: kagectl scans a compose file, gives it an F for four open doors, and kagectl fix binds the ports to 127.0.0.1 until every door is closed"></a>
</p>

<p align="center"><sub>14 s. Click it to open the video with sound.</sub></p>

## What it is
`kagectl` is a command-line tool (Go, linux/amd64) that reads your Docker Compose files and your running containers and tells you which doors are open to the network, how serious each one is, and how to close it. It grades what it finds from A to F, can fix the compose file for you, and can watch Docker and message you on Telegram when a container opens a port to every interface.

It runs on your machine. No cloud service, no telemetry, and it costs nothing.

![Kage's page: four open doors with their ports, the real output of kagectl scan with grade F, and Kage in front of them](docs/media/readme-hero.png)

## The problem
Docker publishes ports in its own firewall chain, ahead of the rules UFW manages. A line like `"3306:3306"` in a compose file puts your database on every interface even when UFW says "deny incoming", so `ufw deny` does not protect a published port.

Why: Docker publishes a port with a DNAT rule in `PREROUTING`. After that the packet goes through the `FORWARD` chain, not `INPUT`, and Docker adds its own accept rules there. Your `INPUT` rules, and UFW's, never see it. Rules that must apply to published ports go in the `DOCKER-USER` chain. Source: <https://docs.docker.com/engine/network/packet-filtering-firewalls/>.

## Install
```
curl -fsSLO https://kagebit-kage.pages.dev/install.sh
sh install.sh
```
Read the script before you run it. You can also build it yourself.

**Build from source** (Go 1.27.5 or newer):
```
go build -o kagectl ./cmd/kagectl
```

**Local snapshot plus the install script** (GoReleaser v2.20.2: `go install github.com/goreleaser/goreleaser/v2@v2.20.2`):
```
goreleaser release --snapshot --clean
sh scripts/install.sh --from-dir dist                # user mode: ~/.local/bin/kagectl
sudo sh scripts/install.sh --system --from-dir dist  # system: /usr/local/bin/kagectl, root:root 0755
```
`scripts/install.sh` is short: read it before you run it.
- **Only scanning:** user mode, the default.
- **Using the guardian:** `--system`. `sudo kagectl guard on` refuses a binary that is not owned by root, and `/usr/local/bin/kagectl` is.

Without `--from-dir`, the copy of the script served by the site downloads from the site; the one in this repository holds a placeholder URL and refuses to run with it.

**SHA-256 limit.** The script checks the archive against `checksums.txt`. That only catches a corrupted download, not a tampered release, because `checksums.txt` comes from the same place as the archive. Release signing (cosign or minisign) is still pending.

**Platforms.** linux/amd64 is the only one tested. linux/arm64, darwin/amd64 and darwin/arm64 are compiled, untested.

**Packages.** The AUR package `kagectl-bin` (`packaging/aur/`) is ready for 0.6.2 and builds, but it is not published yet. The Homebrew formula (`packaging/homebrew/kagectl.rb`) still has PLACEHOLDER URLs and hashes.

Upgrading from 0.4.0 or earlier: the command was renamed from `kage` to `kagectl` in 0.4.1. See the [changelog](CHANGELOG.md).

## Usage
| Command | What it does |
|---|---|
| `kagectl scan --file compose.yml` | Checks a compose file; needs no Docker |
| `kagectl scan` | Checks running containers and the firewall |
| `kagectl scan ... --json` | Machine-readable output for scripts and CI |
| `kagectl scan ... --fail-on high` | Exit code 3 on a finding at or above the level |
| `kagectl doctor` | What kage can see on this machine |
| `kagectl fix -f compose.yml` | Binds open ports to 127.0.0.1 (diff, confirmation, backup) |
| `kagectl undo` | Undoes the last fix or closed door |
| `kagectl pair telegram` | Pairs your own Telegram bot (token typed in a hidden prompt) |
| `kagectl guard on` / `off` / `status` | Installs, removes or shows the guard service |
| `kagectl log` | What was done from Telegram |
| `kagectl exposure --ports 22,80,443` | Which ports of this machine's public IPv4 answer from the internet (needs pulse) |
| `kagectl --version` | Version, commit and build date (same as `kagectl version`) |

Flags: `--no-color`, `--lang en|es` (default: config file, then `$LANG`); `--file` can be repeated.

Real output (v0.4, hostname and paths anonymised), `kagectl scan --file compose.yml`, first findings:

```
$ kagectl scan --file compose.yml
kage · homelab · 5 services
Grade F  0/100

 CRIT  R1  Database port open to every interface
           cache :6379 · db :3306
           Docker publishes this port past UFW. Anyone who can reach the host can talk to your database.
           Bind it to localhost: "127.0.0.1:6379:6379", or remove the port and use an internal network.

 CRIT  R2  Docker socket mounted inside the container
           portainer
           Whoever controls this container controls Docker, and Docker is root on the host. Read-only does not help.
           Remove the mount. If the service really needs the Docker API, put a filtering socket proxy in front of it.
```

And `kagectl fix`, which shows the diff and keeps a backup:

```
$ kagectl fix -f compose.yml --yes
~/homelab/compose.yml:24
-    ports: ["6379:6379"]
+    ports: ["127.0.0.1:6379:6379"]
~/homelab/compose.yml:17
-    ports: ["3306:3306"]
+    ports: ["127.0.0.1:3306:3306"]
Written. Backup: ~/homelab/compose.yml.kage-20261121T130946Z.bak
Undo with: kagectl undo
```

Each finding carries a penalty (critical 25, high 12, medium 6, low 2). Medium and low findings count once per rule, however many services repeat them. The score starts at 100 and maps to a grade from A to F.

### Exit codes and CI
| Code | Meaning |
|---|---|
| 0 | Done |
| 1 | Runtime error |
| 2 | Usage error: unknown flag, value, argument or command; `kagectl fix` without `-f` |
| 3 | Findings at or above `--fail-on` |

`--fail-on critical|high|med|medium|low` works with `kagectl scan` live and with `--file`. Without it the exit code is 0 even when there are findings. Findings in the allowlist do not count.

```yaml
# GitHub Actions step: fails the job on a high or critical finding
- run: kagectl scan --file docker-compose.yml --fail-on high
```

`--json` follows [`docs/json-schema.json`](docs/json-schema.json). In live scans the `firewall` object has: `backend` (`ufw`, `iptables-nft`, `iptables-legacy`, `nftables`, `none`, `unknown`), `iptables`, `docker_backend` (only with Docker 28.1 or newer), `rules` (`read`, `needs_root`, `failed`) and `docker_user_rules` (a count; the raw rules are never printed).

### Marking a finding as intended
Add it to `~/.config/kage/config.toml`:

```toml
lang = "en"

[[allow]]
rule = "R4"
compose = "/srv/web/compose.yml"   # absolute path of the compose file (required since v0.2)
service = "proxy"
port = 8080
note = "public on purpose"
```

### Firewall without UFW
- kage detects the backend without root.
- It reads the live rules (read-only) only with `CAP_NET_ADMIN`, that is, with `sudo kagectl scan`. Otherwise `rules` is `needs_root`.
- `iptables` and `nft` are run by absolute path, from root-owned system directories only.

### `kagectl exposure` (v0.5: tested with mocks, not live)
Asks [pulse](https://github.com/kagebit/pulse) (private for now) to connect from the internet to ports of **this machine's public IPv4 address**. Without `--ports` it tests the TCP ports running containers publish beyond this machine (at most 16).
- **No default endpoint:** pulse is not deployed yet. Once it is, set `[pulse] endpoint = "https://…"` in `config.toml` (https only). Until then the command says so and sends nothing.
- **Before anything is probed** it asks pulse which address it sees (`/whoami`), shows that IP, the ports and what leaves the machine (only the list of ports), and asks. `--yes` skips the question; `--json` needs `--yes`.
- **The result is about the public IP as pulse sees it.** A VPN, a Tailscale exit node or a network different from your server's make it describe another address. Behind a shared NAT it describes everyone on that IP.
- **IPv4 only.** An IPv6-only connection gets an error.
- **Advisory:** the answer is only as trustworthy as the endpoint in `config.toml`. kagectl checks it against the contract and strips terminal escapes from its text, but a hostile endpoint could still lie.
- **Tested with mocks only:** a fake pulse that follows the shared contract (`internal/exposure/testdata/contract`, a byte-identical copy of `pulse/contract`; `scripts/sync-pulse-contract.sh`). It has never run against a real pulse.

## Rules
Rules, texts and thresholds live in [`rules/rules.yaml`](rules/rules.yaml).

| Rule | Severity | Checks |
|---|---|---|
| R1 | critical | Database port published on every interface |
| R2 | critical | Docker socket mounted in a container |
| R3 | critical | Privileged container |
| R4 | high | Any other port published on every interface (80 and 443 excepted) |
| R5 | high | Host network mode |
| R6 | high | Secret written in plain text in the compose file (only the variable name is shown, never the value) |
| R7 | medium | Image tagged `latest` or untagged |
| R8 | medium | No memory limit |
| R9 | low | No healthcheck |
| R10 | low | No restart policy |

## Telegram guard
kage can watch Docker and message you on Telegram when a container opens a port to every interface (R1, R4). You use your own bot; kage only makes outgoing requests (long polling), so it never opens a port. Docker start events are read as a stream, with no polling.

```bash
kagectl pair telegram     # asks for the bot token (hidden), then a code you send to the bot
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl   # the service only runs a root-owned binary
sudo /usr/local/bin/kagectl guard on     # installs a systemd service that runs as you, not as root
kagectl guard status
sudo kagectl guard off
```

Each alert has buttons:

| Button | What it does |
|---|---|
| **Stop** | `docker stop` on the container |
| **Close door** | Adds its own rules to `DOCKER-USER`, tagged `kage:<id>`; networks listed in `[network] allow` in `config.toml` can still reach it (see [limits](#honest-limits)) |
| **It's intended** | Adds an allowlist entry bound to the compose file |
| **Tomorrow** | Silences the alert for 24 h |
| **Fix at the root** | Shows the diff first; a second signed button writes the fix and runs `docker compose up -d <service>` |

Buttons are signed (HMAC), work for 10 minutes, work once, and only in the paired chat (private chats only). Nothing typed in Telegram is ever run. Everything done from Telegram goes to `kagectl log`.

**The token** is only typed in a hidden prompt (or exported as `KAGE_TELEGRAM_TOKEN`). It is stored in `~/.config/kage/secrets` (mode 600), never in `config.toml` and never in logs or error messages.

How to test it with a real bot: [`docs/manual-test-telegram.md`](docs/manual-test-telegram.md) (in Spanish).

## Architecture
```mermaid
flowchart LR
  cli["cmd/kagectl"] --> scan["internal/scan"]
  cli --> guard["internal/guard"]
  cli --> exposure["internal/exposure"]
  cli --> ui["internal/ui<br/>terminal, JSON"]

  compose[("compose files")] --> scan
  docker[("Docker daemon")] --> dockerx["internal/dockerx"]
  dockerx --> scan
  scan --> rules["internal/rules<br/>rules.yaml"]
  scan --> firewall["internal/firewall"]
  config["internal/config<br/>config.toml, secrets"] --> scan

  dockerx -- "start events" --> guard
  guard --> rules
  guard --> telegram["internal/notify/telegram"]
  guard --> actions["internal/actions<br/>signed buttons, undo log"]
  actions --> dockerx
  actions --> firewall
  actions --> compose
  telegram <--> tg(["Telegram API"])
  exposure <--> pulse(["pulse"])
```
Only `internal/dockerx` talks to Docker, only `internal/notify/telegram` talks to Telegram, and only `internal/actions` changes the system. Details: [`docs/architecture.md`](docs/architecture.md) (in Spanish).

## Security
- Compose files are read locally. No cloud service and no telemetry. The only network calls of its own are the guard's outgoing requests to the Telegram API (only once you pair it) and `kagectl exposure` (only with a configured endpoint, after you confirm).
- kage never reads the environment of a running container and never prints the value of a variable, only its name. Parse errors do not quote the file either.
- A live scan needs access to the Docker socket. Membership of the `docker` group is equivalent to root.
- `kagectl scan` only reads. `kagectl fix` edits the compose file you name, after a diff and a confirmation. The guard acts only from a signed button.
- **Least privilege:** the guard service runs as your user, in the `docker` group, not as root. Its systemd unit uses `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=read-only`, `PrivateTmp=yes` and a `CapabilityBoundingSet` of only `CAP_NET_ADMIN` (the single ambient capability, since v0.3), with write access only to its own config and state directories and `/run/xtables.lock`.
- Secrets live in a separate file (mode 600), never in config, logs or `--json`.
- Threat model: [`THREAT_MODEL.md`](THREAT_MODEL.md). Reporting a problem: [`SECURITY.md`](SECURITY.md).

## Honest limits
- **Close door** works fully only with **iptables-nft**, where `CAP_NET_ADMIN` alone is enough. With **iptables-legacy** a non-root process cannot open `/run/xtables.lock`, so the button is not offered there; only `sudo kagectl undo` works, as root.
- The v0.3 Close door was tested on a disposable VM (2026-11-20, [`docs/vm-results-2026-11-20.md`](docs/vm-results-2026-11-20.md), in Spanish) with iptables-nft: rules created, outside traffic blocked, allowed networks and Tailscale passed, container egress kept, `undo` left the chains identical. On that VM the action was run through a test tool with the service's code and permissions, **not** from the Telegram button, and the block was checked from the host, not from a phone on Wi-Fi. It has not run on a production machine. IPv6 rules are not touched.
- The guard service runs with `PrivateTmp=yes`, so it cannot read compose files under `/tmp`: a service started from there is reported as "started with docker run" (no allowlist or fix buttons). A scan you run by hand is not affected.
- **The guard's automatic tests use a simulated Docker and a simulated Telegram.** A manual test with a real bot and real Docker was run on 2026-11-19 (v0.2): pairing, alerts, Stop, It's intended, forwarded and expired buttons, the action log. Close door and Fix at the root have no recorded test from a real Telegram chat. Steps: [`docs/manual-test-telegram.md`](docs/manual-test-telegram.md).
- Only linux/amd64 is tested. Docker's nftables backend is not verified. The live scan has integration tests against a real Docker daemon on linux/amd64; compare its results with `docker ps` on your own setup.
- `kagectl exposure`: IPv4 only, tested with mocks only (pulse is not deployed), no default endpoint.
- A port set by a variable (`"${DB_PORT}:5432"`) counts as open unless the file gives a loopback address. kage never reads `.env`, so it assumes the variable holds a port number. If the address or the container port is a variable, the entry is shown as unreadable.
- An allowlist entry covers one service of one compose file. Containers started with `docker run` cannot be allowlisted.
- A port bound to one specific address (not `0.0.0.0`) is not reported by R1 or R4.

## Build and test
```
go test ./...                       # no Docker needed
go test -tags integration ./...     # needs Docker
goreleaser release --snapshot --clean
```
Integration tests create only containers labelled `kage.test` and remove only those. One test briefly publishes a busybox `httpd` (empty directory) on 0.0.0.0 of the machine that runs it. The snapshot build uses `-trimpath`, `-buildvcs=false` and fixed file times, so archives are reproducible. Contributing: [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Versions
Full history in [`CHANGELOG.md`](CHANGELOG.md). Tags: v0.1.0-rc.1, v0.1.0, v0.2.0, v0.3.0, v0.4.0, v0.4.1, v0.4.2, v0.5.0 (no public release yet).

## License and credits
Apache-2.0. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE). Third-party modules and fonts: [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). The names "Kage" and "kagebit" and the mascot are not covered by the code license ([`TRADEMARKS.md`](TRADEMARKS.md)).

Built with [cobra](https://github.com/spf13/cobra), [Lip Gloss](https://github.com/charmbracelet/lipgloss), the [Moby](https://github.com/moby/moby) client, [go.yaml.in/yaml](https://go.yaml.in/yaml/v3) and [BurntSushi/toml](https://github.com/BurntSushi/toml).
