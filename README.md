# kage

> Your Docker port guardian. · [Español](README.es.md)

> Kage / `kagectl` is not related to tamnd/kage, a tool to clone websites.

**Status: v0.5.0, tagged locally, not published. `kagectl exposure` is tested with mocks, not tested live.** No release archives exist yet; build from source (`go build ./cmd/kagectl`).

Docker publishes ports in its own firewall chain, ahead of the rules UFW manages. A line like
`"3306:3306"` in a compose file puts your database on every interface even when UFW says "deny incoming".
kage reads your compose files and your running containers, tells you which doors are open and how to close them.

A terminal recording will go here once there is a release to record.

## Demo
Coming soon.

## Install
No release is published yet, so there is no download. Two ways work today.

Build from source (Go 1.27 or newer):
```
go build -o kagectl ./cmd/kagectl
```
Or build a local snapshot and install it with the script (GoReleaser v2.20.2: `go install github.com/goreleaser/goreleaser/v2@v2.20.2`):
```
goreleaser release --snapshot --clean
sh scripts/install.sh --from-dir dist                # to ~/.local/bin/kagectl
sudo sh scripts/install.sh --system --from-dir dist  # to /usr/local/bin/kagectl, root:root 0755
```
`scripts/install.sh` is short: read it before you run it. Which one to use:
- **Only scanning:** the default, `~/.local/bin`.
- **Using the guardian:** `--system`. `sudo kagectl guard on` refuses a binary that is not owned by root, and `/usr/local/bin/kagectl` is.

Without `--from-dir` the script downloads from a URL that is a PLACEHOLDER until a public release exists, and it refuses to run with it.

**SHA-256 limit.** The script checks the archive against `checksums.txt`. That only catches a corrupted download, not a tampered release, because `checksums.txt` comes from the same place as the archive. Release signing (cosign or minisign) is pending and comes before publishing.

**Platforms.** linux/amd64 is the only one tested. linux/arm64, darwin/amd64 and darwin/arm64 are compiled, untested.

**Packages.** A Homebrew formula (`packaging/homebrew/kagectl.rb`) and an AUR PKGBUILD (`packaging/aur/PKGBUILD`) are prepared with PLACEHOLDER URLs and hashes. Nothing is published.

## Usage
```
kagectl scan --file docker-compose.yml   # check a compose file; needs no Docker
kagectl scan                             # check running containers and the firewall
kagectl scan --file compose.yml --json   # for scripts and CI
kagectl doctor                           # what kage can see on this machine
kagectl exposure --ports 22,80,443       # which ports of this machine's public IPv4 answer from the internet (needs pulse)
kagectl --version                        # version, commit and build date (same as `kagectl version`)
```

