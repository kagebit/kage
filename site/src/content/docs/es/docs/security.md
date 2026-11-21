---
title: Seguridad
description: Las amenazas que kage contempla y cómo las mitiga, mínimo privilegio, manejo de secretos y cómo avisar de una vulnerabilidad.
---

Esta página resume `THREAT_MODEL.md` y `SECURITY.md` del repositorio. El modelo de amenazas es una lista al estilo STRIDE: cada amenaza tiene una mitigación y un test o una revisión que la comprueba.

## Qué se protege

1. **El host.** kagectl puede llegar al socket de Docker (el grupo `docker` equivale a root) y, con el guardián, puede cambiar `DOCKER-USER`.
2. **El token del bot de Telegram y la clave que firma los botones.**
3. **Tus compose.** kagectl los lee y, con `fix`, los escribe.
4. **La confianza en el aviso.** Un guardián que calla o miente es peor que ninguno.

Fuera de alcance: un atacante que ya es root o ya está en el grupo `docker`, una cuenta de Telegram comprometida (se limita el daño, no se evita) y la seguridad de las propias imágenes.

## Amenazas y mitigaciones

| Amenaza | Mitigación |
|---|---|
| Alguien encuentra el bot y le envía órdenes | Solo se atiende al chat emparejado; no hay órdenes de texto, solo botones. |
| Un botón reenviado a otro chat | La firma cubre el chat; una pulsación desde otro sitio no hace nada. |
| Emparejado secuestrado | Código aleatorio de seis cifras mostrado solo en tu terminal, solo chats privados, 5 minutos para responder, se detiene tras cinco códigos erróneos. |
| Botones falsificados o repetidos | HMAC-SHA256 con clave local, comprobación en tiempo constante, nonce de un solo uso, caducidad de 10 minutos. El objetivo de la acción vive en tu máquina, no en el botón. |
| Reglas de firewall corruptas o a medias | Solo `DOCKER-USER`, solo reglas con `kage:<id>`, especificaciones exactas guardadas en disco, reglas propias retiradas ante un fallo o tras una caída. |
| `fix` escribiendo donde no debe | Solo archivos regulares (sin symlinks) de hasta 1 MiB y tuyos; el compose debe definir ese servicio y puerto; el resultado se vuelve a analizar; siempre hay copia; desde Telegram, dos confirmaciones con el diff. |
| YAML hostil | Límites de tamaño, profundidad y alias antes de procesar. |
| Otro usuario local edita la configuración o el registro | Directorios 0700, archivos 0600; un archivo `secrets` abierto se rechaza. |
| El token del bot se filtra en logs o errores | La API de Telegram pone el token en la ruta de la URL, así que el cliente lo quita de todos los errores; nunca es un argumento de línea de comandos; los tests provocan cada error y lo comprueban. |
| Avisos o `--json` que filtran secretos de contenedores | kagectl no lee el entorno de los contenedores en marcha y del compose solo guarda nombres de variable, nunca valores. |
| Tormenta de avisos | Un aviso por contenedor, regla y puerto; como mucho 20 por minuto. |
| Telegram caído | Tiempos límite, reintento con espera creciente, reconexión con escaneo completo; `guard status` muestra el estado. |
| Escalada por el socket de Docker | Menú cerrado de acciones; ningún texto de Telegram llega a un comando; sin shell; los nombres se validan y nunca se interpolan. |
| Inyección en la unidad systemd | La unidad rechaza usuarios y rutas inseguros. |
| Descarga del instalador manipulada | Comprobación SHA-256, con el límite descrito en [Instalación](/es/docs/install/): la firma está pendiente. |

## Mínimo privilegio

- El guardián corre **como tu usuario**, con el grupo `docker`, nunca como root.
- La unidad usa `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome=read-only`, `PrivateTmp`, un filtro de llamadas al sistema y un conjunto límite de solo `CAP_NET_ADMIN`, con escritura únicamente en sus directorios de configuración y estado y en el bloqueo de xtables.
- `guard on` rechaza un binario (o una carpeta por encima) que otros puedan modificar; sus directorios se crean como tú, nunca como root.
- Solo el código de `internal/actions` cambia el sistema; solo `internal/dockerx` habla con Docker; solo el cliente de Telegram habla con Telegram.

## Manejo de secretos

- El token del bot se teclea solo en un prompt oculto (o se lee de `KAGE_TELEGRAM_TOKEN`). Vive en `~/.config/kage/secrets` (permisos 600), nunca en `config.toml`, logs, errores ni `--json`.
- El registro de acciones guarda identificadores, nunca tokens ni valores de variables.
- Los errores de análisis no citan tu compose.

## Lo que kage nunca hace

- Leer el entorno de un contenedor en marcha, o imprimir el valor de una variable.
- Abrir un puerto o escuchar conexiones: el acceso a Telegram es solo saliente.
- Ejecutar texto recibido de Telegram.
- Enviar telemetría. Mira [Privacidad](/es/docs/legal/privacy/).
- Cambiar nada con `scan`: solo lee.

## Riesgos aceptados

- Quien ya puede lanzar contenedores en el host es en la práctica root; kage no se defiende de él.
- La clave de firma y el token están en disco con permisos 0600 y sin llavero: un proceso del mismo usuario puede leerlos.
- Telegram no cifra de extremo a extremo los chats con bots: un aviso le cuenta a Telegram tu equipo, servicio y puerto.
- Con `kagectl exposure`, un endpoint hostil podría mentir («todo cerrado»). La respuesta es orientativa; el ancla de confianza es tu `config.toml`.
- Cerrar puerta no toca IPv6.

## Avisar de una vulnerabilidad

Usa el aviso privado de vulnerabilidades de GitHub (private vulnerability reporting) en el repositorio de kage. Estará disponible cuando el repositorio sea público; hasta entonces kage no tiene un gestor de incidencias público.

Lo que más importa:

- cualquier forma de hacer que kagectl imprima o guarde el valor de un secreto;
- cualquier forma de hacer que kagectl cambie el sistema sin una confirmación o un botón firmado;
- resultados de «todo en orden» erróneos: un puerto expuesto que no se informa;
- cualquier cosa que haga que `kagectl exposure` envíe más que la lista de puertos, o imprima texto del servidor sin sanear.
