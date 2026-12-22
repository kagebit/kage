---
title: Privacidad
description: Qué hacen kagectl y esta web de documentación con los datos, en hechos.
---

**Responsable y contacto de privacidad:** kagebit · `privacy@kagebit.qzz.io` (para avisos de seguridad, usa [GitHub Security Advisories](https://github.com/kagebit/kage/security/advisories/new)).

## kagectl

`kagectl` corre en local, en tu máquina. No tiene telemetría ni cuentas. Lee tus compose y, en los escaneos en vivo, tu demonio de Docker y el estado del firewall, y no los envía a ningún sitio.

### Llamadas de red que hace

Solo hay dos, y ninguna ocurre si no la has configurado:

**1. API de bots de Telegram** (el guardián y `kagectl pair telegram`). Solo después de emparejar tu propio bot. El guardián hace únicamente peticiones salientes; no abre ningún puerto. Lo que va a Telegram:

- los mensajes de aviso: el nombre del equipo, la hora, el id y el título de la regla, el nombre del servicio, el puerto, la ruta del compose (acortada si es muy larga) y la explicación de la regla;
- el intercambio de emparejado (el código que envías, un mensaje de confirmación) y tus pulsaciones de botón, como datos de callback que solo llevan un token corto firmado;
- cuando pulsas **Arreglar de raíz**: las líneas del compose que cambiarían, antes y después (un mapeo de puerto como `"5432:5432"` → `"127.0.0.1:5432:5432"`);
- las ediciones que se hacen a un mensaje tras pulsar un botón.

El token de tu bot se guarda en local, y la API de Telegram lo lleva en la dirección de la petición, como exige la API de bots; kagectl lo quita de todos los mensajes de error. El tratamiento que Telegram hace de tus datos lo cubren las políticas de Telegram, no esta página. Telegram no cifra de extremo a extremo los chats con bots.

**2. pulse** (solo `kagectl exposure`, solo con un `[pulse] endpoint` que hayas configurado, y tras confirmar salvo que pases `--yes`). Lo que sale de la máquina: la lista de puertos. pulse además ve tu IP pública, porque la petición sale de ella. Una primera petición (`/whoami`, cuerpo `{}`) pregunta qué dirección ve pulse. Los nombres de servicio se quedan en local. No hay endpoint por defecto.

### Archivos que escribe

| Qué | Dónde | Notas |
|---|---|---|
| Configuración | `~/.config/kage/config.toml` (o bajo `$XDG_CONFIG_HOME`) | Idioma, allowlist, id del chat emparejado, redes permitidas, endpoint de pulse. Sin secretos. |
| Secretos | `~/.config/kage/secrets` | Token del bot y la clave que firma los botones. Permisos 600, en un directorio 0700. |
| Registro de acciones | `~/.local/state/kage/actions.log` | Hora, actor, acción, objetivo y lo necesario para deshacerla. Nunca tokens ni valores de variables. |
| Botones pendientes, avisos pospuestos | `~/.local/state/kage/pending.json`, `snooze.json` | Qué hace cada botón y los avisos silenciados con Mañana. Estado local del guardián. |
| Puertas del firewall | `~/.local/state/kage/firewall/door-<id>.json` | Las reglas exactas que kage añadió, para poder quitarlas. |
| Copias de seguridad | Junto al compose, `compose.yml.kage-<fecha>.bak` | Las crea `kagectl fix`. |
| Unidad de servicio | `/etc/systemd/system/kage-guard.service` | Solo si ejecutas `sudo kagectl guard on`. |

`kagectl guard off` mantiene tu configuración, el emparejado y el registro de acciones. kagectl nunca lee el entorno de un contenedor en marcha ni guarda o imprime el valor de una variable.

## Esta web de documentación

- Es un sitio estático. **No tiene analítica**, ni seguimiento, ni **cookies**.
- Lo único que guarda en tu navegador es la elección de tema, en `localStorage` con la clave `starlight-theme`. Mira [Cookies y almacenamiento](/es/docs/legal/cookies/).
- El idioma va en la URL (`/docs/...` para inglés, `/es/docs/...` para español); no se guarda.
- La búsqueda se ejecuta en local en tu navegador (Pagefind), con un índice servido por el mismo sitio.
- **Alojamiento (Cloudflare Pages):** esta web estática se aloja en **Cloudflare Pages** (Cloudflare, Inc.). Cloudflare trata metadatos técnicos habituales de conexión (dirección IP, ruta pedida, agente de usuario y datos TLS) para servir las páginas, mitigar ataques DDoS/rastreadores y aplicar cabeceras de seguridad según su propia política de privacidad. Además, una Cloudflare Pages Function rechaza rastreadores de IA conocidos y scripts de copiado sin guardar registros personales.

## Alcance

Esta página cubre kagectl y esta web de documentación. Los proyectos relacionados Compose City y pulse, como servicios, tendrán sus propias políticas; aquí solo se describe la llamada de kagectl a pulse.
