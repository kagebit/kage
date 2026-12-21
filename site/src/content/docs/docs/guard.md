---
title: Guard and Telegram
description: The kage-guard systemd service, the alert buttons, how buttons are signed, the allowlist, the action log and undo.
---

The guard watches Docker and messages you on Telegram when a container opens a port to every interface (rules R1 and R4). You use your own bot. kage only makes outgoing requests (long polling), so it never opens a port. Docker start events are read as a stream; on every reconnection and every 5 minutes the guard also re-checks the running containers.

## Turn it on

```bash
kagectl pair telegram                                                   # token in a hidden prompt, then a code
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl   # the service only runs a root-owned binary
sudo /usr/local/bin/kagectl guard on
kagectl guard status
sudo kagectl guard off
```

- `guard on` writes and starts the systemd unit `kage-guard.service`. It must be run with `sudo` from your own account.
- `guard off` stops it and removes the unit. Your config, pairing and action log stay.
- `guard status` shows the service state, whether Telegram is paired (never the token or the chat id) and how many actions are logged.

If the binary, or any folder above it, can be changed by someone other than root, `guard on` refuses and tells you how to install it root-owned. The reason: the service runs the binary with access to Docker, which is root in practice.

## The service

The unit runs as **your user**, not as root, with the `docker` group added. It is hardened:

| Setting | Value |
|---|---|
| `NoNewPrivileges` | yes |
| `ProtectSystem` | strict |
| `ProtectHome` | read-only |
| `ReadWritePaths` | `~/.config/kage`, `~/.local/state/kage` and, if it exists, `/run/xtables.lock` |
| `CapabilityBoundingSet` / `AmbientCapabilities` | only `CAP_NET_ADMIN` |
| `PrivateTmp` | yes |

It also applies a system call filter and other `Protect*` and `Restrict*` options (see the unit in `internal/service/systemd.go`). The docker group is equivalent to root: the unit limits what the process itself can do, not what the Docker socket allows.

:::caution
Because of `PrivateTmp=yes`, the guard cannot read compose files under `/tmp`. A service started from there is reported as "started with docker run", with no allowlist or fix buttons. A scan you run by hand is not affected.
:::

## The alert and its buttons

Each alert names the host, the rule, the service, the port and where it came from. Buttons:

| Button | What it does |
|---|---|
| **Stop** | Runs `docker stop` on the container. |
| **Close door** | Adds its own rules to the `DOCKER-USER` chain, tagged `kage:<id>`. Networks in `[network] allow` can still reach the port. See [Firewall](/docs/firewall/). |
| **It's intended** | Adds an allowlist entry bound to the compose file. |
| **Tomorrow** | Silences the alert for 24 hours. |
| **Fix at the root** | Shows the diff first; a second button writes the fix and runs `docker compose up -d <service>`. |

Not every button always appears:

- **It's intended** and **Fix at the root** need a compose file. A container started with `docker run` only gets Stop, Tomorrow and (when possible) Close door.
- **Close door** is offered only if the guard may change the firewall: `iptables` present and `CAP_NET_ADMIN`. With iptables-legacy it is not offered to a non-root guard.
- **Fix at the root** is offered only when the guard runs in a terminal, not under the systemd unit: the home directory is read-only there, so the unit could not write the compose file. Use `kagectl fix` in a terminal instead.

## Signed buttons

- A button carries only a short signed token, not the action. What it does is stored locally on your machine, tied to the token's nonce, so forwarding or editing a message cannot change the action.
- The token is signed with HMAC-SHA256 using a local key (stored in the secrets file), checked in constant time. The signature covers the button type, the nonce, the chat and the expiry.
- It works for 10 minutes and once. The message is edited afterwards and loses its buttons.
- It works only in the paired chat, and only a private chat can be paired. A press from another chat does nothing and does not spend the real button.
- Nothing typed in Telegram is ever run. The actions are a closed menu (stop, allow, snooze, close, fix) and names never go through a shell.
- Running `kagectl pair telegram` again generates a new key, so older buttons stop working.

The pairing code is six digits, shown only in your terminal; pairing waits 5 minutes and stops after five wrong codes.

## Allowlist

"It's intended" adds a `[[allow]]` entry to `config.toml` (see [Configuration](/docs/configuration/)). It covers one service of one compose file. Entries need the absolute path of that compose file.

## Action log and undo

Everything done from Telegram goes to an append-only log, `~/.local/state/kage/actions.log`, with the time, actor, action and what is needed to undo it. It never contains tokens or variable values.

```bash
kagectl log     # what was done from Telegram
kagectl undo    # undoes the last fix or closed door
```

- After a **fix**, `undo` restores the compose file from its backup, if the file is still exactly the one the fix wrote. It does not recreate the container.
- After a **closed door**, `undo` reopens it. Reopening needs the firewall: run `sudo kagectl undo` (with sudo it reads the log of the user who ran sudo).

## Limits

- The guard's automatic tests use a simulated Docker and a simulated Telegram. A manual test with a real Telegram bot and real Docker was run on 2026-11-19 (guard v0.2): pairing, alerts for `docker run` and for compose, **Stop**, **It's intended**, forwarded and expired buttons, and the action log. **Close door** and **Fix at the root** have no recorded test from a real Telegram chat. The steps are in the repository's `docs/manual-test-telegram.md`.
- Only one process can read a bot's updates at a time; see [Troubleshooting](/docs/troubleshooting/).
- Telegram does not end-to-end encrypt bot chats: the alert tells Telegram your host, service and port. Use a private chat.
