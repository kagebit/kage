---
title: Exposición (pulse)
description: kagectl exposure pregunta a pulse qué puertos de tu IPv4 pública responden desde Internet; qué sale de la máquina y sus límites.
---

:::caution
`kagectl exposure` está **probado con mocks, no probado en vivo.** pulse aún no está desplegado, así que el comando solo se ha ejecutado contra un pulse falso que sigue el contrato compartido. Nunca ha corrido contra un pulse real.
:::

## Qué hace

`kagectl exposure` pide a pulse, un servicio externo, que se conecte desde Internet a puertos de **la dirección IPv4 pública de esta máquina** y te dice qué responde.

```bash
kagectl exposure --ports 22,80,443
kagectl exposure            # sin --ports: los puertos TCP que los contenedores en marcha publican más allá de esta máquina
kagectl exposure --yes      # sin pregunta
kagectl exposure --json --yes
```

Sin `--ports` prueba los puertos TCP que los contenedores en marcha publican más allá de esta máquina, como mucho 16. Si no llega a Docker, te pide que indiques los puertos con `--ports`.

## Primero, el endpoint

**No hay endpoint por defecto.** Hasta que pongas uno, el comando lo dice y no envía nada:

```toml
[pulse]
endpoint = "https://pulse.example.invalid"   # marcador
```

El endpoint debe ser https (http plano solo hacia loopback), sin credenciales, ruta ni consulta. Nunca se siguen redirecciones. Mira [Configuración](/es/docs/configuration/).

## Qué sale de la máquina

Antes de sondear nada, kagectl pregunta a pulse qué dirección ve (`/whoami`) y te enseña:

- la IP que se va a probar,
- los puertos,
- qué sale de tu máquina: **la lista de puertos** y tu IP pública, que pulse ve de todos modos porque las peticiones salen de ella.

Luego pregunta. Los nombres de servicio se quedan en local. `--yes` se salta la pregunta, pero la IP, los puertos y el aviso de VPN se muestran igualmente; `--json` necesita `--yes`. Si respondes que no, no se sondea nada (la petición `/whoami` ya ha llegado a pulse, y el mensaje lo dice).

## Leer la respuesta

Cada puerto recibe un estado:

| Estado | Significado |
|---|---|
| `open` | Conectó: se llega desde Internet. |
| `closed` | Rechazado. |
| `filtered` | Sin respuesta antes del tiempo límite. |
| `unreachable` | Cualquier otro error: sin conclusión. |

Si pulse probó una IP distinta de la que confirmaste (tu dirección cambió entre las dos peticiones), kagectl lo avisa.

## Salvedades

- **VPN y Tailscale.** El resultado describe la IP pública **tal como la ve pulse**. Una VPN, un nodo de salida de Tailscale o una red distinta a la de tu servidor hacen que describa otra dirección. Detrás de un NAT compartido describe a todos los que usan esa IP.
- **Solo IPv4.** Una conexión solo IPv6 recibe un error (`ipv6_unsupported`). Las direcciones de origen privadas se rechazan (`private_source`).
- **Orientativo.** La respuesta es tan fiable como el endpoint de tu `config.toml`. kagectl la comprueba contra el contrato y quita los escapes de terminal de sus textos, pero un endpoint hostil aún podría mentir. Los textos se recortan y se sanean, se rechazan respuestas de más de 64 KiB y la petición caduca a los 20 segundos.

## Límites de pulse

Del contrato compartido:

- De 1 a 16 puertos por petición, cada uno entre 1 y 65535.
- Un límite por cliente: error `rate_limited`, HTTP 429, con cabecera `Retry-After`.
- Un tope diario por región: error `daily_limit`, HTTP 429, también con `Retry-After`. kagectl limita a 48 horas la espera que muestra.

## El contrato compartido

kagectl y pulse comparten un JSON Schema y ejemplos (`exposure.schema.json` y `examples.json`). kage guarda una copia idéntica byte a byte en `internal/exposure/testdata/contract/`, sincronizada con un script, y ambos proyectos fijan los archivos por SHA-256. kagectl decodifica las respuestas de forma estricta: se rechazan campos desconocidos, estados desconocidos, puertos no pedidos o repetidos, y direcciones IPv6 o inválidas. Para el formato JSON, mira la [referencia JSON](/es/docs/reference/json/).
