# kage · threat model (STRIDE corto)

Escrito por Fable el 2026-11-15, sobre el diseño de `ARCHITECTURE.md`. No hay código todavía: cada mitigación es un requisito, y la columna "Se comprueba con" dice qué test o revisión la demuestra. Revisarlo al cerrar cada hito.

## Qué se protege
1. **El host.** Kage corre con acceso al socket de Docker, y **el grupo docker equivale a root**. Además puede cambiar iptables.
2. **El token del bot de Telegram y la clave HMAC.** Quien tenga el token lee y escribe en el chat del bot.
3. **Los archivos compose del usuario.** Kage los lee y, con `fix`, los escribe.
4. **La confianza en el aviso.** Un guardián que calla o miente es peor que no tener ninguno.

## Fronteras de confianza
- Telegram (servidores y red) ↔ guardián: todo lo que llega por `getUpdates` es entrada no fiable.
- Contenedores e imágenes ↔ kage: nombres, labels, rutas de compose y puertos los controla quien lanza el contenedor.
- Archivos compose ↔ parser: YAML arbitrario.
- Usuario local sin privilegios ↔ archivos de estado y configuración de kage.

Fuera de alcance: un atacante que ya es root o ya está en el grupo docker (ya tiene todo); el compromiso de la cuenta de Telegram del usuario (se limita el daño, no se evita); la seguridad de las propias imágenes.

## Amenazas y mitigaciones

### S — Suplantación
| Id | Amenaza | Mitigación | Se comprueba con |
|---|---|---|---|
| T-S1 | Otra persona encuentra el bot y le envía órdenes | Solo se atiende al `chat_id` emparejado; lo demás se descarta sin responder. No hay órdenes de texto: solo botones | `guard`: `TestAButtonFromAnotherChatIsRefused` |
| T-S2 | **Botón reenviado** o copiado a otro chat | El MAC cubre el `chat_id` y la acción guardada también lo lleva; una pulsación desde otro chat no ejecuta nada, no recibe respuesta y **no gasta** el botón real | `actions`: `TestTokenIsBoundToThePairedChat`; `guard`: `TestAButtonFromAnotherChatIsRefused` |
| T-S3 | Emparejamiento secuestrado: otro escribe al bot durante `kagectl pair telegram` | Código de 6 cifras (crypto/rand) mostrado solo en la terminal; solo chats privados; ventana de 5 min | `guard`: `TestPairAcceptsOnlyTheRightCodeInAPrivateChat`, `TestPairTimesOut` |

### T — Manipulación
| Id | Amenaza | Mitigación | Se comprueba con |
|---|---|---|---|
| T-T1 | `callback_data` falsificado para ejecutar otra acción u otro contenedor | El token solo lleva tipo y nonce; el objetivo vive en el servidor, ligado al nonce. HMAC-SHA256 con clave local, comparación en tiempo constante | Tests: firma alterada, tipo cambiado |
| T-T2 | **Repetición** (replay) de una pulsación válida | Nonce de un solo uso: se marca usado al verificar y se guarda hasta que caduca, para responder «ya usado»; caducidad de 10 min; el mensaje se edita y pierde los botones | `actions`: `TestTokenIsSingleUse`, `TestTokenExpiresAfterTenMinutes`; `guard`: `TestAReplayedButtonDoesNothing` |
| T-T3 | **Reglas de iptables corruptas** o a medias: el host se queda sin red o con todo abierto | Solo se toca `DOCKER-USER`; las reglas exactas de cada puerta se guardan antes en disco (`door-<id>.json`); verificación después; si falla un paso o el proceso murió a mitad, se borran solo las reglas propias que llegaron a insertarse (`Recover` al arrancar). Reglas propias etiquetadas `kage:<id>`; nunca se borra una regla ajena | Tests con `Runner` falso que falla en cada paso; prueba manual documentada |
| T-T4 | Label de compose malicioso: `working_dir` o `config_files` apuntan a `/etc/...` y `fix` escribe ahí | `fix` exige que el archivo sea un compose válido que contenga ese servicio, que sea un archivo regular (sin seguir symlinks) y propiedad del usuario que ejecuta; doble confirmación mostrando la **ruta completa** y el diff; backup siempre | Tests del parcheador con rutas trampa y symlinks |
| T-T5 | YAML hostil: bombas de alias, archivos enormes | Límite de tamaño (1 MiB) y de profundidad y alias antes de procesar | Tests con fixtures hostiles |
| T-T6 | Otro usuario local edita `config.toml`, la allowlist o el log | Directorios 0700 y archivos 0600 en rutas XDG del usuario; `doctor` avisa si los permisos son más abiertos | Test de permisos al crear; `doctor` |

