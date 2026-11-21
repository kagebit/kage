---
title: Exposure (pulse)
description: kagectl exposure asks pulse which ports of your public IPv4 answer from the internet; what leaves the machine and its limits.
---

:::caution
`kagectl exposure` is **tested with mocks, not tested live.** pulse is not deployed yet, so the command has only run against a fake pulse that follows the shared contract. It has never run against a real pulse.
:::

## What it does

`kagectl exposure` asks pulse, an external service, to connect from the internet to ports of **this machine's public IPv4 address** and tells you what answers.

```bash
kagectl exposure --ports 22,80,443
kagectl exposure            # without --ports: the TCP ports running containers publish beyond this machine
kagectl exposure --yes      # skip the question
kagectl exposure --json --yes
```

Without `--ports` it tests the TCP ports that running containers publish beyond this machine, at most 16. If it cannot reach Docker, it asks you to say the ports with `--ports`.

## Set the endpoint first

There is **no default endpoint**. Until you set one, the command says so and sends nothing:

```toml
[pulse]
endpoint = "https://pulse.example.invalid"   # placeholder
```

The endpoint must be https (plain http only to loopback), with no credentials, path or query. Redirects are never followed. See [Configuration](/docs/configuration/).

## What leaves the machine

Before anything is probed, kagectl asks pulse which address it sees (`/whoami`), then shows you:

- the IP that will be tested,
- the ports,
- what leaves your machine: **the list of ports**, and your public IP, which pulse sees anyway because the requests come from it.

Then it asks. Service names stay local. `--yes` skips the question but the IP, the ports and the VPN warning are still shown; `--json` needs `--yes`. If you answer no, nothing is probed (the `/whoami` request has already reached pulse, and the prompt says so).

## Reading the answer

Each port gets one state:

| State | Meaning |
|---|---|
| `open` | It connected: reachable from the internet. |
| `closed` | Refused. |
| `filtered` | No answer before the timeout. |
| `unreachable` | Any other error: no conclusion. |

If pulse tested a different IP from the one you confirmed (your address changed between the two requests), kagectl says so.

## Caveats

- **VPN and Tailscale.** The result describes the public IP **as pulse sees it**. A VPN, a Tailscale exit node or a network different from your server's make it describe another address. Behind a shared NAT it describes everyone on that IP.
- **IPv4 only.** An IPv6-only connection gets an error (`ipv6_unsupported`). Private source addresses are refused (`private_source`).
- **Advisory.** The answer is only as trustworthy as the endpoint in your `config.toml`. kagectl checks it against the contract and strips terminal escapes from its text, but a hostile endpoint could still lie. Text is capped and sanitised, answers over 64 KiB are refused and the request times out after 20 seconds.

## Limits of pulse

From the shared contract:

- 1 to 16 ports per request, each between 1 and 65535.
- A per-client limit: error `rate_limited`, HTTP 429, with a `Retry-After` header.
- A daily cap per region: error `daily_limit`, HTTP 429, also with `Retry-After`. kagectl caps the wait it reports at 48 hours.

## The shared contract

kagectl and pulse share a JSON Schema plus examples (`exposure.schema.json` and `examples.json`). kage keeps a byte-identical copy in `internal/exposure/testdata/contract/`, synchronised with a script, and both projects pin the files by SHA-256. kagectl decodes answers strictly: unknown fields, unknown states, unasked or repeated ports, and IPv6 or invalid addresses are refused. For the JSON form, see the [JSON reference](/docs/reference/json/).
