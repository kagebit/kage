# kage

> Tu guardián de puertos Docker. · [English](README.md)

> Kage / `kagectl` no tiene relación con tamnd/kage, una herramienta para clonar sitios web.

**Estado: v0.5.0, etiquetada en local, sin publicar. `kagectl exposure` está probado con mocks, sin probar en vivo.** Aún no hay archivos de release; compila desde el código (`go build ./cmd/kagectl`).

Docker publica los puertos en su propia cadena del firewall, antes que las reglas que gestiona UFW. Una línea como
`"3306:3306"` en un compose deja tu base de datos en todas las interfaces aunque UFW diga "deny incoming".
kage lee tus archivos compose y tus contenedores en marcha, te dice qué puertas están abiertas y cómo cerrarlas.

Aquí irá una grabación de la terminal cuando haya una versión que grabar.

## Demo
Próximamente.

## Instalación
Aún no hay versión publicada, así que no hay descarga. Hoy valen dos vías.

Compilar desde el código (Go 1.27 o superior):
```
go build -o kagectl ./cmd/kagectl
```
O compilar un snapshot local e instalarlo con el script (GoReleaser v2.20.2: `go install github.com/goreleaser/goreleaser/v2@v2.20.2`):
```
goreleaser release --snapshot --clean
sh scripts/install.sh --from-dir dist                # a ~/.local/bin/kagectl
sudo sh scripts/install.sh --system --from-dir dist  # a /usr/local/bin/kagectl, root:root 0755
```
`scripts/install.sh` es corto: léelo antes de ejecutarlo. Cuál usar:
- **Solo escanear:** el de por defecto, `~/.local/bin`.
- **Usar el guardián:** `--system`. `sudo kagectl guard on` rechaza un binario que no sea de root, y `/usr/local/bin/kagectl` lo es.

Sin `--from-dir` el script descarga de una URL que es un PLACEHOLDER hasta que exista una versión pública, y se niega a usarla.

**Límite de SHA-256.** El script comprueba el archivo contra `checksums.txt`. Eso solo detecta una descarga corrupta, no una versión manipulada, porque `checksums.txt` viene del mismo sitio que el archivo. La firma de las versiones (cosign o minisign) está pendiente y irá antes de publicar.

**Plataformas.** Solo linux/amd64 está probada. linux/arm64, darwin/amd64 y darwin/arm64 compilan, sin probar.

**Paquetes.** Hay una fórmula de Homebrew (`packaging/homebrew/kagectl.rb`) y un PKGBUILD de AUR (`packaging/aur/PKGBUILD`) preparados con URLs y hashes PLACEHOLDER. No se ha publicado nada.

## Uso
```
kagectl scan --file docker-compose.yml   # revisa un compose; no necesita Docker
kagectl scan                             # revisa los contenedores en marcha y el firewall
kagectl scan --file compose.yml --json   # para scripts y CI
kagectl doctor                           # qué ve kage en esta máquina
kagectl exposure --ports 22,80,443       # qué puertos de la IPv4 pública de esta máquina responden desde Internet (necesita pulse)
kagectl --version                        # versión, commit y fecha de compilación (igual que `kagectl version`)
```

