---
title: Salida JSON
description: Campos de kagectl scan --json, códigos de salida, --fail-on para CI y el JSON de kagectl exposure.
---

## `kagectl scan --json`

La salida sigue el JSON Schema del repositorio en `docs/json-schema.json` (draft 2020-12). Es estable desde la v0.4: se pueden añadir campos, pero no renombrarlos ni quitarlos sin una versión mayor. Los tests comprueban contra el esquema la salida en vivo y la de `--file`.

### Nivel superior

| Campo | Tipo | Significado |
|---|---|---|
| `host` | texto | Nombre del equipo que ejecutó el escaneo. |
| `at` | texto | Cuándo se ejecutó el escaneo (RFC 3339). |
| `score` | entero | De 0 a 100. |
| `grade` | texto | De `A` a `F`. |
| `services` | entero | Cuántos servicios o contenedores se revisaron. |
| `findings` | lista | Todos los hallazgos, incluidos los marcados como intencionados. Siempre presente, posiblemente vacía. |
| `warnings` | lista de textos | Puertos que kagectl no pudo leer porque usan variables. Se omite si está vacía. |
| `firewall` | objeto | Solo en escaneos en vivo. |

### `findings[]`

| Campo | Significado |
|---|---|
| `rule` | Id de la regla, de `R1` a `R10`. |
| `severity` | `critical`, `high`, `medium` o `low`. |
| `service` | Nombre del servicio. |
| `source` | `compose` o `runtime`. |
| `port` | Objeto de puerto opcional (abajo). |
| `autofix` | `bind_loopback` o `none`. |
| `allowed` | `true` si está marcado como intencionado en la allowlist; no cuenta para la nota ni para `--fail-on`. |
| `title`, `why`, `fix` | Textos, en el idioma elegido. |

Objeto de puerto: `host_ip` (vacío si está atado a todas las interfaces), `host_port` (0 = lo elige Docker), `container_port`, `proto` y `exposure` (`loopback`, `specific` o `all`).

### `firewall`

| Campo | Significado |
|---|---|
| `backend` | `ufw`, `iptables-nft`, `iptables-legacy`, `nftables`, `none` o `unknown`. |
| `ufw_active` | booleano |
| `bypassed` | Puertos publicados que se saltan un UFW activo. |
| `unsupported` | Por qué el sistema no se soporta, cuando es el caso. |
| `iptables` | `nf_tables` o `legacy`; se omite si iptables no está instalado. |
| `docker_backend` | Backend de firewall de Docker; solo con Docker 28.1 o posterior. |
| `rules` | `read`, `needs_root` o `failed`. |
| `docker_user_rules` | Número de reglas de `DOCKER-USER` que Docker no escribió. Las reglas en bruto no se imprimen nunca. |

Los valores de los secretos nunca aparecen en el JSON: R6 solo informa del nombre de la variable.

## Códigos de salida

| Código | Significado |
|---|---|
| 0 | Hecho. |
| 1 | Error de ejecución. |
| 2 | Error de uso: opción, valor, argumento o comando desconocido; `kagectl fix` sin `-f`. |
| 3 | Hallazgos en el nivel de `--fail-on` o por encima. |

## `--fail-on` en CI

`--fail-on critical|high|med|medium|low` funciona con escaneos en vivo y con `--file`. Sin él, el código de salida es 0 aunque haya hallazgos. Los hallazgos de la allowlist no cuentan.

```yaml
# Paso de GitHub Actions: falla el trabajo con un hallazgo alto o crítico
- run: kagectl scan --file docker-compose.yml --fail-on high
```

## `kagectl exposure --json`

Imprime la respuesta de pulse como JSON. Necesita `--yes`, porque `--json` no pregunta nada. La forma es el contrato compartido con pulse (versión 1): petición `{"ports": [22, 80, 443]}` y respuesta:

```json
{
  "region": "eu-south-2",
  "ip": "203.0.113.7",
  "results": [
    { "port": 22, "state": "closed" },
    { "port": 80, "state": "open" },
    { "port": 443, "state": "filtered" },
    { "port": 5432, "state": "unreachable" }
  ]
}
```

`203.0.113.7` es una dirección de documentación (RFC 5737). `state` es `open`, `closed`, `filtered` o `unreachable`; `results` trae una entrada por puerto pedido, ordenada por puerto, como mucho 16. El esquema y los ejemplos del contrato están en el repositorio, en `internal/exposure/testdata/contract/`. Mira [Exposición](/es/docs/exposure/) para las salvedades: está probado solo con mocks.
