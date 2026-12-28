---
title: Solución de problemas
description: Problemas documentados en las fuentes de kage, cada uno con síntoma, causa y arreglo.
---

Aquí solo hay problemas que aparecen en el código, los tests o los documentos del repositorio.

## «cannot reach Docker»

- **Síntoma:** un `kagectl scan` en vivo se detiene con `cannot reach Docker. To check a compose file without it: kagectl scan --file docker-compose.yml`. `kagectl exposure` sin `--ports` también dice que no llega a Docker.
- **Causa:** un escaneo en vivo necesita acceso al socket de Docker. El mensaje no distingue si Docker está parado o si tu usuario no puede abrir el socket.
- **Arreglo:** comprueba que Docker corre y que tu usuario puede usarlo. Ten en cuenta que pertenecer al grupo `docker` equivale a ser root. Sin Docker aún puedes escanear un archivo (`--file`) o dar puertos a `exposure` con `--ports`. `kagectl doctor` muestra qué puede ver kagectl.

## `sudo kagectl guard on` rechaza el binario

- **Síntoma:** el mensaje dice que el binario (o una carpeta por encima) puede cambiarlo un usuario distinto de root.
- **Causa:** el servicio ejecuta el binario con acceso a Docker, que en la práctica es root, así que no debe poder reescribirlo tu usuario.
- **Arreglo:** instálalo como root y ejecuta esa copia:
  ```bash
  sudo install -o root -g root -m 0755 ./kagectl /usr/local/bin/kagectl
  sudo /usr/local/bin/kagectl guard on
  ```

## `guard on` pide sudo, o rechaza root

- **Síntoma:** `this writes /etc/systemd/system/kage-guard.service: run it with sudo`, o `run it with sudo from your own account: the guard runs as you, never as root`.
- **Causa:** la unidad es un archivo del sistema, pero el servicio debe correr como el usuario que emparejó Telegram.
- **Arreglo:** ejecuta `sudo kagectl guard on` desde tu propia cuenta, no desde una shell de root.

## El guardián no lee mi compose en `/tmp`

- **Síntoma:** un aviso dice que el contenedor se «started with docker run» y no tiene los botones **Es intencionado** ni **Arreglar de raíz**, aunque lo lanzaste con compose.
- **Causa:** el servicio corre con `PrivateTmp=yes`, así que no ve `/tmp`.
- **Arreglo:** mantén los proyectos compose fuera de `/tmp`. Un escaneo a mano no se ve afectado.

## No aparece «Cerrar puerta», o sale `needs_root`

- **Síntoma:** los avisos no tienen **Cerrar puerta**; o `kagectl scan` muestra las reglas como `needs_root`.
- **Causa (botón):** con iptables-legacy, un proceso sin root no puede abrir `/run/xtables.lock` (root:root 0600), ni con `CAP_NET_RAW`, así que el botón no se ofrece al guardián. El botón también necesita `iptables` y `CAP_NET_ADMIN`.
- **Causa (`needs_root`):** las reglas vivas solo se leen con `CAP_NET_ADMIN`.
- **Arreglo:** `iptables --version` muestra `nf_tables` o `legacy`. Con iptables-nft el guardián tiene lo que necesita. Para leer reglas, ejecuta `sudo kagectl scan`. Con legacy, cerrar y reabrir se hace como root: `sudo kagectl undo` funciona. Mira [Firewall](/es/docs/firewall/).

## No aparece «Arreglar de raíz»

- **Causa:** el botón solo se ofrece cuando el guardián corre en una terminal. Bajo la unidad systemd el directorio personal es de solo lectura, así que el guardián no podría escribir el compose.
- **Arreglo:** ejecuta `kagectl fix -f compose.yml` en una terminal.

## Telegram «Conflict», o el emparejado dice que el guardián lee el bot

- **Síntoma:** `kagectl pair telegram` falla con `the guard is reading this bot right now; run sudo kagectl guard off, pair, then sudo kagectl guard on`. Dos guardianes sondeando el mismo bot provocan el mismo error `Conflict` de Telegram.
- **Causa:** Telegram permite un solo lector por bot, y ese es el guardián.
- **Arreglo:** apaga el guardián, empareja y vuelve a encenderlo. No ejecutes dos guardianes sobre el mismo bot.

## «the button key in the secrets file is missing or damaged»

- **Arreglo:** ejecuta de nuevo `kagectl pair telegram`. Genera una clave nueva, así que los botones anteriores dejan de valer. Si el guardián dice «not paired», empareja primero.

## `config: unknown setting "..."` o `allow entry N: ...`

- **Causa:** `config.toml` tiene una clave que kagectl no conoce (una errata cambiaría en silencio lo que se informa), o una entrada `[[allow]]` no tiene `rule`, `service` o una ruta `compose` absoluta.
- **Arreglo:** corrige la clave (mira [Configuración](/es/docs/configuration/)). Para `[network] allow`, usa redes como `192.168.1.0/24`; `/0` se rechaza.

## `kagectl exposure`: «no pulse endpoint configured»

- **Causa:** no hay endpoint por defecto, porque pulse aún no está desplegado. No se envió nada.
- **Arreglo:** cuando exista un endpoint, pon `[pulse] endpoint = "https://…"` en `config.toml`. Mira [Exposición](/es/docs/exposure/).

## `kagectl exposure`: otros errores

- `--json asks nothing: add --yes`: `--json` necesita `--yes`.
- `no answer on stdin: add --yes`: no se pudo leer la respuesta a la pregunta; usa `--yes`.
- `ipv6_unsupported`: te conectas solo por IPv6; pulse prueba IPv4.
- `rate_limited` y `daily_limit`: se alcanzó el límite por cliente o el tope diario de la región; prueba más tarde (kagectl muestra la espera que pide pulse).

## Un puerto definido con una variable sale «ilegible»

- **Causa:** la dirección o el puerto del contenedor es una variable, como en `"${BIND}:5432:5432"`, y kagectl nunca lee `.env`. Una variable que solo fija el puerto del host, como en `"${DB_PORT}:5432"`, se juzga como un puerto abierto.
- **Arreglo:** escribe el puerto literalmente para que se compruebe.
