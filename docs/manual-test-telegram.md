# Prueba manual del guardián con un bot real de Telegram (v0.2.0)

Esta guía es para kagebit. Los tests automáticos usan un Telegram falso (`httptest`); esta es la única prueba contra la API real. Tarda unos 20 minutos.

**Reglas que no cambian:** el token del bot **solo** se teclea en el prompt oculto de `kagectl pair telegram` (o se exporta en tu terminal como `KAGE_TELEGRAM_TOKEN`). Nunca en un archivo del repo, en un issue, en un chat ni en `HANDOFF.md`. Si en algún momento ves el token impreso en pantalla o en un log, para y avísame: es un fallo.

## 0. Antes de empezar
- Un bot de pruebas creado con @BotFather y su token a mano (en tu gestor de contraseñas).
- El binario: `cd ~/src/kage && go build -o ~/.local/bin/kagectl ./cmd/kagectl && kagectl version`.
- La parte B necesita Docker en WSL. Sin Docker puedes hacer la parte A completa.
- Copia de seguridad de tu configuración si ya tenías una: `cp -a ~/.config/kage ~/.config/kage.bak 2>/dev/null`.

## A. Emparejado y servicio (sin Docker)

### A1. Emparejar
```bash
kagectl pair telegram
```
1. Pega el token cuando lo pida. **No debe verse al escribir.**
2. Debe decir `Bot @<tu_bot> found` y mostrar `/start` seguido de 6 cifras.
3. En Telegram, abre un **chat privado** con tu bot y envía exactamente ese texto.
4. El bot debe responder «Kage is paired with this chat…» y la terminal «Paired…».

Comprueba:
```bash
ls -l ~/.config/kage/secrets          # -rw------- (600)
grep -c chat_id ~/.config/kage/config.toml   # 1
grep -rl "$(read -rsp 'token: ' t; echo "$t")" ~/.config ~/.local/state 2>/dev/null
```
El último comando te pide el token sin mostrarlo y lista los archivos que lo contienen: **solo** debe salir `~/.config/kage/secrets`.

Pruebas negativas:
- Desde otra cuenta o un grupo, envía `/start` con el código: no debe emparejar ese chat.
- Ejecuta otra vez `kagectl pair telegram` con un token inventado (`123:abc`): debe fallar con `Unauthorized` **sin repetir el token**.
- Si no envías el código, a los 5 minutos debe rendirse con un mensaje claro.

### A2. Estado
```bash
kagectl guard status
```
Debe decir `telegram   paired`, sin enseñar el token ni el chat_id.

### A3. Servicio systemd (necesita sudo; es solo `systemctl`, no instala paquetes)
El servicio ejecuta el binario con acceso a Docker, así que `guard on` exige que el binario y sus carpetas sean de root y nadie más pueda escribirlos. Primero:
```bash
sudo kagectl guard on        # debe NEGARSE, porque ~/.local/bin/kagectl es tuyo, y decir cómo instalarlo
sudo install -o root -g root -m 0755 ~/.local/bin/kagectl /usr/local/bin/kagectl
```
Después, siempre con la ruta de root:
```bash
sudo /usr/local/bin/kagectl guard on
systemctl status kage-guard --no-pager
systemd-analyze security kage-guard
kagectl guard status
sudo /usr/local/bin/kagectl guard off
```
- `guard on` debe decir que corre como tu usuario, no como root.
- `systemctl status` debe mostrar `User=` tu usuario. Sin Docker verás en el journal reintentos de conexión a Docker: es lo esperado.
- Anota la puntuación de `systemd-analyze security` para el THREAT_MODEL (T-E4).
- Después de `guard off`, `config`, `secrets` y el log siguen ahí.

## B. Avisos y botones (con Docker)

### B1. Guardián en primer plano
En una terminal:
```bash
kagectl guard run
```
Debe imprimir `kagectl guard: watching Docker`.