### R — Repudio
| Id | Amenaza | Mitigación | Se comprueba con |
|---|---|---|---|
| T-R1 | No se sabe quién cerró o apagó algo | `actions.log` (JSONL, solo se añade) con hora, actor (`cli` o `telegram:<chat_id>`), acción, objetivo y datos para deshacer | Test: toda acción del ejecutor deja una línea |
| T-R2 | El log contiene secretos y nadie quiere compartirlo | El log nunca lleva tokens ni valores de variables; solo identificadores | Test que busca el token y valores de ejemplo en el log |

### I — Revelación de información
| Id | Amenaza | Mitigación | Se comprueba con |
|---|---|---|---|
| T-I1 | **Fuga del token del bot** por logs o errores: la API de Telegram lleva el token **en la ruta de la URL**, y los errores de `net/http` incluyen la URL | El cliente envuelve todos los errores y elimina la URL; el tipo que guarda el token no implementa `String` útil ni se serializa; nunca se pasa como argumento de línea de comandos | Test que provoca cada error del cliente y afirma que el token no aparece |
| T-I2 | El token acaba en el repo, en tests o en `HANDOFF.md` | Solo entra por el prompt oculto de `kagectl pair telegram` o por `KAGE_TELEGRAM_TOKEN`; archivo `~/.config/kage/secrets` 0600; tests con `httptest` y un token falso evidente; gitleaks en pre-commit | gitleaks; revisión de `security-auditor` |
| T-I3 | Los avisos o `--json` filtran secretos de los contenedores | Kage no lee las variables de entorno de contenedores en marcha; del compose solo guarda el nombre de la variable, nunca el valor (`model.EnvVar`) | Test: informe JSON de un compose con secretos no contiene los valores |
| T-I4 | El aviso de Telegram revela la topología del host a terceros | El aviso lleva host, servicio y puerto: es su función. Se documenta que el chat debe ser privado y que Telegram no es cifrado de extremo a extremo para bots | README y `docs/manual-test-telegram.md` |

### D — Denegación de servicio
| Id | Amenaza | Mitigación | Se comprueba con |
|---|---|---|---|
| T-D1 | Tormenta de arranques de contenedores → cientos de avisos | Un aviso por (regla, servicio, puerto) hasta que se resuelva; agrupación en ventana corta; límite de mensajes por minuto | Test del guardián con ráfaga de eventos |
| T-D2 | Telegram caído o sin red: el guardián se cuelga o pierde avisos | Timeouts en todas las llamadas; reintento con espera creciente; cola acotada en memoria; el estado se ve en `kagectl guard status` | Tests con servidor que no responde |
| T-D3 | Se pierde el stream de eventos de Docker y Kage calla sin saberlo | Reconexión + `scan` completo al reconectar; `guard status` muestra la hora del último evento | Test: el canal se cierra y se reabre |
| T-D4 | "Apagar" pulsado por error sobre un servicio crítico | Queda en el log y el mensaje se edita diciendo qué se hizo. En v0.2 se deshace a mano (`docker start`); `kagectl undo` llega en v0.3 | Test del log de `stop` |

