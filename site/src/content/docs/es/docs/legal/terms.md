---
title: Términos y licencia
description: Un resumen claro de la licencia Apache-2.0 que cubre el código de kage y de los riesgos de usarlo; borrador pendiente de revisión.
---

:::caution
Borrador, no es asesoramiento legal. Pendiente de revisión.
:::

El código de kage tiene licencia **Apache License, Version 2.0**. Esta página es un resumen en lenguaje llano; el texto completo es el archivo `LICENSE` que se distribuye con kage, y es la única versión con validez. El archivo `NOTICE` también se distribuye con él.

## Términos clave de la licencia

- **Permiso.** Puedes usar, copiar, modificar y distribuir el código, también con fines comerciales y sin coste. La licencia además concede una licencia de patentes sobre las contribuciones de cada colaborador, tal como describe el texto.
- **Condiciones.** Si distribuyes el código o una versión modificada, debes conservar los avisos de licencia, copyright y atribución, incluir una copia de la licencia e indicar los cambios que hayas hecho en los archivos.
- **Sin concesión de marca.** La licencia no te da derecho a usar los nombres, marcas ni la mascota del proyecto. Mira [Marcas](/es/docs/legal/trademarks/).
- **Sin garantía.** El software se ofrece **«tal cual» («AS IS»)**, sin garantías ni condiciones de ningún tipo.
- **Limitación de responsabilidad.** Los autores y colaboradores no responden de los daños derivados del uso del software, como detalla el texto de la licencia.

## Úsalo bajo tu responsabilidad

kage es software joven: la v0.5.0 está etiquetada en local y sin publicar, y solo linux/amd64 está probado. En concreto:

- **Cerrar puerta** cambia las reglas de tu firewall (añade reglas a `DOCKER-USER`). Se ha probado en una VM desechable, no en una máquina de producción, y IPv6 no se cambia.
- **Arreglar** edita tu compose. kagectl guarda una copia junto a él y `kagectl undo` la restaura, pero eres tú quien debe revisar el diff y recrear los contenedores.
- **Apagar** detiene un contenedor; apagar el equivocado puede interrumpir un servicio.
- **`kagectl exposure`** está probado solo con mocks y su respuesta es orientativa. Una nota, un hallazgo o un «todo en orden» de kage no garantizan que tu sistema sea seguro.

Prueba antes los cambios en una máquina que te puedas permitir romper.

## Software de terceros

kagectl incluye módulos de Go de terceros con sus propias licencias. Mira [Avisos de terceros](/es/docs/legal/third-party/).
