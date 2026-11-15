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
service = "proxy"
port = 8080
note = "público a propósito"
```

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
- Los compose se leen en local. kage no hace llamadas de red propias, no tiene servicio en la nube ni telemetría.
- kage nunca lee el entorno de un contenedor en marcha, ni imprime el valor de una variable: solo su nombre. Los errores de lectura tampoco citan el archivo.
- El escaneo en vivo necesita acceso al socket de Docker. Pertenecer al grupo `docker` equivale a ser root.
- La v0.1 solo lee. No cambia reglas del firewall, contenedores ni archivos.
- Modelo de amenazas: [`THREAT_MODEL.md`](THREAT_MODEL.md). Cómo avisar de un problema: [`SECURITY.md`](SECURITY.md).

## Límites de la v0.1
- El firewall soportado es UFW en Debian y Ubuntu. Lo demás se indica como no soportado.
- **El escaneo en vivo (`kage scan` sin `--file`) solo se ha probado contra un Docker simulado.** No había un demonio real donde se construyó kage. Toma sus resultados como no verificados hasta compararlos con `docker ps`.
- Un puerto definido con una variable (`"${PORT}:80"`) se muestra como ilegible, no se evalúa: kage no expande variables ni lee `.env`.
- Una entrada de la allowlist casa por regla y nombre de servicio. En un escaneo en vivo cubre a cualquier contenedor que use ese nombre.
- Un puerto atado a una dirección concreta (no `0.0.0.0`) no lo avisan ni R1 ni R4.
- Sin guardián, sin avisos por Telegram y sin `fix` ni `undo`: llegan en v0.2 y v0.3.

## Coste
Ninguno. kage corre en tu máquina.

## Licencia
Apache-2.0. Ver [`LICENSE`](LICENSE). Los nombres "Kage" y "kagebit" y la mascota no quedan cubiertos por la licencia del código.

## Créditos
Hecho con [cobra](https://github.com/spf13/cobra), [Lip Gloss](https://github.com/charmbracelet/lipgloss),
el cliente de [Moby](https://github.com/moby/moby), [go.yaml.in/yaml](https://go.yaml.in/yaml/v3) y [BurntSushi/toml](https://github.com/BurntSushi/toml).
