# kage

> Tu guardián de puertos Docker. · [English](README.md)

**Estado: v0.1.0, construida en local. Aún no publicada.**

Docker publica los puertos en su propia cadena del firewall, antes que las reglas que gestiona UFW. Una línea como
`"3306:3306"` en un compose deja tu base de datos en todas las interfaces aunque UFW diga "deny incoming".
kage lee tus archivos compose y tus contenedores en marcha, te dice qué puertas están abiertas y cómo cerrarlas.

Aquí irá una grabación de la terminal cuando haya una versión que grabar.

## Demo
Próximamente.

## Instalación
Todavía no hay instalador ni binario publicado. Compílalo desde el código con Go 1.27 o superior:

```
go build -o kage ./cmd/kage
```

## Uso
```
kage scan --file docker-compose.yml   # revisa un compose; no necesita Docker
kage scan                             # revisa los contenedores en marcha y el firewall
kage scan --file compose.yml --json   # para scripts y CI
kage doctor                           # qué ve kage en esta máquina
kage version
```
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

## Guardián y avisos por Telegram (v0.2)
kage puede vigilar Docker y escribirte por Telegram cuando un contenedor abre un puerto a todas las interfaces. Usas tu propio bot; kage solo hace peticiones salientes (long polling), así que nunca abre un puerto.

```bash
kage pair telegram     # pide el token del bot (oculto) y luego un código que envías al bot
sudo install -o root -g root -m 0755 ./kage /usr/local/bin/kage   # el servicio solo ejecuta un binario de root
sudo /usr/local/bin/kage guard on     # instala un servicio systemd que corre como tú, no como root
kage guard status
kage log               # lo que se ha hecho desde Telegram
kage fix -f compose.yml   # ata los puertos abiertos a 127.0.0.1 (diff, confirmación, copia)
kage undo              # deshace el último arreglo o puerta cerrada
sudo kage guard off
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
- `kage scan` solo lee. El guardián puede parar un contenedor y añadir al final de `config.toml`, y solo desde un botón firmado. No cambia reglas del firewall ni archivos compose.
- El servicio del guardián corre como tu usuario en el grupo `docker`, con `NoNewPrivileges`, `ProtectSystem=strict` y `CapabilityBoundingSet=CAP_NET_ADMIN`.
- Modelo de amenazas: [`THREAT_MODEL.md`](THREAT_MODEL.md). Cómo avisar de un problema: [`SECURITY.md`](SECURITY.md).

## Límites
- El firewall soportado es UFW en Debian y Ubuntu. Lo demás se indica como no soportado.
- **El escaneo en vivo (`kage scan` sin `--file`) solo se ha probado contra un Docker simulado.** No había un demonio real donde se construyó kage. Toma sus resultados como no verificados hasta compararlos con `docker ps`.
- Un puerto definido con una variable (`"${PORT}:80"`) se muestra como ilegible, no se evalúa: kage no expande variables ni lee `.env`.
- Una entrada de la allowlist cubre un servicio de un compose. Los contenedores lanzados con `docker run` no se pueden poner en la allowlist.
- **El guardián solo se ha probado con un Docker y un Telegram simulados.** La prueba real es [`docs/manual-test-telegram.md`](docs/manual-test-telegram.md).
- Un puerto atado a una dirección concreta (no `0.0.0.0`) no lo avisan ni R1 ni R4.
- El cierre de puertas (`DOCKER-USER`) no se ha probado en un sistema real hasta la prueba manual en una máquina desechable. Las reglas IPv6 no se tocan.

## Coste
Ninguno. kage corre en tu máquina.

## Licencia
Apache-2.0. Ver [`LICENSE`](LICENSE). Los nombres "Kage" y "kagebit" y la mascota no quedan cubiertos por la licencia del código.

## Créditos
Hecho con [cobra](https://github.com/spf13/cobra), [Lip Gloss](https://github.com/charmbracelet/lipgloss),
el cliente de [Moby](https://github.com/moby/moby), [go.yaml.in/yaml](https://go.yaml.in/yaml/v3) y [BurntSushi/toml](https://github.com/BurntSushi/toml).