### `kagectl exposure` (v0.5: tested with mocks, not tested live)
Asks [pulse](https://github.com/kagebit/pulse) to connect from the internet to ports of **this machine's public
IPv4 address**. Without `--ports` it tests the TCP ports running containers publish beyond this machine (at most 16).
- **No default endpoint:** pulse is not deployed yet. Once it is, set `[pulse] endpoint = "https://…"` in
  `config.toml` (https only). Until then the command says so and sends nothing.
- **Before anything is probed** it asks pulse which address it sees (`/whoami`), shows that IP, the ports and
  what leaves the machine (only the list of ports), and asks. `--yes` skips the question; `--json` needs `--yes`.
- **The result is about the public IP as pulse sees it.** A VPN, a Tailscale exit node or a network different
  from your server's make it describe another address. Behind a shared NAT it describes everyone on that IP.
- **IPv4 only.** An IPv6-only connection gets an error.
- **Advisory:** the answer is only as trustworthy as the endpoint in `config.toml`. kagectl checks it against the
  contract and strips terminal escapes from its text, but a hostile endpoint could still lie.
- **Tested with mocks only:** a fake pulse that follows the shared contract (`internal/exposure/testdata/contract`,
  a byte-identical copy of `pulse/contract`; `scripts/sync-pulse-contract.sh`). It has never run against a real pulse.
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
compose = "/srv/web/compose.yml"   # absolute path of the compose file (required since v0.2)
service = "proxy"
port = 8080
note = "public on purpose"
```

## Exit codes and CI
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

## Firewall without UFW
- kage detects the backend without root.
- It reads the live rules (read-only) only with `CAP_NET_ADMIN`, that is, with `sudo kagectl scan`. Otherwise `rules` is `needs_root`.
- `iptables` and `nft` are run by absolute path, from root-owned system directories only.

Why Docker bypasses the firewall: Docker publishes a port with a DNAT rule in `PREROUTING`. After that the packet goes through the `FORWARD` chain, not `INPUT`, and Docker adds its own accept rules there. Your `INPUT` rules, and UFW's, never see it. Rules that must apply to published ports go in the `DOCKER-USER` chain. Source: <https://docs.docker.com/engine/network/packet-filtering-firewalls/>.

## Build and test
```
go test ./...                       # no Docker needed
go test -tags integration ./...     # needs Docker
goreleaser release --snapshot --clean
```
- Integration tests create only containers labelled `kage.test` and remove only those. One test briefly publishes a busybox `httpd` (empty directory) on 0.0.0.0 of the machine that runs it.
- The snapshot build uses `-trimpath`, `-buildvcs=false` and fixed file times, so archives are reproducible.

`kagectl exposure` moved to v0.5, because it depends on pulse.

## Guard and Telegram alerts (v0.2)
kage can watch Docker and message you on Telegram when a container opens a port to every interface. You use your own bot; kage only makes outgoing requests (long polling), so it never opens a port.

```bash
kagectl pair telegram     # asks for the bot token (hidden), then a code you send to the bot
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl   # the service only runs a root-owned binary
sudo /usr/local/bin/kagectl guard on     # installs a systemd service that runs as you, not as root
kagectl guard status
kagectl log               # what was done from Telegram
kagectl fix -f compose.yml   # bind open ports to 127.0.0.1 (diff, confirmation, backup)
kagectl undo              # undo the last fix or closed door
sudo kagectl guard off
```

Each alert has buttons: **Stop** (`docker stop`), **It's intended** (adds an allowlist entry bound to the compose file) and **Tomorrow** (silence for 24 h). Buttons are signed, work for 10 minutes, work once, and only in the paired chat. Nothing typed in Telegram is ever run. The token lives in `~/.config/kage/secrets` (mode 600) or in `KAGE_TELEGRAM_TOKEN`.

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
- Compose files are read locally. No cloud service and no telemetry. The only network calls of its own are the guard's outgoing requests to the Telegram API, and only once you pair it.
- kage never reads the environment of a running container, and never prints the value of a variable: only its name. Parse errors do not quote the file either.
- A live scan needs access to the Docker socket. Membership of the `docker` group is equivalent to root.
- `kagectl scan` only reads. `kagectl fix` edits the compose file you name, after a diff and a confirmation. The guard acts only from a signed button: stop a container, append to `config.toml`, add its own tagged rules to `DOCKER-USER` (Close door) or write a fix (Fix at the root).
- The guard service runs as your user in the `docker` group, with `NoNewPrivileges`, `ProtectSystem=strict` and `CAP_NET_ADMIN` as the only capability (ambient, since v0.3).
- Threat model: [`THREAT_MODEL.md`](THREAT_MODEL.md). Reporting a problem: [`SECURITY.md`](SECURITY.md).

## Limits
- Firewall backends detected: UFW, iptables-nft, iptables-legacy and nftables. Live rules are read only for iptables, and only with `CAP_NET_ADMIN`. Docker's nftables backend is not verified.
- The live scan is covered by integration tests against a real Docker daemon on linux/amd64. Compare its results with `docker ps` on your own setup.
- A port set by a variable (`"${PORT}:80"`) is shown as unreadable, not evaluated: kage does not expand variables or read `.env`.
- An allowlist entry covers one service of one compose file. Containers started with `docker run` cannot be allowlisted.
- **The guard has only been tested with a simulated Docker and a simulated Telegram.** The real check is [`docs/manual-test-telegram.md`](docs/manual-test-telegram.md).
- A port bound to one specific address (not `0.0.0.0`) is not reported by R1 or R4.
- Closing a door (`DOCKER-USER`, v0.3) has never been run on a real machine; the manual test on a disposable machine is pending. IPv6 rules are not touched.

## Cost
Nothing. kage runs on your machine.

## License
Apache-2.0. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE). Third-party modules and fonts: [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). The names "Kage" and "kagebit" and the mascot are not covered by the code license ([`TRADEMARKS.md`](TRADEMARKS.md)).

## Credits
Built with [cobra](https://github.com/spf13/cobra), [Lip Gloss](https://github.com/charmbracelet/lipgloss),
the [Moby](https://github.com/moby/moby) client, [go.yaml.in/yaml](https://go.yaml.in/yaml/v3) and [BurntSushi/toml](https://github.com/BurntSushi/toml).
