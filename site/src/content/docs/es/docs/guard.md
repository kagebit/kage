---
title: Guardián y Telegram
description: El servicio systemd kage-guard, los botones del aviso, cómo se firman, la allowlist, el registro de acciones y deshacer.
---

El guardián vigila Docker y te avisa por Telegram cuando un contenedor abre un puerto a todas las interfaces (reglas R1 y R4). Usas tu propio bot. kage solo hace peticiones salientes (long polling), así que nunca abre un puerto. Los eventos de arranque de Docker se leen como flujo; en cada reconexión y cada 5 minutos el guardián vuelve a revisar los contenedores en marcha.

## Activarlo

```bash
kagectl pair telegram                                                   # token en un prompt oculto, luego un código
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl   # el servicio solo ejecuta un binario de root
sudo /usr/local/bin/kagectl guard on
kagectl guard status
sudo kagectl guard off
```

- `guard on` escribe y arranca la unidad systemd `kage-guard.service`. Hay que ejecutarlo con `sudo` desde tu propia cuenta.
- `guard off` la para y borra la unidad. Tu configuración, el emparejado y el registro de acciones se quedan.
- `guard status` muestra el estado del servicio, si Telegram está emparejado (nunca el token ni el chat id) y cuántas acciones hay registradas.

Si el binario, o cualquier carpeta por encima, puede cambiarlo alguien que no sea root, `guard on` se niega y te dice cómo instalarlo como root. El motivo: el servicio ejecuta el binario con acceso a Docker, que en la práctica es root.

## El servicio

La unidad corre como **tu usuario**, no como root, con el grupo `docker` añadido. Está endurecida:

| Ajuste | Valor |
|---|---|
| `NoNewPrivileges` | yes |
| `ProtectSystem` | strict |
| `ProtectHome` | read-only |
| `ReadWritePaths` | `~/.config/kage`, `~/.local/state/kage` y, si existe, `/run/xtables.lock` |
| `CapabilityBoundingSet` / `AmbientCapabilities` | solo `CAP_NET_ADMIN` |
| `PrivateTmp` | yes |

Además aplica un filtro de llamadas al sistema y otras opciones `Protect*` y `Restrict*` (mira la unidad en `internal/service/systemd.go`). El grupo docker equivale a root: la unidad limita lo que el propio proceso puede hacer, no lo que permite el socket de Docker.

:::caution
Por `PrivateTmp=yes`, el guardián no puede leer compose que estén en `/tmp`. Un servicio lanzado desde allí se muestra como «started with docker run», sin botones de allowlist ni de arreglo. Un escaneo que lances a mano no se ve afectado.
:::

## El aviso y sus botones

Cada aviso nombra el equipo, la regla, el servicio, el puerto y de dónde viene. Botones:

| Botón | Qué hace |
|---|---|
| **Apagar** (Stop) | Ejecuta `docker stop` sobre el contenedor. |
| **Cerrar puerta** (Close door) | Añade reglas propias a la cadena `DOCKER-USER`, etiquetadas `kage:<id>`. Las redes de `[network] allow` pueden seguir llegando al puerto. Mira [Firewall](/es/docs/firewall/). |
| **Es intencionado** (It's intended) | Añade una entrada de allowlist atada al compose. |
| **Mañana** (Tomorrow) | Silencia el aviso 24 horas. |
| **Arreglar de raíz** (Fix at the root) | Enseña antes el diff; un segundo botón escribe el arreglo y ejecuta `docker compose up -d <servicio>`. |

No siempre aparecen todos:

- **Es intencionado** y **Arreglar de raíz** necesitan un compose. Un contenedor lanzado con `docker run` solo recibe Apagar, Mañana y (si se puede) Cerrar puerta.
- **Cerrar puerta** solo se ofrece si el guardián puede cambiar el firewall: `iptables` presente y `CAP_NET_ADMIN`. Con iptables-legacy no se ofrece a un guardián sin root.
- **Arreglar de raíz** solo se ofrece cuando el guardián corre en una terminal, no bajo la unidad systemd: allí el directorio personal es de solo lectura y la unidad no podría escribir el compose. Usa `kagectl fix` en una terminal.

## Botones firmados

- Un botón lleva solo un token corto firmado, no la acción. Lo que hace se guarda en local, en tu máquina, ligado al nonce del token, así que reenviar o editar un mensaje no puede cambiar la acción.
- El token se firma con HMAC-SHA256 con una clave local (guardada en el archivo de secretos) y se comprueba en tiempo constante. La firma cubre el tipo de botón, el nonce, el chat y la caducidad.
- Funciona 10 minutos y una sola vez. Después el mensaje se edita y pierde los botones.
- Solo funciona en el chat emparejado, y solo se puede emparejar un chat privado. Una pulsación desde otro chat no hace nada y no gasta el botón real.
- Nada de lo que escribas en Telegram se ejecuta jamás. Las acciones son un menú cerrado (stop, allow, snooze, close, fix) y los nombres nunca pasan por un shell.
- Volver a ejecutar `kagectl pair telegram` genera una clave nueva, así que los botones anteriores dejan de valer.

El código de emparejado tiene seis cifras y solo se muestra en tu terminal; el emparejado espera 5 minutos y se detiene tras cinco códigos erróneos.

## Allowlist

«Es intencionado» añade una entrada `[[allow]]` a `config.toml` (mira [Configuración](/es/docs/configuration/)). Cubre un servicio de un compose. Las entradas necesitan la ruta absoluta de ese compose.

## Registro de acciones y deshacer

Todo lo que se hace desde Telegram va a un registro que solo se amplía, `~/.local/state/kage/actions.log`, con la hora, el actor, la acción y lo necesario para deshacerla. Nunca contiene tokens ni valores de variables.

```bash
kagectl log     # qué se hizo desde Telegram
kagectl undo    # deshace el último arreglo o puerta cerrada
```

- Tras un **arreglo**, `undo` restaura el compose desde su copia, si el archivo sigue siendo exactamente el que escribió el arreglo. No recrea el contenedor.
- Tras una **puerta cerrada**, `undo` la reabre. Reabrir necesita el firewall: ejecuta `sudo kagectl undo` (con sudo lee el registro del usuario que ejecutó sudo).

## Límites

- Los tests automáticos del guardián usan un Docker y un Telegram simulados. El 2026-11-19 se hizo además una prueba manual con un bot real de Telegram y Docker real (guardián v0.2): emparejado, avisos de `docker run` y de compose, **Apagar**, **Es intencionado**, botones reenviados y caducados, y el registro de acciones. **Cerrar puerta** y **Arreglar de raíz** no tienen una prueba registrada desde un chat real de Telegram. Los pasos están en `docs/manual-test-telegram.md` del repositorio.
- Solo un proceso puede leer las actualizaciones de un bot a la vez; mira [Solución de problemas](/es/docs/troubleshooting/).
- Telegram no cifra de extremo a extremo los chats con bots: el aviso le cuenta a Telegram tu equipo, servicio y puerto. Usa un chat privado.
