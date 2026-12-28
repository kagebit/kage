---
title: Primeros pasos
description: Escanea un compose y una máquina en vivo, arregla puertos abiertos con copia de seguridad y activa el guardián de Telegram.
---

La salida de abajo es real, de `kagectl` v0.4 con el nombre del equipo y las rutas anonimizados (los comandos no han cambiado en la 0.5.0). Esta salida está en inglés; con `--lang es` sale en español.

## 1. Escanear un compose

No hace falta Docker:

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

Cada hallazgo resta puntos (crítico 25, alto 12, medio 6, bajo 2). Los medios y bajos cuentan una vez por regla. La puntuación empieza en 100 y se traduce en una nota de la A a la F. Con `--lang es` la salida sale en español, y puedes repetir `--file` para varios archivos.

## 2. Escanear una máquina en vivo

```bash
kagectl scan          # contenedores en marcha y firewall
sudo kagectl scan     # además lee las reglas vivas del firewall (solo lectura)
```

Un escaneo en vivo necesita acceso al socket de Docker. Sin root, las reglas del firewall salen como `needs_root`. `kagectl doctor` muestra qué puede ver kagectl en esta máquina.

## 3. Arreglar: diff, copia y deshacer

`kagectl fix` ata los puertos abiertos a `127.0.0.1`. Enseña el diff y pregunta antes de escribir; `--yes` se salta la pregunta.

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

(Fragmento: la ejecución completa arregló además otros dos puertos.) El arreglo solo cambia el archivo; el contenedor en marcha conserva el puerto antiguo hasta que lo recrees.

```text
$ kagectl undo
Restored ~/homelab/compose.yml from ~/homelab/compose.yml.kage-20261121T130946Z.bak.
The running container still has the fix; recreate it with: docker compose -f ~/homelab/compose.yml up -d
```

`undo` solo restaura la copia si el archivo sigue siendo exactamente el que escribió el arreglo.

## 4. Activar el guardián y emparejar Telegram

Usas tu propio bot. Créalo antes con @BotFather.

```bash
kagectl pair telegram
```

1. kagectl pide el token del bot en un prompt oculto: no se ve nada al escribir. (También puedes exportarlo como `KAGE_TELEGRAM_TOKEN` en tu terminal.)
2. Muestra un comando como `/start <código de 6 cifras>`. Envía exactamente eso a tu bot desde un **chat privado**.
3. El bot responde que está emparejado y el token se guarda en `~/.config/kage/secrets` (permisos 600).

Después instala el servicio. El guardián solo ejecuta un binario de root:

```bash
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl
sudo /usr/local/bin/kagectl guard on
kagectl guard status
```

Lee [Guardián y Telegram](/es/docs/guard/) para ver los botones y qué hace cada uno.