### E — Elevación de privilegios
| Id | Amenaza | Mitigación | Se comprueba con |
|---|---|---|---|
| T-E1 | **Escalada por el socket de Docker**: si alguien controla el guardián, controla el host | Menú cerrado de acciones (`ActionKind`); ningún texto de Telegram llega jamás a un comando; `Runner` sin shell y con argumentos fijos; la superficie de `Docker` que usa kage se limita a listar, inspeccionar, eventos, parar y `compose up` de un servicio conocido | Test de arquitectura (solo `actions` llama a operaciones que cambian); revisión de `security-auditor` |
| T-E2 | **Abuso del token del bot** robado: el atacante envía pulsaciones | Sin la clave HMAC local no puede fabricar tokens válidos; con el token solo podría pulsar botones vigentes de avisos reales desde el chat emparejado, que no controla. Aun así: rotación documentada (`kagectl pair telegram` de nuevo invalida la clave y los pendientes) | Test: tras re-emparejar, los tokens antiguos fallan |
| T-E3 | Inyección por nombres de contenedor, servicio o imagen (en comandos o en el formato del mensaje) | Los nombres nunca se interpolan en un shell; en mensajes se escapan según el modo de formato de Telegram; ids de contenedor validados como hexadecimales | Tests con nombres hostiles |
| T-E4 | El servicio systemd tiene más permisos de los que necesita | Unidad con `NoNewPrivileges`, `ProtectSystem=strict`, `CapabilityBoundingSet=CAP_NET_ADMIN`, acceso al socket solo por el grupo docker, rutas de escritura explícitas. Se documenta sin rodeos que el grupo docker equivale a root | `systemd-analyze security` sobre la unidad (por verificar en F4) |
| T-E5 | `install.sh` descarga un binario manipulado | Verifica SHA-256 contra el archivo de checksums de la release e instala en `~/.local/bin` sin `sudo`. No se publica en este plan | shellcheck + test del script con checksum malo |

## Riesgos aceptados en v1
- Quien ya puede lanzar contenedores en el host ya es root en la práctica; kage no defiende de él, solo evita darle un camino nuevo (T-T4).
- La clave HMAC y el token viven en disco con permisos 0600, sin keyring. Un proceso del mismo usuario puede leerlos.
- Sin Docker en el entorno de desarrollo actual, la integración real solo la puede probar kagebit a mano.

## Cosas que este documento no ha verificado
- **`CAP_NET_ADMIN`, verificado a medias (2026-11-15).** Fuente: capabilities(7) en man7.org, que incluye en `CAP_NET_ADMIN` la "administration of IP firewall, masquerading, and accounting". Es la capacidad correcta. Lo que **no** se pudo probar (no hay iptables ni Docker en el entorno) es que al binario `iptables` le baste sin ser root: puede necesitar además `CAP_NET_RAW` y escribir el archivo de bloqueo de xtables. Prueba obligatoria antes de cerrar v0.3: ejecutar la regla real con `capsh` limitado a esa capacidad; si falla, ampliar `CapabilityBoundingSet` lo mínimo y documentarlo.
- **`DOCKER-USER`, verificado en la documentación de Docker** (docs.docker.com/engine/network/firewall-iptables/): es el sitio para reglas propias, se evalúa antes que las cadenas de Docker, y como el paquete ya pasó por DNAT hay que casar el puerto original con conntrack (`--ctorigdstport`, `--ctorigdst`). La regla de cierre de kage debe usar eso, e insertar antes un ACCEPT para conexiones establecidas. Docker avisa de que conntrack puede costar rendimiento.
- Sin verificar: el comportamiento con el backend nftables de Docker (la documentación lo marca como experimental).
- Los límites y modos de formato de la API de bots de Telegram, salvo el máximo de 64 bytes de `callback_data` (dato conocido, a confirmar en su documentación al implementar).

## Estado en v0.2.0 (2026-11-16)

Implementado: guardián (`kagectl guard run`), Telegram con botones, allowlist, log. No implementado aún: cierre por `DOCKER-USER` (T-T3) y `fix` (T-T4), que son de v0.3.

