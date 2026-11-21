---
title: Preguntas frecuentes
description: Respuestas breves sobre qué cambia kagectl, qué envía, por qué UFW no basta y dónde funciona.
---

## ¿Cambia kage mi firewall?

Solo cuando pulsas **Cerrar puerta** en un aviso de Telegram (o ejecutas un undo como root). Entonces añade reglas propias a la cadena `DOCKER-USER`, etiquetadas `kage:<id>`, y nunca toca una regla que no escribió. `kagectl scan` solo lee. `kagectl fix` edita el compose que indiques, tras un diff y una confirmación. Mira [Firewall](/es/docs/firewall/).

## ¿Envía datos a algún sitio?

Sin telemetría. Las únicas llamadas de red que kage hace por su cuenta son:

- las peticiones salientes del guardián a la API de Telegram, solo después de emparejar un bot;
- `kagectl exposure`, solo con un endpoint que hayas configurado y tras confirmar. Envía la lista de puertos; el servicio ve tu IP pública.

Mira [Privacidad](/es/docs/legal/privacy/).

## ¿Por qué no usar simplemente UFW?

Docker publica los puertos con sus propias reglas (DNAT y luego la cadena `FORWARD`), así que las reglas de `INPUT` de UFW nunca ven esos paquetes: `ufw deny` no protege un puerto publicado. kage encuentra esos puertos en tus compose y contenedores. Detalles en [Firewall](/es/docs/firewall/).

## ¿Tiene relación con tamnd/kage?

No. Kage / `kagectl` no tiene relación con tamnd/kage, una herramienta para clonar webs.

## ¿En qué plataformas funciona?

linux/amd64 es la única plataforma probada. linux/arm64, darwin/amd64 y darwin/arm64 se compilan, sin probar. Las funciones de firewall apuntan a Debian y Ubuntu. Mira [Instalación](/es/docs/install/).

## ¿Necesito Docker para usarlo?

No para `kagectl scan --file compose.yml`: no necesita Docker, ni firewall, ni red. Un escaneo en vivo, el guardián y `exposure` sin `--ports` necesitan acceso a Docker.

## ¿Lee mis secretos?

No. Nunca lee el entorno de un contenedor en marcha ni imprime el valor de una variable, solo su nombre. R6 informa del nombre de un secreto en texto plano de un compose, no del valor.

## ¿Por qué el guardián necesita Telegram?

Es como llega hasta ti: creas tu propio bot y kage envía avisos con botones. kage solo hace peticiones salientes, así que no abre ningún puerto. Los botones están firmados, caducan a los 10 minutos y valen una sola vez. Mira [Guardián y Telegram](/es/docs/guard/).

## ¿Puedo fiarme de `kagectl exposure`?

Tómalo como orientativo. Está probado solo con mocks, porque pulse aún no está desplegado, y su respuesta es tan fiable como el endpoint que configures. Mira [Exposición](/es/docs/exposure/).

## ¿Funciona en CI?

Sí: `kagectl scan --file docker-compose.yml --fail-on high` sale con código 3 ante un hallazgo alto o crítico. Mira la [referencia JSON](/es/docs/reference/json/).
