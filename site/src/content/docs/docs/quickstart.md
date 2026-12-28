---
title: Quickstart
description: Scan a compose file, scan a live machine, fix open ports with a backup and turn on the Telegram guard.
---

Output below is real, from `kagectl` v0.4 with hostname and paths anonymised (the commands have not changed in 0.5.0).

## 1. Scan a compose file

No Docker needed:

```text
$ kagectl scan --file compose.yml
kage · homelab · 5 services
Grade F  0/100

 CRIT  R1  Database port open to every interface
           cache :6379 · db :3306
           Docker publishes this port past UFW. Anyone who can reach the host can talk to your database.
           Bind it to localhost: "127.0.0.1:6379:6379", or remove the port and use an internal network.

 CRIT  R2  Docker socket mounted inside the container
           portainer
           Whoever controls this container controls Docker, and Docker is root on the host. Read-only does not help.
           Remove the mount. If the service really needs the Docker API, put a filtering socket proxy in front of it.
```

Each finding carries a penalty (critical 25, high 12, medium 6, low 2). Medium and low count once per rule. The score starts at 100 and maps to a grade from A to F. Add `--lang es` for Spanish output and `--file` more than once for several files.

## 2. Scan a live machine

```bash
kagectl scan          # running containers and the firewall
sudo kagectl scan     # also reads the live firewall rules (read-only)
```

A live scan needs access to the Docker socket. Without root, firewall rules are reported as `needs_root`. `kagectl doctor` shows what kagectl can see on this machine.

## 3. Fix: diff, backup, undo

`kagectl fix` binds open ports to `127.0.0.1`. It shows the diff and asks before writing; `--yes` skips the question.

```text
$ kagectl fix -f compose.yml --yes
~/homelab/compose.yml:24
-    ports: ["6379:6379"]
+    ports: ["127.0.0.1:6379:6379"]
~/homelab/compose.yml:17
-    ports: ["3306:3306"]
+    ports: ["127.0.0.1:3306:3306"]
Written. Backup: ~/homelab/compose.yml.kage-20261121T130946Z.bak
Apply it with: docker compose -f ~/homelab/compose.yml up -d cache db nextcloud portainer
Undo with: kagectl undo
```

(Excerpt: the full run also fixed two more ports.) The fix changes the file only; the running container keeps the old port until you recreate it.

```text
$ kagectl undo
Restored ~/homelab/compose.yml from ~/homelab/compose.yml.kage-20261121T130946Z.bak.
The running container still has the fix; recreate it with: docker compose -f ~/homelab/compose.yml up -d
```

`undo` restores the backup only if the file is still exactly the one the fix wrote.

## 4. Turn the guard on and pair Telegram

You use your own bot. Create one with @BotFather first.

```bash
kagectl pair telegram
```

1. kagectl asks for the bot token in a hidden prompt: nothing is echoed. (You can also export it as `KAGE_TELEGRAM_TOKEN` in your terminal.)
2. It prints a command like `/start <6-digit code>`. Send exactly that to your bot from a **private chat**.
3. The bot answers that it is paired, and the token is saved to `~/.config/kage/secrets` (mode 600).

Then install the service. The guard only runs a root-owned binary:

```bash
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl
sudo /usr/local/bin/kagectl guard on
kagectl guard status
```

Read [Guard and Telegram](/docs/guard/) for the buttons and what each one does.
