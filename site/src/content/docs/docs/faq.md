---
title: FAQ
description: Short answers about Kage by kagebit, what the kagectl command changes, what it sends, how to undo it and where it runs.
---

## The basics

### What is Kage?

Kage by kagebit is a command-line tool that reads your Docker Compose files and your running containers and tells you which ports are open to the network, how serious each one is and how to close it. It runs on your machine: no accounts and no cloud service. See the [Overview](/docs/).

### Why is the command `kagectl` and not `kage`?

Kage is the name of the project and `kagectl` is what you type. The command was renamed in 0.4.1 so it does not collide with another program that installs a `kage` binary. Kage / `kagectl` is not related to tamnd/kage, a tool to clone websites.

### How much does it cost?

Nothing. The code is licensed under Apache-2.0. The names "Kage" and "kagebit" and the mascot are not covered by that license; see [Trademarks](/docs/legal/trademarks/).

### Can I download it?

Yes: the archives for Linux and macOS are on the [front page](/#download). The source code is on [GitHub](https://github.com/kagebit/kage). See [Install](/docs/install/).

### Which platforms does it run on?

linux/amd64 is the only platform tested. linux/arm64, darwin/amd64 and darwin/arm64 are compiled but untested, and there is no Windows build. The firewall features target Debian and Ubuntu. See [Install](/docs/install/).

### Do I need Docker to use it?

Not for `kagectl scan --file compose.yml`: that needs no Docker, no firewall and no network. A live scan, the guard and `exposure` without `--ports` need access to Docker.

## Ports and findings

### Why not just use UFW?

Docker publishes ports through its own rules (DNAT, then the `FORWARD` chain), so UFW's `INPUT` rules never see those packets: `ufw deny` does not protect a published port. Kage finds those ports in your compose files and containers. Details in [Firewall](/docs/firewall/).

### What does the grade from A to F mean?

The score starts at 100 and each finding takes points off: critical 25, high 12, medium 6, low 2. Medium and low count once per rule, however many services repeat them. The score maps to a grade. The ten checks, from a database open to the network to a missing healthcheck or restart policy, are listed in [Rules](/docs/rules/).

### A port is open on purpose. Can I stop the warning?

Yes. Add an `[[allow]]` entry to `config.toml`, or press **It's intended** in a Telegram alert. An entry covers one service of one compose file, so containers started with `docker run` cannot be allowed. See [Configuration](/docs/configuration/).

### What does `kagectl fix` change?

Only the ports of the file you name that are open to every interface (rules R1 and R4): it binds them to `127.0.0.1`. Your comments and indentation stay. It shows the diff, asks first and keeps a backup next to the file. It does not recreate the container: it prints the `docker compose` command for that. Ports written with variables or ranges are not rewritten.

After the change, other machines can no longer reach that port directly. Containers on the same Docker network still reach each other by service name.

### Can I undo it?

Yes. `kagectl undo` undoes the last fix or closed door, and running it again goes one step further back. A compose file is restored only if nobody has edited it since the fix. Reopening a closed door needs `sudo kagectl undo`.

### Does it work in CI?

Yes: `kagectl scan --file docker-compose.yml --fail-on high` exits with code 3 on a high or critical finding. For machine-readable output, add `--json`. See the [JSON reference](/docs/reference/json/).

## Changes to your machine

### Does Kage change my firewall?

Only when you press **Close door** in a Telegram alert (or run an undo as root). Then it adds its own rules to the `DOCKER-USER` chain, tagged `kage:<id>`, and never touches a rule it did not write. `kagectl scan` only reads. See [Firewall](/docs/firewall/).

### Does a closed door stay closed after a reboot?

Do not count on it. Kage does not add the rules again after a restart, so unless your system saves iptables rules on its own, the port is open again. It closes IPv4 only. To close a port for good, fix it in the compose file.

### Do I need root?

Not to scan. `sudo kagectl scan` also reads the live firewall rules. The guard needs `sudo` to install its service, but the service runs as your user, in the `docker` group. Membership of that group is equivalent to root.

### How do I remove it?

1. If you closed any door, reopen it first with `sudo kagectl undo`. Turning the guard off does not remove those rules.
2. If you turned the guard on: `sudo kagectl guard off`.
3. Delete the binary (`~/.local/bin/kagectl` or `/usr/local/bin/kagectl`).
4. To delete settings, pairing and log too: `~/.config/kage` and `~/.local/state/kage`.

The compose backups made by `fix` stay next to your files.

## Privacy and Telegram

### Does it send data anywhere?

No telemetry. The only network calls Kage makes by itself are:

- the guard's outgoing requests to the Telegram API, only after you pair a bot;
- `kagectl exposure`, only with an endpoint you configured, and after you confirm (or pass `--yes`). It sends the port list; the service sees your public IP.

See [Privacy](/docs/legal/privacy/).

### Does it read my secrets?

No. It never reads the environment of a running container and never prints a variable's value, only its name. R6 reports the name of a plain-text secret in a compose file, not the value.

### Why does the guard need Telegram?

It is how it reaches you: you create your own bot, and Kage sends alerts with buttons. Kage only makes outgoing requests, so it does not open any port. Buttons are signed, expire after 10 minutes and work once. Scanning and fixing work without Telegram. See [Guard and Telegram](/docs/guard/).

## Maturity

### Can I rely on it in production?

Treat it as an early tool. It is a 0.x version: only linux/amd64 is tested, and **Close door** has been tried on a disposable VM with `iptables-nft` (through a test tool rather than the Telegram button), not on a production machine. Check its results against `docker ps` on your own setup.

### Can I trust `kagectl exposure`?

Treat it as advisory. It is tested with mocks only, because the pulse service it needs is not deployed yet, and its answer is only as trustworthy as the endpoint you configure. See [Exposure](/docs/exposure/).
