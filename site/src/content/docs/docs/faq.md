---
title: FAQ
description: Short answers about what kagectl changes, what it sends, why UFW is not enough and where it runs.
---

## Does kage change my firewall?

Only when you press **Close door** in a Telegram alert (or run an undo as root). Then it adds its own rules to the `DOCKER-USER` chain, tagged `kage:<id>`, and never touches a rule it did not write. `kagectl scan` only reads. `kagectl fix` edits the compose file you name, after a diff and a confirmation. See [Firewall](/docs/firewall/).

## Does it send data anywhere?

No telemetry. The only network calls kage makes by itself are:

- the guard's outgoing requests to the Telegram API, only after you pair a bot;
- `kagectl exposure`, only with an endpoint you configured and after you confirm. It sends the port list; the service sees your public IP.

See [Privacy](/docs/legal/privacy/).

## Why not just use UFW?

Docker publishes ports through its own rules (DNAT, then the `FORWARD` chain), so UFW's `INPUT` rules never see those packets: `ufw deny` does not protect a published port. kage finds those ports in your compose files and containers. Details in [Firewall](/docs/firewall/).

## Is it related to tamnd/kage?

No. Kage / `kagectl` is not related to tamnd/kage, a tool to clone websites.

## Which platforms does it run on?

linux/amd64 is the only platform tested. linux/arm64, darwin/amd64 and darwin/arm64 are compiled but untested. The firewall features target Debian and Ubuntu. See [Install](/docs/install/).

## Do I need Docker to use it?

Not for `kagectl scan --file compose.yml`: that needs no Docker, no firewall and no network. A live scan, the guard and `exposure` without `--ports` need access to Docker.

## Does it read my secrets?

No. It never reads the environment of a running container and never prints a variable's value, only its name. R6 reports the name of a plain-text secret in a compose file, not the value.

## Why does the guard need Telegram?

It is how it reaches you: you create your own bot, and kage sends alerts with buttons. kage only makes outgoing requests, so it does not open any port. Buttons are signed, expire after 10 minutes and work once. See [Guard and Telegram](/docs/guard/).

## Can I trust `kagectl exposure`?

Treat it as advisory. It is tested with mocks only, because pulse is not deployed yet, and its answer is only as trustworthy as the endpoint you configure. See [Exposure](/docs/exposure/).

## Does it work in CI?

Yes: `kagectl scan --file docker-compose.yml --fail-on high` exits with code 3 on a high or critical finding. See the [JSON reference](/docs/reference/json/).
