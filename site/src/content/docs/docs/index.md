---
title: Overview
description: What kage is, the problem it solves, what it checks and how far the project has got.
---

**Kage** finds the Docker ports your firewall thinks it is blocking. Its command is `kagectl`, a Go command-line tool (linux/amd64).

**Start here:** [Install](/docs/install/) → [Quickstart](/docs/quickstart/) → [Rules R1–R10](/docs/rules/).

## The problem

Docker publishes ports in its own firewall chain, ahead of the rules UFW manages. A line like `"3306:3306"` in a compose file puts your database on every interface even when UFW says "deny incoming". `ufw deny` does not protect a published port. See [Firewall](/docs/firewall/) for the why.

## What it checks

`kagectl` reads your Docker Compose files and your running containers, and tells you which doors are open to the network, how serious each one is and how to close it. It applies ten rules (R1 to R10): database ports, Docker socket, privileged containers, open ports, host network, plain-text secrets, `:latest` images, memory limit, healthcheck and restart policy. The result is a grade from A to F.

On top of that it can:

- fix the compose file for you (diff, confirmation, backup, `kagectl undo`);
- watch Docker and message you on Telegram when a container opens a port to every interface (the [guard](/docs/guard/));
- close a door in the firewall from a Telegram button ([Firewall](/docs/firewall/));
- ask an external service whether ports of your public IPv4 answer from the internet ([Exposure](/docs/exposure/)).

## How it is built

- It runs on your machine. No cloud service, no telemetry, and it costs nothing.
- Compose files are read locally. The only network calls it makes by itself are the guard's outgoing requests to the Telegram API (only after you pair it) and `kagectl exposure` (only with a configured endpoint, after you confirm). Details in [Security](/docs/security/) and [Privacy](/docs/legal/privacy/).
- `kagectl scan` only reads. `kagectl fix` edits the compose file you name, after a diff and a confirmation. The guard acts only from a signed button.

## Status

**v0.5.0, tagged locally, not published.** No release archives exist yet: you build from source ([Install](/docs/install/)). `kagectl exposure` is tested with mocks, not live. Only linux/amd64 is tested. The firewall action "Close door" was tested on a disposable VM, not on a production machine.

## Next steps

1. [Install](/docs/install/) kagectl.
2. Follow the [Quickstart](/docs/quickstart/): scan, fix, undo.
3. Set your [configuration](/docs/configuration/) and mark intended ports.
4. Turn on the [guard](/docs/guard/) if you want Telegram alerts.
5. Read the [JSON reference](/docs/reference/json/) to use it in CI.
6. [FAQ](/docs/faq/) and [Troubleshooting](/docs/troubleshooting/).

:::note
Kage / `kagectl` is not related to tamnd/kage, a tool to clone websites.
:::