### Vectores nuevos de v0.2, con su prueba
| Vector | Qué podría pasar | Mitigación en el código | Test |
|---|---|---|---|
| **Token del bot** en errores | La API lleva el token en la URL y `net/http` la pone en sus errores | `notify/telegram` desenvuelve `*url.Error`, quita el token de cualquier texto y no copia el cuerpo de respuestas raras | `TestErrorsNeverContainTheToken` (rechazo, red caída, respuesta no JSON) |
| **Token del bot** en disco o en pantalla | Acaba en `config.toml`, el log, la salida o el repo | Solo prompt oculto (`x/term`) o `KAGE_TELEGRAM_TOKEN`; archivo `secrets` 0600 en un directorio 0700; un archivo `secrets` legible por otros se **rechaza**; `guard status` dice «paired» sin mostrar token ni chat | `TestPairTelegramStoresTheTokenOnlyInTheSecretsFile` (recorre HOME buscando el token), `TestSecretsRefuseALooseFile`, `TestPairRejectsABadTokenWithoutEchoingIt`; gitleaks |
| **Botón reenviado** | Otro chat pulsa un botón vigente | Ver T-S2 | Ver T-S2 |
| **Replay** | La misma pulsación llega dos veces (reintento de Telegram, copia del mensaje) | Ver T-T2 | Ver T-T2 |
| Botón falsificado | Alguien con el token del bot fabrica `callback_data` | Sin la clave HMAC local (32 bytes, `secrets`) no hay MAC válido; el objetivo vive en `pending.json` (0600), no en el botón | `TestTamperedTokensAreRejected`, `TestAnotherKeyCannotForgeTokens` |
| Clave HMAC robada o vieja | Botones de un emparejado anterior siguen valiendo | `kagectl pair telegram` genera clave nueva cada vez: los pendientes dejan de verificar | `TestAnotherKeyCannotForgeTokens` |
| Allowlist suplantada (deuda de v0.1) | Otro proyecto o contenedor con el mismo nombre de servicio hereda el permiso | La entrada exige la ruta absoluta del compose; un contenedor de `docker run` nunca queda cubierto; las entradas de v0.1 se rechazan con un mensaje que dice cómo arreglarlas | `scan`: `TestAllowEntryCoversOnlyItsOwnComposeFile`, `TestLiveAllowNeedsTheSameComposeFile`; `config`: `TestAllowEntriesMustNameAnAbsoluteComposeFile` |
| Inyección en la unidad systemd | Un usuario o ruta con saltos de línea añade directivas (`ExecStartPre=`) | `service.Unit` rechaza saltos de línea, espacios, comillas, `%`, `$`, `;` y rutas relativas | `TestUnitRefusesValuesThatCouldInjectDirectives` |
| Inundación de avisos | Una ráfaga de arranques llena el móvil | Un aviso por contenedor, regla y puerto por arranque; máximo 20 por minuto; lo que se salta se reintenta en el siguiente arranque o reconexión | `TestABurstOfStartsIsRateLimited`, duplicados en `TestAStartWithAnOpenDoorSendsOneAlertWithButtons` |

### Hallazgos de la auditoría de seguridad de v0.2, ya corregidos
| Hallazgo | Corrección | Test |
|---|---|---|
| `guard on` hacía `mkdir` y `chown` como root en rutas del HOME: con `~/.config` como symlink a `/etc`, el usuario se quedaba `/etc` | Las carpetas se crean **como el usuario** (`runuser -u <user> -- mkdir -p -m 700`); root no hace `chown` de nada | `TestOnInstallsEnablesAndStarts` (sin `chown`) |
| El servicio ejecutaba un binario que el usuario podía reescribir (`~/go/bin/kagectl`) con el grupo docker | `guard on` exige que el binario y todas sus carpetas sean de root y no escribibles por grupo u otros; si no, dice cómo instalarlo con `install -o root` | `TestOnRefusesABinaryTheUserCanRewrite` |
| La allowlist se podía suplantar con etiquetas `com.docker.compose.*` traídas por la imagen | Si la imagen trae etiquetas de compose, el contenedor se trata como `docker run`; además el compose debe existir, leerse y definir ese servicio con ese puerto | `TestComposeLabelsThatComeFromTheImageAreNotTrusted`, `TestLiveAllowNeedsTheFileToDefineThatServiceAndPort` |
| Un nombre o una ruta enormes en etiquetas hacían que ningún aviso se pudiera enviar | Cada campo de etiquetas se recorta a 200 caracteres en el mensaje | revisión de código (`clip`) |
| Un carácter de control en la ruta dejaba `config.toml` inválido al pulsar «Es intencionado» | `validAllow` rechaza caracteres de control y UTF-8 inválido | `TestAllowEntriesWithControlCharactersAreRefused` |
| El puerto de una entrada casaba también con el puerto del contenedor | Solo el puerto del host | `TestAnAllowEntryPortIsTheHostPort` |
| `secrets` se comprobaba con `Stat` y luego se leía (TOCTOU), sin mirar el dueño | Se abre, se comprueba el descriptor abierto (permisos, archivo regular, dueño) y se lee como mucho 64 KiB | `TestSecretsRefuseALooseFile` |
| Emparejado sin límite de códigos erróneos | Se para tras 5 intentos | `TestPairStopsAfterTooManyWrongCodes` |
| Unidad: faltaban filtros | `SystemCallFilter=@system-service`, `ProtectProc=invisible`, `ProcSubset=pid`; tabuladores y retornos de carro rechazados en los valores | `TestUnitIsHardenedAndRunsAsTheUser`, `TestUnitRefusesTabsAndCarriageReturns` |

