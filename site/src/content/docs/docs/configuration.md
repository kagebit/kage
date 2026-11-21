---
title: Configuration
description: Where config.toml lives and every key kagectl reads from it, with a complete example.
---

## Location

kagectl reads one file, `config.toml`, following the XDG convention:

- `$XDG_CONFIG_HOME/kage/config.toml` when `XDG_CONFIG_HOME` is an absolute path;
- otherwise `~/.config/kage/config.toml`.

If there is no home directory, kagectl does not fall back to the working directory (anyone could leave an allowlist there that hides findings). If the file does not exist, defaults are used.

## Keys

| Key | Type | Meaning |
|---|---|---|
| `lang` | string | Output language: `en` or `es`. The `--lang` flag wins; without either, `$LANG` decides. |
| `[[allow]]` | table list | Marks one finding as intended. Keys below. |
| `[telegram] chat_id` | integer | The paired chat. Written by `kagectl pair telegram`; you normally never edit it. |
| `[network] allow` | list of strings | Networks that can still reach a door closed by "Close door", for example your LAN and your Tailscale range. Empty: only this machine. |
| `[pulse] endpoint` | string | The pulse deployment `kagectl exposure` asks. https only. No default. |

### `[[allow]]` entries

| Key | Required | Meaning |
|---|---|---|
| `rule` | yes | Rule id, for example `R4`. |
| `service` | yes | Service name. |
| `compose` | yes | **Absolute** path of the compose file the service comes from. |
| `port` | no | Host port; `0` or missing means any port. |
| `note` | no | Free text for you. |

An entry covers one service of one compose file. A service with the same name in another project does not inherit it, and containers started with `docker run` cannot be allowlisted. Entries need `rule`, `service` and an absolute `compose`; control characters and invalid UTF-8 are refused. Entries written for v0.1 (service name only) are refused with a message saying how to fix them.

Allowlisted findings still appear in `--json` (with `allowed: true`) but do not count for the grade or for `--fail-on`.

## Example

```toml
lang = "en"

[[allow]]
rule = "R4"
compose = "/srv/web/compose.yml"
service = "proxy"
port = 8080
note = "public on purpose"

[telegram]
chat_id = 123456789   # written by `kagectl pair telegram`

[network]
allow = ["192.168.1.0/24", "100.64.0.0/10"]

[pulse]
endpoint = "https://pulse.example.invalid"   # placeholder: there is no default
```

`[network] allow` entries must be networks like `192.168.1.0/24`. A bad entry is an error, and `/0` is refused because it would let everyone in.

## Secrets are separate

The Telegram bot token and the key that signs the buttons are **never** in `config.toml`. They live in `~/.config/kage/secrets` (mode 600, in a 0700 directory). A `secrets` file that other users can read is refused. `KAGE_TELEGRAM_TOKEN` in the environment overrides the token.

## Unknown keys are errors

A typo here could silently hide or show findings, so an unknown key stops kagectl:

```text
config: unknown setting "alow"
```

The `[[allow]]` button in Telegram (“It's intended”) appends an entry to this file for you. The guard re-reads the file for its allowlist; if it becomes invalid, the guard logs the error and keeps using the last good allowlist.
