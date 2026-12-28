---
title: Troubleshooting
description: Problems documented in kage's sources, each with its symptom, cause and fix.
---

Only problems that appear in the repository's code, tests or docs are listed here.

## "cannot reach Docker"

- **Symptom:** a live `kagectl scan` stops with `cannot reach Docker. To check a compose file without it: kagectl scan --file docker-compose.yml`. `kagectl exposure` without `--ports` says it cannot reach Docker too.
- **Cause:** a live scan needs access to the Docker socket. The message does not say whether Docker is stopped or your user cannot open the socket.
- **Fix:** check that Docker is running and that your user may use it. Be aware that membership of the `docker` group is equivalent to root. Without Docker you can still scan a file (`--file`) or give ports to `exposure` with `--ports`. `kagectl doctor` shows what kagectl can see.

## `sudo kagectl guard on` refuses the binary

- **Symptom:** the message says the binary (or a folder above it) can be changed by a user other than root.
- **Cause:** the service runs the binary with access to Docker, which is root in practice, so it must not be rewritable by you.
- **Fix:** install it root-owned and run that copy:
  ```bash
  sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl
  sudo /usr/local/bin/kagectl guard on
  ```

## `guard on` says to use sudo, or refuses root

- **Symptom:** `this writes /etc/systemd/system/kage-guard.service: run it with sudo`, or `run it with sudo from your own account: the guard runs as you, never as root`.
- **Cause:** the unit is a system file, but the service must run as the user who paired Telegram.
- **Fix:** run `sudo kagectl guard on` from your own account, not from a root shell.

## The guard cannot read my compose file under `/tmp`

- **Symptom:** an alert says the container was "started with docker run" and has no **It's intended** or **Fix at the root** buttons, although you started it with compose.
- **Cause:** the service runs with `PrivateTmp=yes`, so it cannot see `/tmp`.
- **Fix:** keep compose projects outside `/tmp`. A scan you run by hand is not affected.

## No "Close door" button, or `needs_root`

- **Symptom:** alerts have no **Close door**; or `kagectl scan` shows rules as `needs_root`.
- **Cause (button):** with iptables-legacy, a non-root process cannot open `/run/xtables.lock` (root:root 0600), even with `CAP_NET_RAW`, so the button is not offered to the guard. The button also needs `iptables` and `CAP_NET_ADMIN`.
- **Cause (`needs_root`):** live rules are read only with `CAP_NET_ADMIN`.
- **Fix:** `iptables --version` shows `nf_tables` or `legacy`. With iptables-nft the guard has what it needs. For reading rules, run `sudo kagectl scan`. With legacy, closing and reopening are done as root: `sudo kagectl undo` works. See [Firewall](/docs/firewall/).

## "Fix at the root" does not appear

- **Cause:** the button is offered only when the guard runs in a terminal. Under the systemd unit, the home directory is read-only, so the guard could not write the compose file.
- **Fix:** run `kagectl fix -f compose.yml` in a terminal.

## Telegram "Conflict" or pairing says the guard is reading the bot

- **Symptom:** `kagectl pair telegram` fails with `the guard is reading this bot right now; run sudo kagectl guard off, pair, then sudo kagectl guard on`. Two guards polling the same bot cause the same Telegram `Conflict` error.
- **Cause:** Telegram allows one reader per bot, and the guard is it.
- **Fix:** turn the guard off, pair, turn it on. Do not run two guards on the same bot.

## "the button key in the secrets file is missing or damaged"

- **Fix:** run `kagectl pair telegram` again. It generates a new key, so older buttons stop working. If the guard says "not paired", pair first.

## `config: unknown setting "..."` or `allow entry N: ...`

- **Cause:** `config.toml` has a key kagectl does not know (typos would silently change what is reported), or an `[[allow]]` entry misses `rule`, `service` or an absolute `compose` path.
- **Fix:** correct the key (see [Configuration](/docs/configuration/)). For `[network] allow`, use networks like `192.168.1.0/24`; `/0` is refused.

## `kagectl exposure`: "no pulse endpoint configured"

- **Cause:** there is no default endpoint, because pulse is not deployed yet. Nothing was sent.
- **Fix:** once an endpoint exists, set `[pulse] endpoint = "https://…"` in `config.toml`. See [Exposure](/docs/exposure/).

## `kagectl exposure`: other errors

- `--json asks nothing: add --yes`: `--json` needs `--yes`.
- `no answer on stdin: add --yes`: the question could not be read; use `--yes`.
- `ipv6_unsupported`: you connect over IPv6 only; pulse tests IPv4.
- `rate_limited` and `daily_limit`: the per-client limit or the region's daily cap was hit; try later (kagectl shows the wait pulse asks for).

## A port set by a variable is "unreadable"

- **Cause:** the address or the container port is a variable, as in `"${BIND}:5432:5432"`, and kagectl never reads `.env`. A variable that only sets the host port, as in `"${DB_PORT}:5432"`, is judged as an open port.
- **Fix:** write the port literally to have it checked.