### Riesgos aceptados en v0.2
- El acceso al socket de Docker se da por el grupo `docker`, que **equivale a root**. La unidad limita al proceso (`NoNewPrivileges`, `ProtectSystem=strict`, `CapabilityBoundingSet=CAP_NET_ADMIN`, sin capacidades ambientales), no lo que el socket permite.
- `CAP_NET_ADMIN` queda en el conjunto límite pero no se concede (`AmbientCapabilities=` vacío): v0.2 no toca iptables. La auditoría señala que vaciarlo sería el mínimo privilegio; se mantiene porque la spec lo pide para v0.3, donde se activará y se probará.
- Un proceso del mismo usuario puede leer `secrets` y, según `ptrace_scope`, inspeccionar el guardián. Es el modelo de amenazas del usuario, no de kage.
- Los mensajes van en texto plano (sin `parse_mode`), así que nombres de servicio o imagen no pueden inyectar formato. Telegram no cifra de extremo a extremo los chats con bots: el aviso revela host, servicio y puerto a Telegram.
- Sin verificar contra Docker ni Telegram reales: lo cubre `docs/manual-test-telegram.md`, que hace kagebit.

## Estado en v0.3 (sin etiquetar, 2026-11-16)

| Amenaza | Mitigación en el código | Test |
|---|---|---|
| T-T3 reglas de iptables corruptas o a medias | Solo reglas propias con `kage:<id>` en `DOCKER-USER`; reglas de la puerta y marca en disco antes de tocar nada; verificación del número de reglas; si falla un paso, se borran solo las reglas propias insertadas; `Recover()` al arrancar el guardián restaura lo que un cierre dejó a medias; nunca se borra una regla sin la etiqueta | `firewall`: `TestAFailureMidwayRestoresTheBackup`, `TestAPendingChangeFromACrashIsRolledBackOnStart`, `TestOpenDoorRemovesOnlyThatDoorsRules` |
| Inyección en la línea de iptables o de compose | `Runner` sin shell; id hexadecimal, puerto > 0, protocolo tcp/udp, redes parseadas con `netip` (y `/0` rechazado); nombre de servicio con la gramática de compose y `--` antes de él en `docker compose up` | `TestCloseDoorValidatesItsInput`, `TestAllowNets` |
| T-T4 `fix` escribe donde no debe | Solo archivos regulares (sin symlinks) de hasta 1 MiB; el compose de un contenedor solo cuenta si la imagen no trae etiquetas de compose y el archivo define ese servicio y puerto (v0.2); edición línea a línea; copia junto al archivo; desde Telegram, **doble confirmación** con el diff a la vista | `actions`: `TestFixRefusesSymlinksAndDoesNothingWithoutChanges`; `guard`: `TestFixAsksTwiceAndOnlyTheSecondPressWrites` |
| `undo` pisa cambios del usuario | Solo restaura si el archivo sigue siendo exactamente el que escribió el arreglo (sha256 en el log) | `TestUndoRefusesWhenTheFileChangedSinceTheFix` |
| Cierre que deja fuera al propio usuario | El tráfico local no pasa por `DOCKER-USER`; `[network] allow` deja pasar LAN y Tailscale; `kagectl undo` reabre | Prueba manual de kagebit |

### Riesgos aceptados y pendientes de v0.3
- **`CAP_NET_ADMIN` ambiental:** el servicio ya puede cambiar el firewall. El binario solo puede ser de root (v0.2) y las órdenes están en un menú cerrado, pero es más poder que en v0.2.
- **Sin verificar en un sistema real:** que `iptables` funcione con solo `CAP_NET_ADMIN` (prueba `capsh`), el orden real de `iptables -S`, el backend nftables de Docker e IPv6 (`ip6tables` no se toca). Se prueba en una máquina desechable, nunca en el equipo de kagebit.

