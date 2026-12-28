---
title: Security
description: The threats kage considers and how it mitigates them, least privilege, secrets handling and how to report a vulnerability.
---

This page summarises `THREAT_MODEL.md` and `SECURITY.md` from the repository. The threat model is a STRIDE-style list: each threat has a mitigation and a test or review that checks it.

## What is protected

1. **The host.** kagectl may reach the Docker socket (the `docker` group is equivalent to root) and, with the guard, can change `DOCKER-USER`.
2. **The Telegram bot token and the button-signing key.**
3. **Your compose files.** kagectl reads them and, with `fix`, writes them.
4. **Trust in the alert.** A guard that stays silent or lies is worse than none.

Out of scope: an attacker who is already root or in the `docker` group, a compromised Telegram account (damage is limited, not prevented) and the security of the images themselves.

## Threats and mitigations

| Threat | Mitigation |
|---|---|
| Someone finds the bot and sends commands | Only the paired chat is served; there are no text commands, only buttons. |
| A button forwarded to another chat | The signature covers the chat; a press from elsewhere does nothing. |
| Pairing hijacked | Six-digit random code shown only in your terminal, private chats only, 5 minutes to answer, stops after five wrong codes. |
| Forged or replayed buttons | HMAC-SHA256 with a local key, constant-time check, single-use nonce, 10-minute expiry. The target of the action lives on your machine, not in the button. |
| Corrupt or half-applied firewall rules | Only `DOCKER-USER`, only rules tagged `kage:<id>`, exact specs kept on disk, own rules removed on failure or after a crash. |
| `fix` writing where it should not | Only regular files (no symlinks) up to 1 MiB, owned by you; the compose must define that service and port; the result is parsed again; a backup is always made; from Telegram, two confirmations with the diff. |
| Hostile YAML | Size, depth and alias limits before processing. |
| Another local user edits config or log | Directories 0700, files 0600; a loose `secrets` file is refused. |
| Bot token leaking in logs or errors | The Telegram API puts the token in the URL path, so the client strips it from every error; it is never a command-line argument; tests provoke each error and check. |
| Alerts or `--json` leaking container secrets | kagectl does not read the environment of running containers and keeps only variable names from compose, never values. |
| Alert storms | One alert per container, rule and port; at most 20 per minute. |
| Telegram down | Timeouts, retry with growing wait, reconnect with a full scan; `guard status` shows state. |
| Escalation through the Docker socket | A closed menu of actions; no Telegram text ever reaches a command; no shell; names are validated and never interpolated. |
| Systemd unit injection | The unit refuses unsafe user names and paths. |
| Tampered installer download | SHA-256 check, with the limit described in [Install](/docs/install/): signing is pending. |

## Least privilege

- The guard runs **as your user**, with the `docker` group, never as root.
- The unit uses `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome=read-only`, `PrivateTmp`, a system call filter, and a bounding set of only `CAP_NET_ADMIN`, with write access only to its own config and state directories and the xtables lock.
- `guard on` refuses a binary (or a folder above it) that others can modify; its directories are created as you, never as root.
- Only the code in `internal/actions` changes the system; only `internal/dockerx` talks to Docker; only the Telegram client talks to Telegram.

## Secrets handling

- The bot token is typed only in a hidden prompt (or read from `KAGE_TELEGRAM_TOKEN`). It lives in `~/.config/kage/secrets` (mode 600), never in `config.toml`, logs, errors or `--json`.
- The action log holds identifiers, never tokens or variable values.
- Parse errors do not quote your compose file.

## What kage never does

- Read the environment of a running container, or print a variable's value.
- Open a port or listen for connections: Telegram access is outgoing only.
- Run text received from Telegram.
- Send telemetry. See [Privacy](/docs/legal/privacy/).
- Change anything on `scan`: it only reads.

## Accepted risks

- Anyone who can already launch containers on the host is effectively root; kage does not defend against them.
- The signing key and the token sit on disk with mode 0600 and no keyring: a process of the same user can read them.
- Telegram does not end-to-end encrypt bot chats: an alert tells Telegram your host, service and port.
- With `kagectl exposure`, a hostile endpoint could lie ("everything closed"). The answer is advisory; the trust anchor is your `config.toml`.
- IPv6 is not touched by Close door.

## Reporting a vulnerability

Use GitHub private vulnerability reporting on the kage repository. It becomes available when the repository is public; until then, write to `kagebit.factoid863@aleeas.com`.

What matters most:

- any way to make kagectl print or store a secret value;
- any way to make kagectl change the system without a confirmation or signed button;
- wrong "all clear" results: a port that is exposed and not reported;
- anything that makes `kagectl exposure` send more than the port list, or print server text that is not sanitised.
