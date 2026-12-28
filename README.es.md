<p align="center">
  <img src="docs/media/kage.svg" width="120" alt="Kage, la mascota: una pequeña figura oscura de guardián con borde niebla">
</p>

<h1 align="center">Kage</h1>

<p align="center"><strong>Encuentra los puertos de Docker que tu firewall cree estar bloqueando.</strong></p>

<p align="center"><a href="README.md">English</a> · Español</p>

> Kage / `kagectl` no tiene relación con tamnd/kage, una herramienta para clonar sitios web.

**Estado: v0.6.2.** Se descarga de [kagebit-kage.pages.dev](https://kagebit-kage.pages.dev/es/), que también tiene la documentación (EN/ES). Solo linux/amd64 está probado. `kagectl exposure` está probado con mocks, no en vivo.

<p align="center">
  <a href="docs/media/demo-es.mp4"><img src="docs/media/demo-es.webp" alt="Vídeo: kagectl analiza un compose, le pone una F por cuatro puertas abiertas, y kagectl fix ata los puertos a 127.0.0.1 hasta cerrarlas todas"></a>
</p>

<p align="center"><sub>14 s. Haz clic para abrir el vídeo con sonido.</sub></p>

## Qué es
`kagectl` es una herramienta de línea de comandos (Go, linux/amd64) que lee tus archivos Docker Compose y tus contenedores en marcha y te dice qué puertas están abiertas a la red, lo graves que son y cómo cerrarlas. Puntúa lo que encuentra de A a F, puede corregir el compose por ti y puede vigilar Docker y avisarte por Telegram cuando un contenedor abre un puerto en todas las interfaces.

Funciona en tu máquina. Sin servicio en la nube, sin telemetría y sin coste.

![Página de Kage: cuatro puertas abiertas con sus puertos, la salida real de kagectl scan con nota F y Kage delante](docs/media/readme-hero-es.png)

## El problema
Docker publica los puertos en su propia cadena del firewall, antes que las reglas que gestiona UFW. Una línea como `"3306:3306"` en un compose deja tu base de datos en todas las interfaces aunque UFW diga "deny incoming", así que `ufw deny` no protege un puerto publicado.

El motivo: Docker publica un puerto con una regla DNAT en `PREROUTING`. Después el paquete pasa por la cadena `FORWARD`, no por `INPUT`, y Docker añade ahí sus propias reglas de aceptación. Tus reglas de `INPUT`, y las de UFW, nunca lo ven. Las reglas que deben aplicarse a puertos publicados van en la cadena `DOCKER-USER`. Fuente: <https://docs.docker.com/engine/network/packet-filtering-firewalls/>.

## Instalación
```
curl -fsSLO https://kagebit-kage.pages.dev/install.sh
sh install.sh
```
Lee el script antes de ejecutarlo. También puedes compilarlo tú.

**Compilar desde el código** (Go 1.27.5 o superior):
```
go build -o kagectl ./cmd/kagectl
```

**Snapshot local más el script de instalación** (GoReleaser v2.20.2: `go install github.com/goreleaser/goreleaser/v2@v2.20.2`):
```
goreleaser release --snapshot --clean
sh scripts/install.sh --from-dir dist                # modo usuario: ~/.local/bin/kagectl
sudo sh scripts/install.sh --system --from-dir dist  # sistema: /usr/local/bin/kagectl, root:root 0755
```
`scripts/install.sh` es corto: léelo antes de ejecutarlo.
- **Solo escanear:** modo usuario, el de por defecto.
- **Usar el guardián:** `--system`. `sudo kagectl guard on` rechaza un binario que no sea de root, y `/usr/local/bin/kagectl` lo es.

Sin `--from-dir`, la copia del script que sirve la web descarga de la web; la de este repositorio lleva una URL marcador y se niega a usarla.

**Límite de SHA-256.** El script comprueba el archivo contra `checksums.txt`. Eso solo detecta una descarga corrupta, no una versión manipulada, porque `checksums.txt` viene del mismo sitio que el archivo. La firma de las versiones (cosign o minisign) sigue pendiente.

**Plataformas.** Solo linux/amd64 está probada. linux/arm64, darwin/amd64 y darwin/arm64 compilan, sin probar.

**Paquetes.** El paquete de AUR `kagectl-bin` (`packaging/aur/`) está preparado para la 0.6.2 y construye, pero aún no está publicado. La fórmula de Homebrew (`packaging/homebrew/kagectl.rb`) sigue con URLs y hashes PLACEHOLDER.

Si vienes de 0.4.0 o anterior: el comando pasó de `kage` a `kagectl` en 0.4.1. Mira el [changelog](CHANGELOG.md).

## Uso
| Comando | Qué hace |
|---|---|
| `kagectl scan --file compose.yml` | Revisa un compose; no necesita Docker |
| `kagectl scan` | Revisa los contenedores en marcha y el firewall |
| `kagectl scan ... --json` | Salida para máquinas: scripts y CI |
| `kagectl scan ... --fail-on high` | Código de salida 3 si hay un hallazgo de ese nivel o peor |
| `kagectl doctor` | Qué ve kage en esta máquina |
| `kagectl fix -f compose.yml` | Ata los puertos abiertos a 127.0.0.1 (diff, confirmación, copia de seguridad) |
| `kagectl undo` | Deshace el último arreglo o puerta cerrada |
| `kagectl pair telegram` | Empareja tu propio bot de Telegram (token en un prompt oculto) |
| `kagectl guard on` / `off` / `status` | Instala, quita o muestra el servicio guardián |
| `kagectl log` | Qué se hizo desde Telegram |
| `kagectl exposure --ports 22,80,443` | Qué puertos de la IPv4 pública de esta máquina responden desde Internet (necesita pulse) |
| `kagectl --version` | Versión, commit y fecha de compilación (igual que `kagectl version`) |

Opciones: `--no-color`, `--lang en|es` (por defecto: archivo de configuración, luego `$LANG`); `--file` se puede repetir.

Salida real (v0.4, nombre de máquina y rutas anonimizados), `kagectl scan --file compose.yml --lang es`, primeros hallazgos:

```
$ kagectl scan --file compose.yml --lang es
kage · homelab · 5 servicios
Nota F  0/100

 CRIT  R1  Puerto de base de datos abierto en todas las interfaces
           cache :6379 · db :3306
           Docker publica este puerto saltándose UFW. Cualquiera que llegue al host puede hablar con tu base de datos.
           Átalo a localhost: "127.0.0.1:6379:6379", o quita el puerto y usa una red interna.

 CRIT  R2  Socket de Docker montado dentro del contenedor
           portainer
           Quien controle este contenedor controla Docker, y Docker es root en el host. Montarlo en solo lectura no ayuda.
           Quita el montaje. Si el servicio necesita de verdad la API de Docker, pon delante un proxy de socket que filtre.
```

Y `kagectl fix`, que enseña el diff y guarda una copia de seguridad (esta salida del fixture está en inglés):

```
$ kagectl fix -f compose.yml --yes
~/homelab/compose.yml:24
-    ports: ["6379:6379"]
+    ports: ["127.0.0.1:6379:6379"]
~/homelab/compose.yml:17
-    ports: ["3306:3306"]
+    ports: ["127.0.0.1:3306:3306"]
Written. Backup: ~/homelab/compose.yml.kage-20261121T130946Z.bak
Undo with: kagectl undo
```

Cada hallazgo lleva una penalización (crítico 25, alto 12, medio 6, bajo 2). Los de gravedad media y baja cuentan una vez por regla, aunque se repitan en muchos servicios. La puntuación empieza en 100 y se traduce en una nota de A a F.

### Códigos de salida y CI
| Código | Significado |
|---|---|
| 0 | Hecho |
| 1 | Error de ejecución |
| 2 | Error de uso: opción, valor, argumento o comando desconocido; `kagectl fix` sin `-f` |
| 3 | Hallazgos en `--fail-on` o por encima |

`--fail-on critical|high|med|medium|low` funciona con `kagectl scan` en vivo y con `--file`. Sin él, el código de salida es 0 aunque haya hallazgos. Los hallazgos de la lista de permitidos no cuentan.

```yaml
# Paso de GitHub Actions: falla el job con un hallazgo alto o crítico
- run: kagectl scan --file docker-compose.yml --fail-on high
```

`--json` sigue [`docs/json-schema.json`](docs/json-schema.json). En los escaneos en vivo el objeto `firewall` tiene: `backend` (`ufw`, `iptables-nft`, `iptables-legacy`, `nftables`, `none`, `unknown`), `iptables`, `docker_backend` (solo con Docker 28.1 o superior), `rules` (`read`, `needs_root`, `failed`) y `docker_user_rules` (un recuento; las reglas en bruto nunca se imprimen).

### Marcar un hallazgo como intencionado
Añádelo a `~/.config/kage/config.toml`:

```toml
lang = "es"

[[allow]]
rule = "R4"
compose = "/srv/web/compose.yml"   # ruta absoluta del compose (obligatoria desde v0.2)
service = "proxy"
port = 8080
note = "público a propósito"
```

### Firewall sin UFW
- kage detecta el backend sin root.
- Lee las reglas en vivo (solo lectura) únicamente con `CAP_NET_ADMIN`, es decir, con `sudo kagectl scan`. Si no, `rules` es `needs_root`.
- `iptables` y `nft` se ejecutan por ruta absoluta, solo desde directorios del sistema que son de root.

### `kagectl exposure` (v0.5: probado con mocks, no en vivo)
Pide a [pulse](https://github.com/kagebit/pulse) (privado por ahora) que se conecte desde Internet a puertos de **la IPv4 pública de esta máquina**. Sin `--ports` prueba los puertos TCP que los contenedores en marcha publican fuera de esta máquina (como mucho 16).
- **Sin endpoint por defecto:** pulse aún no está desplegado. Cuando lo esté, pon `[pulse] endpoint = "https://…"` en `config.toml` (solo https). Hasta entonces el comando lo dice y no envía nada.
- **Antes de sondear nada** pregunta a pulse qué dirección ve (`/whoami`), enseña esa IP, los puertos y qué sale de la máquina (solo la lista de puertos), y pregunta. `--yes` se salta la pregunta; `--json` necesita `--yes`.
- **El resultado habla de la IP pública tal como la ve pulse.** Una VPN, un nodo de salida de Tailscale o una red distinta de la de tu servidor hacen que describa otra dirección. Detrás de un NAT compartido describe a todos los de esa IP.
- **Solo IPv4.** Una conexión solo IPv6 da un error.
- **Orientativo:** la respuesta es tan fiable como el endpoint de `config.toml`. kagectl la comprueba contra el contrato y quita los escapes de terminal de su texto, pero un endpoint hostil aún podría mentir.
- **Probado solo con mocks:** un pulse falso que sigue el contrato compartido (`internal/exposure/testdata/contract`, copia idéntica byte a byte de `pulse/contract`; `scripts/sync-pulse-contract.sh`). Nunca se ha ejecutado contra un pulse real.

## Reglas
Las reglas, sus textos y los umbrales viven en [`rules/rules.yaml`](rules/rules.yaml).

| Regla | Gravedad | Qué comprueba |
|---|---|---|
| R1 | crítica | Puerto de base de datos abierto en todas las interfaces |
| R2 | crítica | Socket de Docker montado dentro del contenedor |
| R3 | crítica | Contenedor en modo privilegiado |
| R4 | alta | Cualquier otro puerto abierto en todas las interfaces (salvo 80 y 443) |
| R5 | alta | Contenedor con la red del host |
| R6 | alta | Secreto escrito en texto plano en el compose (solo se muestra el nombre de la variable, nunca el valor) |
| R7 | media | Imagen con la etiqueta `latest` o sin etiqueta |
| R8 | media | Sin límite de memoria |
| R9 | baja | Sin healthcheck |
| R10 | baja | Sin política de reinicio |

## Guardián con Telegram
kage puede vigilar Docker y avisarte por Telegram cuando un contenedor abre un puerto en todas las interfaces (R1, R4). Usas tu propio bot; kage solo hace peticiones salientes (long polling), así que nunca abre un puerto. Los eventos de arranque de Docker se leen como un flujo, sin sondeo.

```bash
kagectl pair telegram     # pide el token del bot (oculto) y luego un código que envías al bot
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl   # el servicio solo ejecuta un binario de root
sudo /usr/local/bin/kagectl guard on     # instala un servicio systemd que corre como tú, no como root
kagectl guard status
sudo kagectl guard off
```

Cada aviso trae botones:

| Botón | Qué hace |
|---|---|
| **Stop** | `docker stop` al contenedor |
| **Close door** (cerrar puerta) | Añade reglas propias a `DOCKER-USER`, etiquetadas `kage:<id>`; las redes de `[network] allow` en `config.toml` siguen llegando (mira los [límites](#límites-honestos)) |
| **It's intended** (es intencionado) | Añade una entrada a la lista de permitidos ligada al compose |
| **Tomorrow** (mañana) | Silencia el aviso 24 h |
| **Fix at the root** (arreglar de raíz) | Enseña antes el diff; un segundo botón firmado escribe el arreglo y ejecuta `docker compose up -d <servicio>` |

Los botones van firmados (HMAC), valen 10 minutos, se usan una sola vez y solo funcionan en el chat emparejado (solo chats privados). Nada de lo que se escriba en Telegram se ejecuta jamás. Todo lo hecho desde Telegram queda en `kagectl log`.

**El token** solo se escribe en un prompt oculto (o se exporta como `KAGE_TELEGRAM_TOKEN`). Se guarda en `~/.config/kage/secrets` (modo 600), nunca en `config.toml` ni en logs ni en mensajes de error.

Cómo probarlo con un bot real: [`docs/manual-test-telegram.md`](docs/manual-test-telegram.md).

## Arquitectura
```mermaid
flowchart LR
  cli["cmd/kagectl"] --> scan["internal/scan"]
  cli --> guard["internal/guard"]
  cli --> exposure["internal/exposure"]
  cli --> ui["internal/ui<br/>terminal, JSON"]

  compose[("archivos compose")] --> scan
  docker[("demonio Docker")] --> dockerx["internal/dockerx"]
  dockerx --> scan
  scan --> rules["internal/rules<br/>rules.yaml"]
  scan --> firewall["internal/firewall"]
  config["internal/config<br/>config.toml, secretos"] --> scan

  dockerx -- "eventos de arranque" --> guard
  guard --> rules
  guard --> telegram["internal/notify/telegram"]
  guard --> actions["internal/actions<br/>botones firmados, registro de undo"]
  actions --> dockerx
  actions --> firewall
  actions --> compose
  telegram <--> tg(["API de Telegram"])
  exposure <--> pulse(["pulse"])
```
Solo `internal/dockerx` habla con Docker, solo `internal/notify/telegram` habla con Telegram y solo `internal/actions` cambia el sistema. Detalles: [`docs/architecture.md`](docs/architecture.md).

## Seguridad
- Los compose se leen en local. Sin servicio en la nube y sin telemetría. Las únicas llamadas de red propias son las peticiones salientes del guardián a la API de Telegram (solo cuando lo emparejas) y `kagectl exposure` (solo con un endpoint configurado y tras tu confirmación).
- kage nunca lee el entorno de un contenedor en marcha ni imprime el valor de una variable, solo su nombre. Los errores de lectura tampoco citan el archivo.
- Un escaneo en vivo necesita acceso al socket de Docker. Pertenecer al grupo `docker` equivale a ser root.
- `kagectl scan` solo lee. `kagectl fix` edita el compose que nombras, tras un diff y una confirmación. El guardián solo actúa desde un botón firmado.
- **Mínimo privilegio:** el servicio guardián corre como tu usuario, en el grupo `docker`, no como root. Su unidad systemd usa `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=read-only`, `PrivateTmp=yes` y un `CapabilityBoundingSet` con solo `CAP_NET_ADMIN` (la única capacidad ambiente, desde v0.3), con escritura solo en sus directorios de configuración y de estado y en `/run/xtables.lock`.
- Los secretos viven en un archivo aparte (modo 600), nunca en la configuración, los logs ni `--json`.
- Modelo de amenazas: [`THREAT_MODEL.md`](THREAT_MODEL.md). Para avisar de un problema: [`SECURITY.md`](SECURITY.md).

## Límites honestos
- **Close door** solo funciona del todo con **iptables-nft**, donde basta `CAP_NET_ADMIN`. Con **iptables-legacy** un proceso que no es root no puede abrir `/run/xtables.lock`, así que el botón no se ofrece; solo funciona `sudo kagectl undo`, como root.
- El Close door de v0.3 se probó en una VM desechable (2026-11-20, [`docs/vm-results-2026-11-20.md`](docs/vm-results-2026-11-20.md)) con iptables-nft: crea las reglas, bloquea el tráfico de fuera, deja pasar las redes permitidas y Tailscale, mantiene la salida del contenedor y `undo` deja las cadenas idénticas. En esa VM la acción se ejecutó con una herramienta de pruebas, con el código y los permisos del servicio, **no** desde el botón de Telegram, y el bloqueo se comprobó desde el host, no desde un móvil por Wi-Fi. No se ha ejecutado en una máquina de producción. Las reglas IPv6 no se tocan.
- El servicio guardián corre con `PrivateTmp=yes`, así que no puede leer compose bajo `/tmp`: un servicio arrancado desde ahí se muestra como "arrancado con docker run" (sin botones de permitir ni de arreglo). Un escaneo que lances a mano no se ve afectado.
- **Los tests automáticos del guardián usan un Docker y un Telegram simulados.** El 2026-11-19 se hizo además una prueba manual con un bot real y Docker real (v0.2): emparejado, avisos, Apagar, Es intencionado, botones reenviados y caducados, registro de acciones. Cerrar puerta y Arreglar de raíz no tienen una prueba registrada desde un chat real de Telegram. Pasos: [`docs/manual-test-telegram.md`](docs/manual-test-telegram.md).
- Solo linux/amd64 está probada. El backend nftables de Docker no está verificado. El escaneo en vivo tiene tests de integración contra un demonio Docker real en linux/amd64; compara sus resultados con `docker ps` en tu propia instalación.
- `kagectl exposure`: solo IPv4, probado solo con mocks (pulse no está desplegado), sin endpoint por defecto.
- Un puerto fijado con una variable (`"${DB_PORT}:5432"`) cuenta como abierto salvo que el archivo indique una dirección de loopback. kage nunca lee `.env`, así que da por hecho que la variable contiene un número de puerto. Si la variable es la dirección o el puerto del contenedor, la entrada se muestra como ilegible.
- Una entrada de la lista de permitidos cubre un servicio de un compose. Los contenedores lanzados con `docker run` no se pueden permitir.
- Un puerto atado a una dirección concreta (no `0.0.0.0`) no lo señalan R1 ni R4.

## Compilar y probar
```
go test ./...                       # no necesita Docker
go test -tags integration ./...     # necesita Docker
goreleaser release --snapshot --clean
```
Los tests de integración solo crean contenedores con la etiqueta `kage.test` y solo borran esos. Uno publica brevemente un `httpd` de busybox (directorio vacío) en 0.0.0.0 de la máquina que lo ejecuta. El build snapshot usa `-trimpath`, `-buildvcs=false` y fechas de archivo fijas, así que los archivos son reproducibles. Para contribuir: [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Versiones
Historial completo en [`CHANGELOG.md`](CHANGELOG.md). Etiquetas: v0.1.0-rc.1, v0.1.0, v0.2.0, v0.3.0, v0.4.0, v0.4.1, v0.4.2, v0.5.0 (sin release pública todavía).

## Licencia y créditos
Apache-2.0. Mira [`LICENSE`](LICENSE) y [`NOTICE`](NOTICE). Módulos y tipografías de terceros: [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). Los nombres "Kage" y "kagebit" y la mascota no están cubiertos por la licencia del código ([`TRADEMARKS.md`](TRADEMARKS.md)).

Hecho con [cobra](https://github.com/spf13/cobra), [Lip Gloss](https://github.com/charmbracelet/lipgloss), el cliente de [Moby](https://github.com/moby/moby), [go.yaml.in/yaml](https://go.yaml.in/yaml/v3) y [BurntSushi/toml](https://github.com/BurntSushi/toml).
