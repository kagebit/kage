---
title: Preguntas frecuentes
description: Respuestas breves sobre Kage by kagebit, qué cambia el comando kagectl, qué envía, cómo se deshace y dónde funciona.
---

## Lo básico

### ¿Qué es Kage?

Kage by kagebit es una herramienta de línea de comandos que lee tus archivos Docker Compose y tus contenedores en marcha y te dice qué puertos están abiertos a la red, lo grave que es cada uno y cómo cerrarlo. Funciona en tu máquina: sin cuentas y sin servicio en la nube. Mira la [Introducción](/es/docs/).

### ¿Por qué el comando es `kagectl` y no `kage`?

Kage es el nombre del proyecto y `kagectl` es lo que escribes. El comando cambió de nombre en la 0.4.1 para no chocar con otro programa que instala un binario `kage`. Kage / `kagectl` no tiene relación con tamnd/kage, una herramienta para clonar webs.

### ¿Cuánto cuesta?

Nada. El código tiene licencia Apache-2.0. Los nombres «Kage» y «kagebit» y la mascota quedan fuera de esa licencia; mira [Marcas](/es/docs/legal/trademarks/).

### ¿Puedo descargarlo?

Sí: los archivos para Linux y macOS están en la [portada](/es/#download). El código fuente está en [GitHub](https://github.com/kagebit/kage). Mira [Instalación](/es/docs/install/).

### ¿En qué plataformas funciona?

linux/amd64 es la única plataforma probada. linux/arm64, darwin/amd64 y darwin/arm64 se compilan, sin probar, y no hay versión para Windows. Las funciones de firewall apuntan a Debian y Ubuntu. Mira [Instalación](/es/docs/install/).

### ¿Necesito Docker para usarlo?

No para `kagectl scan --file compose.yml`: no necesita Docker, ni firewall, ni red. Un escaneo en vivo, el guardián y `exposure` sin `--ports` necesitan acceso a Docker.

## Puertos y hallazgos

### ¿Por qué no usar simplemente UFW?

Docker publica los puertos con sus propias reglas (DNAT y luego la cadena `FORWARD`), así que las reglas de `INPUT` de UFW nunca ven esos paquetes: `ufw deny` no protege un puerto publicado. Kage encuentra esos puertos en tus compose y contenedores. Detalles en [Firewall](/es/docs/firewall/).

### ¿Qué significa la nota de la A a la F?

La puntuación empieza en 100 y cada hallazgo resta: crítico 25, alto 12, medio 6, bajo 2. Los de gravedad media y baja cuentan una vez por regla. La puntuación se convierte en una nota. Las diez comprobaciones, desde una base de datos abierta a la red hasta un healthcheck o una política de reinicio que faltan, están en [Reglas](/es/docs/rules/).

### Un puerto está abierto a propósito. ¿Puedo quitar el aviso?

Sí. Añade una entrada `[[allow]]` a `config.toml`, o pulsa **Es intencionado** en un aviso de Telegram. Cada entrada cubre un servicio de un archivo compose, así que los contenedores creados con `docker run` no se pueden permitir. Mira [Configuración](/es/docs/configuration/).

### ¿Qué cambia `kagectl fix`?

Solo los puertos del archivo que indiques que estén abiertos a todas las interfaces (reglas R1 y R4): los ata a `127.0.0.1`. Tus comentarios y la sangría se mantienen. Muestra el diff, pregunta antes y guarda una copia junto al archivo. No recrea el contenedor: te imprime el comando de `docker compose` para hacerlo. Los puertos escritos con variables o rangos no se reescriben.

Después del cambio, otras máquinas ya no llegan directamente a ese puerto. Los contenedores de la misma red de Docker siguen hablándose por el nombre del servicio.

### ¿Se puede deshacer?

Sí. `kagectl undo` deshace el último arreglo o puerta cerrada, y si lo repites retrocede un paso más. Un compose solo se restaura si nadie lo ha editado desde el arreglo. Para reabrir una puerta cerrada hace falta `sudo kagectl undo`.

### ¿Funciona en CI?

Sí: `kagectl scan --file docker-compose.yml --fail-on high` sale con código 3 ante un hallazgo alto o crítico. Para una salida legible por programas, añade `--json`. Mira la [referencia JSON](/es/docs/reference/json/).

## Cambios en tu máquina

### ¿Cambia Kage mi firewall?

Solo cuando pulsas **Cerrar puerta** en un aviso de Telegram (o ejecutas un undo como root). Entonces añade reglas propias a la cadena `DOCKER-USER`, etiquetadas `kage:<id>`, y nunca toca una regla que no escribió. `kagectl scan` solo lee. Mira [Firewall](/es/docs/firewall/).

### ¿Una puerta cerrada sigue cerrada tras reiniciar?

No cuentes con ello. Kage no vuelve a poner las reglas tras un reinicio, así que, salvo que tu sistema guarde las reglas de iptables por su cuenta, el puerto vuelve a estar abierto. Además, solo cierra IPv4. Para cerrar un puerto de forma definitiva, arréglalo en el compose.

### ¿Necesito root?

Para escanear, no. `sudo kagectl scan` lee además las reglas activas del firewall. El guardián necesita `sudo` para instalar su servicio, pero el servicio corre como tu usuario, en el grupo `docker`. Pertenecer a ese grupo equivale a ser root.

### ¿Cómo lo quito?

1. Si cerraste alguna puerta, reábrela antes con `sudo kagectl undo`. Apagar el guardián no borra esas reglas.
2. Si activaste el guardián: `sudo kagectl guard off`.
3. Borra el binario (`~/.local/bin/kagectl` o `/usr/local/bin/kagectl`).
4. Para borrar también ajustes, emparejamiento y registro: `~/.config/kage` y `~/.local/state/kage`.

Las copias de tus compose que hizo `fix` se quedan junto a tus archivos.

## Privacidad y Telegram

### ¿Envía datos a algún sitio?

Sin telemetría. Las únicas llamadas de red que Kage hace por su cuenta son:

- las peticiones salientes del guardián a la API de Telegram, solo después de emparejar un bot;
- `kagectl exposure`, solo con un endpoint que hayas configurado, y tras confirmar (o pasar `--yes`). Envía la lista de puertos; el servicio ve tu IP pública.

Mira [Privacidad](/es/docs/legal/privacy/).

### ¿Lee mis secretos?

No. Nunca lee el entorno de un contenedor en marcha ni imprime el valor de una variable, solo su nombre. R6 informa del nombre de un secreto en texto plano de un compose, no del valor.

### ¿Por qué el guardián necesita Telegram?

Es como llega hasta ti: creas tu propio bot y Kage envía avisos con botones. Kage solo hace peticiones salientes, así que no abre ningún puerto. Los botones están firmados, caducan a los 10 minutos y valen una sola vez. Escanear y arreglar funcionan sin Telegram. Mira [Guardián y Telegram](/es/docs/guard/).

## Madurez

### ¿Puedo usarlo en producción con confianza?

Trátalo como una herramienta temprana. Es una versión 0.x: solo está probado linux/amd64 y **Cerrar puerta** se ha probado en una máquina virtual desechable con `iptables-nft` (mediante una herramienta de pruebas, no desde el botón de Telegram), no en producción. Contrasta sus resultados con `docker ps` en tu instalación.

### ¿Puedo fiarme de `kagectl exposure`?

Tómalo como orientativo. Está probado solo con mocks, porque el servicio pulse que necesita aún no está desplegado, y su respuesta es tan fiable como el endpoint que configures. Mira [Exposición](/es/docs/exposure/).