### B2. Contenedor suelto (docker run)
En otra terminal:
```bash
docker run -d --rm --name kage-test-web -p 8080:80 nginx:1.27-alpine
```
En unos segundos debe llegar **un** aviso: `HIGH R4 … kage-test-web :8080 · started with docker run`, con **dos** botones (🛑 Stop, ⏰ Tomorrow). Sin «Es intencionado»: un contenedor sin compose no se puede poner en la allowlist.

- Pulsa **⏰ Tomorrow**: el mensaje cambia a «Snoozed until tomorrow.» y desaparecen los botones.
- `docker restart kage-test-web`: no debe llegar un aviso nuevo.

### B3. Servicio de compose
> El servicio corre con `PrivateTmp=yes`: no ve los compose que estén en `/tmp`, y entonces el aviso dice «started with docker run» y no ofrece «It's intended» ni «Fix at the root». Por eso esta prueba usa `~/kage-test`.
```bash
mkdir -p ~/kage-test && cd ~/kage-test
printf 'services:\n  db:\n    image: mariadb:11.4\n    environment:\n      MARIADB_RANDOM_ROOT_PASSWORD: "1"\n    ports:\n      - "3306:3306"\n' > compose.yml
docker compose up -d
```
Debe llegar un aviso `CRIT R1 … db :3306 · ~/kage-test/compose.yml` con **tres** botones.

1. **Repetición:** pulsa **🛑 Stop**. El contenedor se para y el mensaje dice «Stopped.». Si Telegram te deja pulsar otra vez el mismo botón (por ejemplo desde una copia del mensaje), debe responder «This button was already used.» y no hacer nada.
2. `docker compose up -d` otra vez → nuevo aviso. Pulsa **✅ It's intended**: debe añadir un bloque `[[allow]]` con `compose = "/home/<tú>/kage-test/compose.yml"` al final de `~/.config/kage/config.toml`, sin tocar lo demás.
3. `docker compose restart` → no debe llegar aviso. `kagectl scan` debe marcar R1 de `db` como permitido.
4. **Suplantación (deuda de la v0.1):** crea otro proyecto con un servicio llamado igual:
   ```bash
   mkdir -p ~/kage-test2 && cp ~/kage-test/compose.yml ~/kage-test2/ && sed -i 's/3306:3306/3307:3306/' ~/kage-test2/compose.yml
   (cd ~/kage-test2 && docker compose up -d)
   ```
   **Debe** llegar un aviso para `db :3307`: el permiso de `~/kage-test` no se hereda.

### B4. Botón reenviado
Reenvía uno de los avisos con botones vigentes a otro chat (otra cuenta o un grupo donde no esté emparejado el bot) y pulsa un botón allí. No debe pasar nada: ni acción, ni respuesta. Después púlsalo en tu chat: debe funcionar (el intento ajeno no lo gastó).

### B5. Caducidad
Deja un aviso sin tocar 11 minutos y pulsa un botón: debe responder «This button expired…» y quitar los botones.

### B6. Log
```bash
kagectl log
```
Una línea por cada acción, con hora, tipo, regla, servicio y resultado. `~/.local/state/kage/actions.log` debe ser 600.

## C. Limpieza
```bash
docker rm -f kage-test-web 2>/dev/null
(cd ~/kage-test && docker compose down); (cd ~/kage-test2 && docker compose down)
rm -rf ~/kage-test ~/kage-test2
```
Quita el bloque `[[allow]]` de prueba de `config.toml`. Si quieres invalidar el bot de pruebas: @BotFather → `/revoke`. Volver a ejecutar `kagectl pair telegram` genera una clave de botones nueva e invalida todos los botones pendientes.

## Qué anotar y mandarme
Para cada paso: OK o qué viste. Sin capturas que enseñen el token. La puntuación de `systemd-analyze security`. Cualquier aviso que esperabas y no llegó, o que llegó dos veces.


# Parte v0.3 (sin etiquetar): arreglar, deshacer y cerrar puertas

