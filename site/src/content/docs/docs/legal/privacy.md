---
title: Privacy
description: What kagectl and this documentation site do with data, in plain facts.
---

**Controller & privacy contact:** kagebit · `privacy@kagebit.qzz.io` (for security vulnerabilities, use [GitHub Security Advisories](https://github.com/kagebit/kage/security/advisories/new)).

## kagectl

`kagectl` runs locally on your machine. It has no telemetry and no accounts. It reads your compose files and, for live scans, your Docker daemon and firewall status, and it does not send them anywhere.

### Network calls it makes

There are only two, and neither happens unless you set it up:

**1. Telegram Bot API** (the guard, and `kagectl pair telegram`). Only after you pair your own bot. The guard makes outgoing requests only; it opens no port. What goes to Telegram:

- alert messages: the host name, the time, the rule id and title, the service name, the port, the compose file path (shortened if very long) and the rule's explanation;
- the pairing exchange (the code you send, a confirmation message) and your button presses, as callback data that holds only a short signed token;
- when you press **Fix at the root**: the lines of the compose file that would change, before and after (a port mapping such as `"5432:5432"` → `"127.0.0.1:5432:5432"`);
- the edits made to a message after you press a button.

Your bot token is stored locally, and the Telegram API carries it in the request address, as the Bot API requires; kagectl removes it from every error message. Telegram's own handling of your data is covered by Telegram's policies, not by this page. Telegram does not end-to-end encrypt bot chats.

**2. pulse** (only `kagectl exposure`, only with a `[pulse] endpoint` you configured, and after you confirm unless you pass `--yes`). What leaves the machine: the list of ports. pulse also sees your public IP, because the request comes from it. A first request (`/whoami`, body `{}`) asks which address pulse sees. Service names stay local. There is no default endpoint.

### Files it writes

| What | Where | Notes |
|---|---|---|
| Configuration | `~/.config/kage/config.toml` (or under `$XDG_CONFIG_HOME`) | Language, allowlist, paired chat id, allowed networks, pulse endpoint. No secrets. |
| Secrets | `~/.config/kage/secrets` | Bot token and the key that signs buttons. Mode 600, in a 0700 directory. |
| Action log | `~/.local/state/kage/actions.log` | Time, actor, action, target and what is needed to undo it. Never tokens or variable values. |
| Pending buttons, snoozes | `~/.local/state/kage/pending.json`, `snooze.json` | What each button does, and alerts silenced with Tomorrow. Local state of the guard. |
| Firewall doors | `~/.local/state/kage/firewall/door-<id>.json` | The exact rules kage added, so it can remove them. |
| Backups | Next to the compose file, `compose.yml.kage-<timestamp>.bak` | Created by `kagectl fix`. |
| Service unit | `/etc/systemd/system/kage-guard.service` | Only if you run `sudo kagectl guard on`. |

`kagectl guard off` keeps your config, pairing and action log. kagectl never reads the environment of a running container and never stores or prints a variable's value.

## This documentation website

- It is a static site. It has **no analytics**, no tracking and **no cookies**.
- The only thing it stores in your browser is your theme choice, in `localStorage` under the key `starlight-theme`. See [Cookies and storage](/docs/legal/cookies/).
- The language is in the URL (`/docs/...` for English, `/es/docs/...` for Spanish); it is not stored.
- Search runs locally in your browser (Pagefind), from an index served by the same site.
- **Hosting (Cloudflare Pages):** this static site is hosted on **Cloudflare Pages** (Cloudflare, Inc.). Cloudflare processes standard connection metadata (IP address, requested path, user agent and TLS metadata) to route requests, mitigate DDoS/automated scraping and apply edge security headers under Cloudflare's own privacy policy. The site runs a small Cloudflare Pages Function that refuses known AI crawlers and scraping scripts without storing any personal log.

## Scope

This page covers kagectl and this documentation site. The related projects Compose City and pulse, as services, will have their own policies; only the call from kagectl to pulse is described here.
