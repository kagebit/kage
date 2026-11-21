---
title: Firewall
description: Por qué Docker se salta UFW, qué lee kagectl de tu firewall y cómo funciona Cerrar puerta y dónde se queda corto.
---

## Por qué Docker se salta UFW

Docker publica un puerto con una regla DNAT en la cadena `PREROUTING`. Después, el paquete pasa por la cadena `FORWARD`, no por `INPUT`, y Docker añade allí sus propias reglas de aceptación. Tus reglas de `INPUT`, y las que gestiona UFW, nunca lo ven. Las reglas que deben aplicarse a puertos publicados van en la cadena `DOCKER-USER`, que Docker evalúa antes que las suyas. Fuente: [Docker, packet filtering and firewalls](https://docs.docker.com/engine/network/packet-filtering-firewalls/).

Por eso `ufw deny` no protege un puerto publicado, y por eso kage revisa el compose y los contenedores en marcha en vez de fiarse de UFW.

## Qué lee kagectl

`kagectl scan` detecta el backend del firewall **sin root**:

| `firewall.backend` | Se detecta por |
|---|---|
| `ufw` | el archivo de configuración de UFW lo marca como activo |
| `iptables-nft` | `iptables --version` dice `nf_tables` |
| `iptables-legacy` | `iptables --version` dice `legacy` |
| `nftables` | Docker con su backend nftables, o la configuración guardada de nftables |
| `none`, `unknown` | no se reconoce nada |

También informa del backend de firewall del propio Docker (`iptables` o `nftables`), solo con Docker 28.1 o posterior.

Lee las **reglas vivas** (solo lectura) únicamente con `CAP_NET_ADMIN`, es decir, con `sudo kagectl scan`. Si no, `rules` es `needs_root`. En la salida JSON obtienes el número de reglas de `DOCKER-USER` que Docker no escribió, nunca las reglas en bruto. `iptables` y `nft` se ejecutan por ruta absoluta, solo desde directorios del sistema que son de root.

kage v1 entiende UFW en Debian y Ubuntu; en otros sistemas el estado explica por qué no se soporta.

## Cerrar puerta

El botón **Cerrar puerta** de un aviso del [guardián](/es/docs/guard/) añade reglas a `DOCKER-USER`:

- Cada regla casa con el puerto de destino **original** mediante conntrack (`--ctstate DNAT --ctorigdstport <puerto> --ctdir ORIGINAL`), porque para entonces Docker ya ha reescrito el destino. `--ctstate DNAT` también deja en paz el tráfico saliente de los contenedores hacia ese puerto en otros sitios.
- Una regla DROP cierra el puerto para todos, y reglas RETURN dejan pasar las redes de `[network] allow` en [config.toml](/es/docs/configuration/) (por ejemplo tu LAN y tu rango de Tailscale). El tráfico local de la propia máquina no pasa por `DOCKER-USER`.
- Cada regla lleva el comentario `kage:<id>`. kage nunca borra una regla sin esa etiqueta ni toca una que no escribió.
- IPv6 no se cambia: el mensaje dice que la puerta se cierra en IPv4.

### Copia y restauración

kage no vacía ni restaura la tabla entera, porque podría deshacer cambios que Docker hizo mientras tanto. En su lugar:

- Guarda en disco, por puerta, la especificación exacta de cada regla que inserta (`door-<id>.json` en su directorio de estado).
- Una puerta que se está escribiendo se marca antes como pendiente. Si el proceso muere a medias, el guardián quita lo insertado al arrancar de nuevo (`Recover`), y si falla un paso quita solo sus propias reglas.
- Verifica cada regla con `iptables -C` y borra exactamente esas reglas para reabrir.
- Todas las llamadas a `iptables` usan `-w` (esperar al bloqueo).
- `kagectl undo` (con `sudo`) reabre la última puerta cerrada.

### nft frente a legacy

| Backend | Cerrar puerta desde el guardián |
|---|---|
| iptables-nft | Funciona: basta `CAP_NET_ADMIN`. |
| iptables-legacy | **No se ofrece** a un guardián sin root. Un proceso sin root no puede abrir `/run/xtables.lock` (root:root 0600), ni siquiera con `CAP_NET_RAW`. Solo root puede cerrar, y `sudo kagectl undo` funciona como root. |
| Backend nftables de Docker | Sin verificar. |

El servicio recibe `CAP_NET_ADMIN` como capacidad ambiental y nada más. Mira [Guardián y Telegram](/es/docs/guard/).

## Qué se probó

:::caution
Cerrar puerta se probó en una **VM desechable** (2026-11-20) con iptables-nft. Se crearon las reglas, se bloqueó el tráfico de fuera, pasaron las redes permitidas y Tailscale, se mantuvo la salida de los contenedores, y `undo` dejó `DOCKER-USER`, `FORWARD` y la cadena `DOCKER` de `nat` idénticas.
:::

Límites de esa prueba:

- La acción se ejecutó con una herramienta de pruebas con el código y los permisos del servicio, **no** desde el botón de Telegram.
- El bloqueo se comprobó desde el lado del host, no desde un móvil por Wi-Fi.
- Con iptables-legacy, cerrar falló como proceso sin root (por eso el botón no se ofrece ahí); reabrir y deshacer no se probaron.
- No se ha ejecutado en una máquina de producción.