### `kagectl exposure` (v0.5: probado con mocks, sin probar en vivo)
Pide a [pulse](https://github.com/kagebit/pulse) que se conecte desde Internet a puertos de **la IPv4 pública de
esta máquina**. Sin `--ports` prueba los puertos TCP que los contenedores en marcha publican fuera de esta máquina (como mucho 16).
- **Sin endpoint por defecto:** pulse aún no está desplegado. Cuando lo esté, pon `[pulse] endpoint = "https://…"`
  en `config.toml` (solo https). Hasta entonces el comando lo dice y no envía nada.
- **Antes de sondear nada** pregunta a pulse qué dirección ve (`/whoami`), enseña esa IP, los puertos y qué sale
  de la máquina (solo la lista de puertos), y pregunta. `--yes` se salta la pregunta; `--json` necesita `--yes`.
- **El resultado habla de la IP pública tal como la ve pulse.** Una VPN, un nodo de salida de Tailscale o una red
  distinta a la de tu servidor hacen que hable de otra dirección. Detrás de un NAT compartido, habla de todos los de esa IP.
- **Solo IPv4.** Una conexión solo IPv6 recibe un error.
- **Orientativo:** la respuesta vale lo que vale el endpoint de `config.toml`. kagectl la contrasta con el contrato
  y quita las secuencias de escape de su texto, pero un endpoint hostil podría mentir.
- **Probado solo con mocks:** un pulse falso que sigue el contrato compartido (`internal/exposure/testdata/contract`,
  copia idéntica de `pulse/contract`; `scripts/sync-pulse-contract.sh`). Nunca se ha ejecutado contra un pulse real.
Opciones: `--no-color`, `--lang en|es` (por defecto: archivo de configuración y después `$LANG`); `--file` se puede repetir.

Cada aviso resta puntos (crítico 25, alto 12, medio 6, bajo 2). La nota empieza en 100 y se traduce a una letra
de la A a la F. Reglas, textos y umbrales están en [`rules/rules.yaml`](rules/rules.yaml).

| Regla | Qué comprueba |
|---|---|
| R1 | Puerto de base de datos publicado en todas las interfaces |
| R2 | Socket de Docker montado en un contenedor |
| R3 | Contenedor privilegiado |
| R4 | Cualquier otro puerto publicado en todas las interfaces (salvo 80 y 443) |
| R5 | Modo de red del host |
| R6 | Secreto escrito en texto plano en el compose |
| R7 | Imagen con etiqueta `latest` o sin etiqueta |
| R8 | Sin límite de memoria |
| R9 | Sin healthcheck |
| R10 | Sin política de reinicio |

Para marcar un aviso como intencionado, añádelo a `~/.config/kage/config.toml`:

```toml
lang = "es"

[[allow]]
rule = "R4"
compose = "/srv/web/compose.yml"   # ruta absoluta del compose (obligatoria desde v0.2)
service = "proxy"
port = 8080
note = "público a propósito"
```

## Códigos de salida y CI
| Código | Significado |
|---|---|
| 0 | Hecho |
| 1 | Error en ejecución |
| 2 | Error de uso: opción, valor, argumento o comando desconocido; `kagectl fix` sin `-f` |
| 3 | Avisos iguales o superiores a `--fail-on` |

`--fail-on critical|high|med|medium|low` funciona con `kagectl scan` en vivo y con `--file`. Sin él, la salida es 0 aunque haya avisos. Los avisos de la allowlist no cuentan.

```yaml
# Paso de GitHub Actions: falla el job con un aviso alto o crítico
- run: kagectl scan --file docker-compose.yml --fail-on high
```

`--json` sigue [`docs/json-schema.json`](docs/json-schema.json). En los escaneos en vivo, el objeto `firewall` tiene: `backend` (`ufw`, `iptables-nft`, `iptables-legacy`, `nftables`, `none`, `unknown`), `iptables`, `docker_backend` (solo con Docker 28.1 o superior), `rules` (`read`, `needs_root`, `failed`) y `docker_user_rules` (un número; las reglas en bruto nunca se imprimen).

## Firewall sin UFW
- kage detecta el backend sin root.
- Lee las reglas en vivo (solo lectura) únicamente con `CAP_NET_ADMIN`, es decir, con `sudo kagectl scan`. Si no, `rules` es `needs_root`.
- `iptables` y `nft` se ejecutan por ruta absoluta, solo desde directorios del sistema que son de root.

Por qué Docker se salta el firewall: Docker publica un puerto con una regla DNAT en `PREROUTING`. Después el paquete pasa por la cadena `FORWARD`, no por `INPUT`, y Docker añade ahí sus propias reglas de aceptación. Tus reglas de `INPUT`, y las de UFW, nunca lo ven. Las reglas que deban valer para puertos publicados van en la cadena `DOCKER-USER`. Fuente: <https://docs.docker.com/engine/network/packet-filtering-firewalls/>.

## Compilar y probar
```
go test ./...                       # no necesita Docker
go test -tags integration ./...     # necesita Docker
goreleaser release --snapshot --clean
```
- Los tests de integración solo crean contenedores con la etiqueta `kage.test` y solo borran esos. Uno publica un momento un `httpd` de busybox (directorio vacío) en 0.0.0.0 de la máquina donde corre.
- El snapshot usa `-trimpath`, `-buildvcs=false` y fechas fijas en los archivos, así que los archivos son reproducibles.

`kagectl exposure` pasa a v0.5, porque depende de pulse.

## Guardián y avisos por Telegram (v0.2)
kage puede vigilar Docker y escribirte por Telegram cuando un contenedor abre un puerto a todas las interfaces. Usas tu propio bot; kage solo hace peticiones salientes (long polling), así que nunca abre un puerto.

```bash
kagectl pair telegram     # pide el token del bot (oculto) y luego un código que envías al bot
sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl   # el servicio solo ejecuta un binario de root
sudo /usr/local/bin/kagectl guard on     # instala un servicio systemd que corre como tú, no como root
kagectl guard status
kagectl log               # lo que se ha hecho desde Telegram
kagectl fix -f compose.yml   # ata los puertos abiertos a 127.0.0.1 (diff, confirmación, copia)
kagectl undo              # deshace el último arreglo o puerta cerrada
sudo kagectl guard off
```

Cada aviso trae botones: **Apagar** (`docker stop`), **Es intencionado** (añade a la allowlist una entrada atada al compose) y **Mañana** (silencio 24 h). Los botones van firmados, duran 10 minutos, sirven una vez y solo en el chat emparejado. Nada de lo que se escriba en Telegram se ejecuta. El token vive en `~/.config/kage/secrets` (permisos 600) o en `KAGE_TELEGRAM_TOKEN`.

## Arquitectura
```mermaid
flowchart LR
  compose[archivos compose] --> scan
  docker[demonio Docker] --> dockerx --> scan
  scan --> rules --> informe
  ufw[configuración de UFW] --> firewall --> informe
  informe --> ui[terminal o JSON]
```
Detalle: [`docs/architecture.md`](docs/architecture.md). Solo `internal/dockerx` habla con Docker.

## Seguridad
- Los compose se leen en local. Sin servicio en la nube ni telemetría. La única llamada de red propia es la del guardián a la API de Telegram, saliente y solo si lo emparejas.
- kage nunca lee el entorno de un contenedor en marcha, ni imprime el valor de una variable: solo su nombre. Los errores de lectura tampoco citan el archivo.
- El escaneo en vivo necesita acceso al socket de Docker. Pertenecer al grupo `docker` equivale a ser root.
- `kagectl scan` solo lee. `kagectl fix` edita el compose que le indicas, tras mostrar el diff y pedir confirmación. El guardián actúa solo desde un botón firmado: parar un contenedor, añadir a `config.toml`, añadir reglas propias etiquetadas en `DOCKER-USER` (Cerrar puerta) o escribir un arreglo (Arreglar de raíz).
- El servicio del guardián corre como tu usuario en el grupo `docker`, con `NoNewPrivileges`, `ProtectSystem=strict` y `CAP_NET_ADMIN` como única capacidad (ambiental, desde v0.3).
- Modelo de amenazas: [`THREAT_MODEL.md`](THREAT_MODEL.md). Cómo avisar de un problema: [`SECURITY.md`](SECURITY.md).

## Límites
- Backends de firewall detectados: UFW, iptables-nft, iptables-legacy y nftables. Las reglas en vivo solo se leen en iptables, y solo con `CAP_NET_ADMIN`. El backend nftables de Docker no está verificado.
- El escaneo en vivo está cubierto por tests de integración contra un demonio Docker real en linux/amd64. Compara sus resultados con `docker ps` en tu equipo.
- Un puerto definido con una variable (`"${PORT}:80"`) se muestra como ilegible, no se evalúa: kage no expande variables ni lee `.env`.
- Una entrada de la allowlist cubre un servicio de un compose. Los contenedores lanzados con `docker run` no se pueden poner en la allowlist.
- **El guardián solo se ha probado con un Docker y un Telegram simulados.** La prueba real es [`docs/manual-test-telegram.md`](docs/manual-test-telegram.md).
- Un puerto atado a una dirección concreta (no `0.0.0.0`) no lo avisan ni R1 ni R4.
- El cierre de puertas (`DOCKER-USER`, v0.3) nunca se ha ejecutado en una máquina real; falta la prueba manual en una máquina desechable. Las reglas IPv6 no se tocan.

## Coste
Ninguno. kage corre en tu máquina.

## Licencia
Apache-2.0. Ver [`LICENSE`](LICENSE) y [`NOTICE`](NOTICE). Módulos y fuentes de terceros: [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). Los nombres "Kage" y "kagebit" y la mascota no quedan cubiertos por la licencia del código ([`TRADEMARKS.md`](TRADEMARKS.md)).

## Créditos
Hecho con [cobra](https://github.com/spf13/cobra), [Lip Gloss](https://github.com/charmbracelet/lipgloss),
el cliente de [Moby](https://github.com/moby/moby), [go.yaml.in/yaml](https://go.yaml.in/yaml/v3) y [BurntSushi/toml](https://github.com/BurntSushi/toml).
