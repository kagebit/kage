---
title: Introducción
description: Qué es kage, qué problema resuelve, qué comprueba y en qué punto está el proyecto.
---

**Kage** encuentra los puertos de Docker que tu firewall cree estar bloqueando. Su comando es `kagectl`, una herramienta de línea de comandos en Go (linux/amd64).

**Empieza aquí:** [Instalación](/es/docs/install/) → [Primeros pasos](/es/docs/quickstart/) → [Reglas R1–R10](/es/docs/rules/).

## El problema

Docker publica los puertos en su propia cadena del firewall, por delante de las reglas que gestiona UFW. Una línea como `"3306:3306"` en un compose deja tu base de datos en todas las interfaces aunque UFW diga «deny incoming». `ufw deny` no protege un puerto publicado. El porqué está en [Firewall](/es/docs/firewall/).

## Qué comprueba

`kagectl` lee tus archivos Docker Compose y tus contenedores en marcha, y te dice qué puertas están abiertas a la red, lo graves que son y cómo cerrarlas. Aplica diez reglas (R1 a R10): puertos de bases de datos, socket de Docker, contenedores privilegiados, puertos abiertos, red del host, secretos en texto plano, imágenes `:latest`, límite de memoria, healthcheck y política de reinicio. El resultado es una nota de la A a la F.

Además puede:

- arreglar el compose por ti (diff, confirmación, copia de seguridad, `kagectl undo`);
- vigilar Docker y avisarte por Telegram cuando un contenedor abre un puerto a todas las interfaces (el [guardián](/es/docs/guard/));
- cerrar una puerta del firewall desde un botón de Telegram ([Firewall](/es/docs/firewall/));
- preguntar a un servicio externo si los puertos de tu IPv4 pública responden desde Internet ([Exposición](/es/docs/exposure/)).

## Cómo está hecho

- Corre en tu máquina. Sin servicio en la nube, sin telemetría y sin coste.
- Los compose se leen en local. Las únicas llamadas de red que hace por su cuenta son las peticiones salientes del guardián a la API de Telegram (solo tras emparejarlo) y `kagectl exposure` (solo con un endpoint configurado y tras confirmar). Detalles en [Seguridad](/es/docs/security/) y [Privacidad](/es/docs/legal/privacy/).
- `kagectl scan` solo lee. `kagectl fix` edita el compose que indiques, tras un diff y una confirmación. El guardián solo actúa desde un botón firmado.

## Estado

**v0.5.0, etiquetada en local, sin publicar.** Todavía no hay archivos de release: se compila desde el código ([Instalación](/es/docs/install/)). `kagectl exposure` está probado con mocks, no en vivo. Solo linux/amd64 está probado. La acción «Cerrar puerta» del firewall se probó en una VM desechable, no en una máquina de producción.

## Siguientes pasos

1. [Instala](/es/docs/install/) kagectl.
2. Sigue los [Primeros pasos](/es/docs/quickstart/): escanear, arreglar, deshacer.
3. Ajusta tu [configuración](/es/docs/configuration/) y marca los puertos intencionados.
4. Activa el [guardián](/es/docs/guard/) si quieres avisos por Telegram.
5. Lee la [referencia JSON](/es/docs/reference/json/) para usarlo en CI.
6. [Preguntas frecuentes](/es/docs/faq/) y [Solución de problemas](/es/docs/troubleshooting/).

:::note
Kage / `kagectl` no tiene relación con tamnd/kage, una herramienta para clonar webs.
:::
