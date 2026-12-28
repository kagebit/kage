---
title: Install
description: Build kagectl from source or install a local build with the install script; platforms and checksum limits.
---

## Download

The Linux and macOS archives are on the [front page](/#download), with their `checksums.txt`. The installer there downloads and checks the one for your machine:

```bash
curl -fsSLO https://kagebit-kage.pages.dev/install.sh
sh install.sh
```

The source code is on [GitHub](https://github.com/kagebit/kage); the next two sections build from it.

## Build from source

Needs Go 1.27.5 or newer.

```bash
go build -o kagectl ./cmd/kagectl
./kagectl --version
```

## Local snapshot plus the install script

Build the archives with GoReleaser v2.20.2, then install from that directory:

```bash
go install github.com/goreleaser/goreleaser/v2@v2.20.2
goreleaser release --snapshot --clean

sh scripts/install.sh --from-dir dist                # user mode: ~/.local/bin/kagectl
sudo sh scripts/install.sh --system --from-dir dist  # system: /usr/local/bin/kagectl, root:root 0755
```

`scripts/install.sh` is short: read it before you run it.

| Mode | Installs to | Use it when |
|---|---|---|
| default (user) | `~/.local/bin/kagectl` | You only scan. |
| `--system` (needs root) | `/usr/local/bin/kagectl`, owned by root, mode 0755 | You want the [guard](/docs/guard/). `sudo kagectl guard on` refuses a binary that root does not own. |
| `--from-dir DIR` | (combines with either) | Install from a local snapshot build. |

Without `--from-dir`, the `install.sh` published on the site downloads from the site; the one in the repository holds a placeholder URL and refuses to run with it. If `~/.local/bin` is not in your `PATH`, the script tells you to add it.

## SHA-256 check and its limit

The script checks the archive against `checksums.txt` before extracting anything, and installs only one regular file.

:::caution
That check only catches a corrupted download, not a tampered release: `checksums.txt` comes from the same place as the archive. Release signing (cosign or minisign) is pending and comes before publishing. With `--from-dir`, the checksums sit next to the archive, so the check adds no trust beyond that directory.
:::

## Homebrew and AUR

Coming soon. A Homebrew formula (`packaging/homebrew/kagectl.rb`) and an AUR PKGBUILD (`packaging/aur/PKGBUILD`) are prepared in the repository with placeholder URLs and hashes. Nothing is published.

## Platforms

- **linux/amd64** is the only platform tested.
- linux/arm64, darwin/amd64 and darwin/arm64 are compiled, untested.
- The firewall features target Debian and Ubuntu with UFW; see [Firewall](/docs/firewall/).

## Upgrading from 0.4.0

The command was renamed from `kage` to `kagectl` in 0.4.1. The installer puts `kagectl` in place and leaves the old `kage` binary where it was:

```bash
rm ~/.local/bin/kage          # user mode
sudo rm /usr/local/bin/kage   # --system
```

If you had the guard running, turn it off and on again with the new binary, using the root-owned path:

```bash
sudo kagectl guard off
sudo /usr/local/bin/kagectl guard on
```

Your configuration (`~/.config/kage`) and state (`~/.local/state/kage`) keep their paths. `guard off` keeps your config, pairing and action log.
