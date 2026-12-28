# Changelog

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow [SemVer](https://semver.org/).

## [Unreleased]

## [0.6.2] - 2026-12-28

### Changed
- Grade: medium and low findings now cost points once per rule, not once per service, so a homelab with
  many containers no longer drops to 0 on hygiene alone. Critical and high still count in every service.
  Also in the web checker.

### Fixed
- The hint to read the firewall rules says what to do when `sudo` cannot find `kagectl`.
- The "Debian and Ubuntu only" firewall warning is translated.
- Services that share a name are listed by container name.

## [0.6.1] - 2026-12-28

### Fixed
- A port whose host number comes from a variable (`"${DB_PORT}:5432"`, `"${WEB_PORT:-8080}:80"`) now counts
  in the findings and the grade. It was only listed as unreadable, so an open database could go unnoticed. It
  stays unreadable when the address or the container port is the variable. `kagectl fix` does not rewrite it.
- The same in the compose checker on the web page.
- The README in the release archives described an older version.

## [0.6.0] - 2026-12-28

- `kagectl mcp`: a read-only scan tool for AI agents.
- The web page offers the downloads, a live compose checker and `setup.md` for agents.
### Added
- `kagectl mcp`: a Model Context Protocol server over stdio with one read-only tool, `scan`, which returns the
  same JSON report as `kagectl scan --json` (running containers, or compose files). It changes nothing.

## [0.5.0] - 2026-11-21
**`kagectl exposure` is tested with mocks, not tested live:** pulse is not deployed, so it has only run
against a fake pulse that follows the shared contract.
### Added
- `kagectl exposure [--ports 22,80] [--json] [--yes]`: asks pulse to connect from the internet to ports of
  this machine's public IPv4 address. Without `--ports`, the TCP ports running containers publish beyond
  this machine (at most 16). It first asks pulse which address it sees (`POST /whoami`) and shows that IP,
  the ports and what leaves the machine (only the port list), warns that a VPN, a Tailscale exit node or
  another network change the answer, and asks; `--json` needs `--yes`. IPv4 only, said in the prompt, the
  output and the README. A probed IP different from the confirmed one is reported.
- `[pulse] endpoint` in `config.toml`: https only (plain http only for loopback), no credentials, path or
  query; redirects are never followed. **No default** until pulse is deployed: the command says so and sends nothing.
- `internal/exposure`: the pulse client. Strict decoding (unknown fields, unknown states, unasked or repeated
  ports, IPv6 or invalid addresses are refused), 64 KiB answer limit, 20 s timeout, `Retry-After` for 429
  (`rate_limited`, `daily_limit`).
- Shared contract with pulse in `internal/exposure/testdata/contract/` (JSON Schema plus examples, byte-identical
  to `pulse/contract`, `scripts/sync-pulse-contract.sh`); the tests parse every example and validate the `--json`
  output against it, and fail if the copy drifts from a pulse checkout next to this one; both repositories pin
  the files by sha256.
### Security (review and audit of 0.5.0)
- Server text that reaches the terminal is sanitised: region names must look like `eu-south-2`, error codes like
  `rate_limited`, messages lose control and format characters and are capped at 200 bytes; `Retry-After` is capped at 48 h.
- Every requested port must have a result. The IP, what leaves and the VPN/Tailscale warning are shown with `--yes`
  too; the prompt says that `/whoami` already reached pulse. No answer on stdin is an error, not a silent "no".

## [0.4.2] - 2026-11-21
### Added
- `kagectl --version` (and `-v`): prints the same line as `kagectl version`. Release builds add the commit and the commit date through GoReleaser ldflags (`main.commit`, `main.date`), e.g. `kagectl 0.4.1 (commit 8ce6b99, built 2026-11-21T00:00:00Z)`; a plain `go build` still prints `kagectl dev`.

## [0.4.1] - 2026-11-21
### Changed
- Renamed the command to `kagectl`: binary and `go build ./cmd/kagectl`, archives `kagectl_<version>_<os>_<arch>`, `install.sh` targets `~/.local/bin/kagectl` and (`--system`) `/usr/local/bin/kagectl`, Homebrew formula `kagectl`, AUR package `kagectl-bin`, help, version output, every hint and the Telegram texts (EN and ES). Unchanged: the Kage name and mascot, the Go module `github.com/kagebit/kage`, `~/.config/kage` and `~/.local/state/kage`, the `kage-guard` service name, the `KAGE_*` environment variables, rule ids and the `kage:<id>` iptables tag, so no migration is needed. A guard installed with 0.4.0 still runs `/usr/local/bin/kage`: install `kagectl`, then run `sudo kagectl guard off` and `sudo kagectl guard on` so the unit points at it and restarts.
- R6 `ignore_values` in `rules/rules.yaml` (`0`, `1`, `true`, `false`, `yes`, `no`, `on`, `off`; trimmed, case-insensitive): the switch values that are settings, not secrets, now come from the rule file instead of Go code, so compose-city gets them through `npm run sync`. The parser still stores only a boolean, never the value.
- Upgrading from v0.4.0: `install.sh` installs `kagectl` and leaves the old `kage` binary in place; remove it with `rm ~/.local/bin/kage` (user mode) or `sudo rm /usr/local/bin/kage` (`--system`).


## [0.4.0] - 2026-11-20
### Added
- `kage scan --fail-on critical|high|med|medium|low` (live and `--file`): exit code 3 when a finding at or above the threshold exists. Allowlisted findings do not count. Without it the exit code stays 0.
- Stable exit codes: 0 ok, 1 runtime error, 2 usage error, 3 findings at or above `--fail-on`.
- `docs/json-schema.json` for `kage scan --json`, checked by tests against live and `--file` output.
- Firewall without UFW: backend detected without root (ufw, iptables-nft, iptables-legacy, nftables, none, unknown); live rules read read-only only with `CAP_NET_ADMIN`; new JSON fields `iptables`, `docker_backend` (Docker 28.1 or newer), `rules` and `docker_user_rules` (a count).
- Integration tests against a real Docker daemon (`go test -tags integration ./...`): only containers labelled `kage.test` are created and removed.
- `scripts/install.sh` (`--system`, `--from-dir`), GoReleaser v2.20.2 snapshot config with reproducible flags, and Homebrew and AUR files in `packaging/` (PLACEHOLDER URLs and hashes, nothing published).
- `scripts/gen-terminal.sh` and a terminal fixture with real v0.4 output.
### Changed
- Raw firewall rules never appear in `--json`; `iptables` and `nft` run by absolute root-owned path.
- `install.sh` validates the version, accepts https only, one archive and a regular file.
### Known limits
- Close door needs iptables-nft for the guard service. With iptables-legacy, a non-root process with `CAP_NET_ADMIN` (even plus `CAP_NET_RAW`) cannot open `/run/xtables.lock` (root:root 0600), so the button is not offered there; `sudo kage undo` still works as root. Measured on a disposable VM (2026-11-20). With iptables-nft, `CAP_NET_ADMIN` alone is enough.
- The guard service runs with `PrivateTmp=yes`, so it cannot read compose files under `/tmp`: a service started from there is reported as "started with docker run" (no allowlist or fix buttons). `kage scan` run by hand is not affected.
- No release is published. The SHA-256 check only catches corrupted downloads, not a tampered release; signing (cosign or minisign) is pending before publishing.
- Only linux/amd64 is tested. linux/arm64, darwin/amd64 and darwin/arm64 are compiled, untested.
- The v0.3 "Close door" has never been run on a real machine.
- `kage exposure` moved to v0.5 (depends on pulse).

## [0.3.0] - 2026-11-20
### Added
- `kage fix -f <compose>`: binds the open ports (R1/R4 on every interface, not allowed) to 127.0.0.1, editing only those lines; shows the diff, asks, keeps a backup next to the file. Symlinks refused.
- `kage undo`: restores the last fix (only if the file is still what the fix wrote) or reopens the last closed door.
- Telegram: **Close door** (rules of its own in `DOCKER-USER`, tagged `kage:<id>`, matching the original port with conntrack; `iptables-save` before, verification after, `iptables-restore` on failure or after a crash) and **Fix at the root** (diff shown first; a second signed button writes the fix and runs `docker compose up -d <service>`).
- `[network] allow` in `config.toml`: networks that still reach a closed door.
### Changed
- The guard service gets `CAP_NET_ADMIN` as an ambient capability and write access to `/run/xtables.lock`.

## [0.2.0] - 2026-11-16
### Added
- `kage guard run|on|off|status`: watches Docker start events (no polling) and alerts the paired Telegram chat when a container opens a port to every interface (R1, R4). `guard on` installs a hardened systemd system service that runs as the invoking user.
- `kage pair telegram`: hidden token prompt or `KAGE_TELEGRAM_TOKEN`, checked with `getMe`, paired with a six-digit code shown in the terminal, private chats only.
- Buttons Stop, It's intended and Tomorrow: HMAC-signed, single use, 10 minutes, only from the paired chat; closed menu, nothing typed is ever run.
- `kage log`: actions taken from Telegram (`~/.local/state/kage/actions.log`, JSON lines, 0600).
- Own minimal Telegram client (long polling, outgoing only); errors never carry the token.
- `docs/manual-test-telegram.md` for the test with a real bot.
### Changed
- **Breaking:** allowlist entries need `compose`, the absolute path of the compose file. v0.1 entries are refused with a message that says how to fix them.
### Security
- `guard on` creates directories as the user (never `mkdir`/`chown` as root under HOME) and refuses a binary that anyone but root can rewrite.
- Compose labels inherited from the image are not trusted, and a compose file must define the service and port before an allowlist entry applies.
- Alert fields from labels are clipped; allow entries with control characters are refused; secrets are checked on the open file, owner included; pairing stops after 5 wrong codes; more systemd sandboxing.
- Fixed the v0.1 audit finding: an allowlist entry no longer covers a service of the same name in another project or a plain `docker run` container.
- THREAT_MODEL: vectors for the bot token, forwarded buttons and replay, with the tests that cover them.

## [0.1.0] - 2026-11-16
### Fixed (code review)
- Live scan: ports assigned by the daemon (`docker run -P`) were not read; a failed inspect silently dropped the container.
- Secrets with a default (`${VAR:-secret}`) and non-string values passed R6.
- A port set by a variable aborted the whole scan; it is now reported as unreadable.
- The Docker socket mounted through a parent directory, a rootless path or a variable was missed by R2.
- `privileged: yes`, `mem_limit: 0` and `healthcheck: NONE` were misread.
- `--lang` could lose to the config file. Unknown keys in the config file are now an error.
### Fixed (security audit)
- Huge port ranges could exhaust memory: capped at 1024 ports per entry and 4096 per file.
- YAML errors quoted the file, which could leak part of a secret.
- Malformed environment entries were printed as if they were names.
- Control characters in image names, hostnames and notes reached the terminal.
- With no home directory, the config was read from the working directory.
- Reading a named pipe blocked forever.

## [0.1.0-rc.1] - 2026-11-15
### Added
- `kage scan --file`: static check of compose files with rules R1 to R10, a 0 to 100 score and a grade from A to F.
- `kage scan`: the same rules on running containers, plus whether UFW is being bypassed.
- `--json`, `--no-color` and `--lang en|es`.
- `kage doctor` and `kage version`.
- Allowlist in `~/.config/kage/config.toml`.
- `rules/rules.yaml` as the single source of rules, texts and scoring, with three reference examples.
