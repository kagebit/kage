---
title: Configuración
description: Dónde está config.toml y todas las claves que kagectl lee de él, con un ejemplo completo.
---

## Ubicación

kagectl lee un único archivo, `config.toml`, siguiendo la convención XDG:

- `$XDG_CONFIG_HOME/kage/config.toml` cuando `XDG_CONFIG_HOME` es una ruta absoluta;
- si no, `~/.config/kage/config.toml`.

Si no hay directorio personal, kagectl no recurre al directorio de trabajo (cualquiera podría dejar ahí una allowlist que oculte hallazgos). Si el archivo no existe, se usan los valores por defecto.

## Claves

| Clave | Tipo | Significado |
|---|---|---|
| `lang` | texto | Idioma de la salida: `en` o `es`. Manda `--lang`; sin ninguno decide `$LANG`. |
| `[[allow]]` | lista de tablas | Marca un hallazgo como intencionado. Claves abajo. |
| `[telegram] chat_id` | entero | El chat emparejado. Lo escribe `kagectl pair telegram`; normalmente no lo editas. |
| `[network] allow` | lista de textos | Redes que aún pueden llegar a una puerta cerrada con «Cerrar puerta», por ejemplo tu LAN y tu rango de Tailscale. Vacío: solo esta máquina. |
| `[pulse] endpoint` | texto | El despliegue de pulse al que pregunta `kagectl exposure`. Solo https. Sin valor por defecto. |

### Entradas `[[allow]]`

| Clave | Obligatoria | Significado |
|---|---|---|
| `rule` | sí | Id de la regla, por ejemplo `R4`. |
| `service` | sí | Nombre del servicio. |
| `compose` | sí | Ruta **absoluta** del compose del que sale el servicio. |
| `port` | no | Puerto del host; `0` o ausente significa cualquier puerto. |
| `note` | no | Texto libre para ti. |

Una entrada cubre un servicio de un compose. Un servicio con el mismo nombre en otro proyecto no la hereda, y los contenedores lanzados con `docker run` no se pueden añadir a la allowlist. Se exigen `rule`, `service` y un `compose` absoluto; se rechazan los caracteres de control y el UTF-8 inválido. Las entradas de la v0.1 (solo el nombre del servicio) se rechazan con un mensaje que dice cómo arreglarlas.

Los hallazgos de la allowlist siguen apareciendo en `--json` (con `allowed: true`) pero no cuentan para la nota ni para `--fail-on`.

## Ejemplo

```toml
lang = "es"

[[allow]]
rule = "R4"
compose = "/srv/web/compose.yml"
service = "proxy"
port = 8080
note = "público a propósito"

[telegram]
chat_id = 123456789   # lo escribe `kagectl pair telegram`

[network]
allow = ["192.168.1.0/24", "100.64.0.0/10"]

[pulse]
endpoint = "https://pulse.example.invalid"   # marcador: no hay valor por defecto
```

Las entradas de `[network] allow` deben ser redes como `192.168.1.0/24`. Una entrada incorrecta es un error, y `/0` se rechaza porque dejaría entrar a todo el mundo.

## Los secretos van aparte

El token del bot de Telegram y la clave que firma los botones **nunca** están en `config.toml`. Viven en `~/.config/kage/secrets` (permisos 600, en un directorio 0700). Un archivo `secrets` legible por otros usuarios se rechaza. `KAGE_TELEGRAM_TOKEN` en el entorno sustituye al token.

## Las claves desconocidas son un error

Una errata aquí podría ocultar o mostrar hallazgos sin avisar, así que una clave desconocida detiene a kagectl:

```text
config: unknown setting "alow"
```

El botón de Telegram «Es intencionado» añade por ti una entrada a este archivo. El guardián relee el archivo para su allowlist; si queda inválido, registra el error y sigue con la última allowlist buena.