### Revisión y auditoría de v0.3 (2026-11-16), aplicadas
| Hallazgo | Corrección |
|---|---|
| `iptables -S` entrecomilla `kage:<id>`, así que releer la salida nunca casaba | kage ya no lee la salida: guarda en disco la spec exacta de cada regla y usa `-C` para verificar y `-D` con esa spec para borrar |
| El rollback restauraba la tabla entera (`iptables-restore`) y podía deshacer cambios de Docker o, tras un reinicio, reponer DNAT viejos | Nunca se restaura ni se vacía la tabla: el rollback y `Recover` borran solo las reglas propias que llegaron a insertarse |
| Bajo la unidad no funcionaban iptables-nft (sin `AF_NETLINK`) ni el arreglo (home en solo lectura) | `AF_NETLINK` permitido; «Arreglar de raíz» solo se ofrece cuando el guardián corre en una terminal (`KAGE_SERVICE` lo marca la unidad); en el servicio se usa `kagectl fix` |
| `compose up` sin proyecto ni overrides podía crear otro proyecto con volúmenes vacíos | Se pasan `-p`, `--project-directory` y todos los `-f` de las etiquetas |
| El parcheador escribía YAML roto en casos raros (columnas en runas, mappings flow, tags, plegados) | Columnas convertidas a bytes; flow, tags y escalares de bloque se dejan al usuario; el resultado se vuelve a parsear y se comprueba que no queda ningún puerto pedido abierto; CRLF respetado; `0.0.0.0:` explícito se reescribe |
| La regla también cortaba la salida de los contenedores hacia ese puerto | `--ctstate DNAT` en todas las reglas |
| IPv6 seguía abierto con un mensaje engañoso | El mensaje dice «cerrada en IPv4 (IPv6 no se toca)» |
| `sudo kagectl undo` leía el log de root | Usa el de `SUDO_USER` |
| Carpeta padre cambiada por un symlink entre la lectura y la escritura | Copia y reemplazo dentro de un `os.Root` de la carpeta |
| `canFirewall` por variable de entorno | Lee `CapEff` de `/proc/self/status` (bit 12, `CAP_NET_ADMIN`) |
| Sin `-w`, iptables fallaba si Docker tenía el lock | Todas las llamadas con `-w` |
| El id del log se generaba después de escribir | Se genera antes: un arreglo que no se puede registrar no se hace |

Pendiente y aceptado: iptables-legacy necesitaría `CAP_NET_RAW` (Debian 13 usa iptables-nft por defecto); IPv6; anchors (`ports: *p`) no se reescriben. Todo se confirma en la prueba de la máquina desechable.

## v0.5.0: `kagectl exposure` (probado con mocks, sin probar en vivo)
| Amenaza | Mitigación | Prueba |
|---|---|---|
| Fuga de datos hacia pulse | Solo sale la lista de puertos (y la IP pública, que pulse ve de todos modos); los nombres de servicios se quedan en local. Antes de sondear se enseña la IP, los puertos y el aviso de VPN/Tailscale, también con `--yes` | `TestExposureShowsWhatLeavesAndWhichIPBeforeAsking`, `TestExposureWithYesStillShowsTheIPAndTheWarning` |
| Endpoint falso o degradado | https obligatorio (http solo a loopback), sin credenciales, ruta ni query en la URL; nunca se siguen redirecciones; sin endpoint por defecto | `TestNewClientAcceptsOnlyHTTPSOrLoopback`, `TestRedirectsAreNotFollowed` |
| Respuesta hostil (inyección en el terminal, inundación) | 64 KiB máximo, decodificación estricta según el contrato, región y código con forma fija, mensajes sin caracteres de control ni de formato y con 200 bytes máximo, `Retry-After` limitado | `TestProbeRejectsWhatPulseNeverSends`, `TestServerTextIsSanitised` |
| **Riesgo aceptado:** un endpoint hostil puede mentir dentro del contrato («todo cerrado») | El resultado es orientativo y lo dice el README; el ancla de confianza es `config.toml` | — |
