---
title: Firewall
description: Why Docker bypasses UFW, what kagectl reads from your firewall and how Close door works and where it is limited.
---

## Why Docker gets past UFW

Docker publishes a port with a DNAT rule in the `PREROUTING` chain. After that, the packet goes through the `FORWARD` chain, not `INPUT`, and Docker adds its own accept rules there. Your `INPUT` rules, and the ones UFW manages, never see it. Rules that must apply to published ports go in the `DOCKER-USER` chain, which Docker evaluates before its own. Source: [Docker packet filtering and firewalls](https://docs.docker.com/engine/network/packet-filtering-firewalls/).

That is why `ufw deny` does not protect a published port, and why kage checks the compose file and the running containers instead of trusting UFW.

## What kagectl reads

`kagectl scan` detects the firewall backend **without root**:

| `firewall.backend` | Detected from |
|---|---|
| `ufw` | UFW's own config file reports it enabled |
| `iptables-nft` | `iptables --version` says `nf_tables` |
| `iptables-legacy` | `iptables --version` says `legacy` |
| `nftables` | Docker running on its nftables backend, or the saved nftables config |
| `none`, `unknown` | nothing recognised |

It also reports Docker's own firewall backend (`iptables` or `nftables`), only with Docker 28.1 or newer.

It reads the **live rules** (read-only) only with `CAP_NET_ADMIN`, that is, with `sudo kagectl scan`. Otherwise `rules` is `needs_root`. In the JSON output you get a count of rules in `DOCKER-USER` that Docker did not write, never the raw rules. `iptables` and `nft` are run by absolute path, from root-owned system directories only.

kage v1 understands UFW on Debian and Ubuntu; on other systems the status says why it is unsupported.

## Close door

The **Close door** button in a [guard](/docs/guard/) alert adds rules to `DOCKER-USER`:

- Every rule matches the **original** destination port with conntrack (`--ctstate DNAT --ctorigdstport <port> --ctdir ORIGINAL`), because by then Docker has already rewritten the destination. `--ctstate DNAT` also keeps containers' own outgoing traffic to that port elsewhere untouched.
- A DROP rule closes the port to everyone, and RETURN rules let through the networks in `[network] allow` of [config.toml](/docs/configuration/) (for example your LAN and your Tailscale range). Local traffic from the machine itself does not go through `DOCKER-USER`.
- Every rule carries the comment `kage:<id>`. kage never deletes a rule without that tag, and never touches a rule it did not write.
- IPv6 is not changed: the message says the door is closed in IPv4.

### Backup and restore

kage does not flush or restore the whole table, because that could undo changes Docker made meanwhile. Instead:

- It keeps on disk, per door, the exact specification of every rule it inserts (`door-<id>.json` in its state directory).
- A door being written is marked as pending first. If the process dies half-way, the guard removes what was inserted when it starts again (`Recover`), and if a step fails it removes only its own rules.
- It verifies each rule with `iptables -C` and deletes exactly those rules to reopen.
- All `iptables` calls use `-w` (wait for the lock).
- `kagectl undo` (with `sudo`) reopens the last closed door.

### nft versus legacy

| Backend | Close door from the guard |
|---|---|
| iptables-nft | Works: `CAP_NET_ADMIN` alone is enough. |
| iptables-legacy | **Not offered** to a non-root guard. A non-root process cannot open `/run/xtables.lock` (root:root 0600), not even with `CAP_NET_RAW`. Only root can close, and `sudo kagectl undo` works as root. |
| Docker's nftables backend | Not verified. |

The service gets `CAP_NET_ADMIN` as an ambient capability and nothing else. See [Guard and Telegram](/docs/guard/).

## What was tested

:::caution
Close door was tested on a **disposable VM** (2026-11-20) with iptables-nft. Rules were created, outside traffic was blocked, the allowed networks and Tailscale got through, container egress was kept, and `undo` left `DOCKER-USER`, `FORWARD` and the `nat` `DOCKER` chain identical.
:::

Limits of that test:

- The action was run through a test tool with the service's code and permissions, **not** from the Telegram button.
- The block was checked from the host side, not from a phone on Wi-Fi.
- With iptables-legacy, closing failed as a non-root process (this is why the button is not offered there); open and undo were not tested.
- It has not run on a production machine.