**Dónde:** el cierre de puertas cambia el firewall. Hazlo **solo en una máquina desechable** (una VM o un VPS de prueba con Debian o Ubuntu, Docker y UFW), nunca en tu equipo. `fix` y `undo` sí se pueden probar en local con un compose de prueba.

## D1. kagectl fix y kagectl undo (local)
```bash
mkdir -p /tmp/kage-fix && cd /tmp/kage-fix
printf 'services:\n  db:\n    image: mariadb:11.4   # comentario\n    ports:\n      - "3306:3306"\n' > compose.yml
kagectl fix -f compose.yml          # responde n: no debe escribir nada
kagectl fix -f compose.yml          # responde y
cat compose.yml                  # "127.0.0.1:3306:3306" y el comentario intacto
ls compose.yml.kage-*.bak        # la copia
kagectl undo && cat compose.yml     # vuelve al original
```
Edita el archivo después de un `fix` y ejecuta `kagectl undo`: debe **negarse** y decir dónde está la copia.

## D2. Arreglar de raíz desde Telegram (local o desechable, con Docker)
Este botón solo aparece cuando el guardián corre en una terminal (`kagectl guard run`): el servicio tiene el home en solo lectura y ahí se usa `kagectl fix`. Con `kagectl guard run` en marcha y el compose de D1 levantado (`docker compose up -d`):
1. En el aviso, pulsa **🛠 Fix at the root**. Debe llegar un mensaje nuevo con el diff y un botón **✍ Write the fix**. El archivo **no** debe haber cambiado todavía.
2. Pulsa **✍ Write the fix**: el archivo cambia, hay copia, y `docker ps` muestra `127.0.0.1:3306->3306`.
3. `kagectl undo` restaura el archivo (el contenedor sigue con lo último que se levantó: vuelve a hacer `docker compose up -d` si quieres).

## D3. Cerrar puerta (SOLO máquina desechable)
> **Guía completa, paso a paso, en una VM de Hyper-V:** [manual-test-vm.md](manual-test-vm.md).

1. En `~/.config/kage/config.toml` añade tu red, por ejemplo:
   ```toml
   [network]
   allow = ["192.168.1.0/24", "100.64.0.0/10"]
   ```
2. Instala como root y activa el servicio: `sudo install -o root -g root -m 0755 kagectl /usr/local/bin/kagectl && sudo /usr/local/bin/kagectl guard on`.
3. Desde **otra máquina fuera de esas redes**, comprueba que llegas: `nc -zv <ip> 3306`.
4. Pulsa **🔒 Close door** en el aviso. `sudo iptables -S DOCKER-USER` debe mostrar reglas con `"kage:<id>"` (los RETURN de tus redes encima del DROP, todas con `--ctstate DNAT`) y la última de Docker, `-j RETURN`, intacta.
5. Desde fuera: `nc -zv <ip> 3306` ahora **falla**. Desde tu LAN o Tailscale: **funciona**.
6. Antes de nada más: `sudo systemd-analyze security kage-guard` y anota la nota; `sudo capsh --caps=cap_net_admin+eip --user=$USER -- -c 'iptables -S DOCKER-USER'` para confirmar que basta esa capacidad (THREAT_MODEL).
7. `sudo kagectl undo` reabre la puerta; `iptables -S DOCKER-USER` vuelve a como estaba.
8. Comprueba que el contenedor sigue pudiendo salir a Internet (`docker exec <c> wget -qO- https://example.com`) con la puerta cerrada.
9. Reinicia el servicio (`sudo systemctl restart kage-guard`) y comprueba que las reglas siguen igual: el arranque solo limpia cierres que quedaron a medias.
10. Si tu sistema usa iptables-legacy (`iptables -V` dice `legacy`), anota si el cierre falla por falta de `CAP_NET_RAW`.

Si todo va bien, la etiqueta `v0.3.0` la pones tú: `git -C ~/src/kage tag -a v0.3.0 -m "kage 0.3.0"`.
