# kage · arquitectura (v1)

Escrita por Fable el 2026-11-15. **Solo diseño: no hay código implementado.** Spec: `../../specs/kage.md`. Contrato de tipos: `INTERFACES.md`. Reglas: `rules.yaml`. Riesgos: `THREAT_MODEL.md`.

Al crear el repo `~/src/kage`: copiar `rules.yaml` a `rules/rules.yaml`, `THREAT_MODEL.md` a la raíz y este archivo a `docs/architecture.md`. A partir de ahí manda la copia del repo.

## Idea en una frase
Un compose y un contenedor en marcha se convierten en el mismo tipo (`model.Service`); las reglas solo conocen ese tipo; todo lo que toca el sistema pasa por un único paquete (`actions`) con un menú cerrado y registro para deshacer.

## Paquetes
```
cmd/kagectl/                 cobra: un archivo por comando. Solo cablea dependencias y elige Renderer.
internal/model/           tipos compartidos (Service, Port, Finding, Report). Cero dependencias.
internal/rules/           carga y valida rules.yaml (embebido con go:embed), 10 checks, puntuación.
internal/scan/            parser de compose -> []Service; orquesta dockerx + rules + firewall -> Report.
internal/dockerx/         ÚNICO importador del SDK de Docker. Inspect/list -> Service, eventos, stop.
internal/firewall/        detecta UFW/nftables/iptables (solo lectura en v0.1); DOCKER-USER en v0.3.
internal/guard/           bucle: eventos -> reglas -> aviso -> pulsación -> acción. Sin estado propio.
internal/notify/          interfaz Notifier + Prober.
internal/notify/telegram/ cliente HTTP mínimo propio (4 métodos). ÚNICO que habla con Telegram.
internal/actions/         ÚNICO que cambia el sistema: tokens HMAC, ejecutor, parcheador, log, undo.
internal/config/          config.toml (XDG), secretos 0600, allowlist.
internal/ui/              Lip Gloss / Bubble Tea / Huh, --json, --no-color, voz de Kage EN/ES.
rules/rules.yaml          fuente de verdad compartida con compose-city.
testdata/compose/         YAML de ejemplo + casos esperados compartidos con compose-city.
packaging/{systemd,homebrew,aur}/ · scripts/install.sh · docs/
```

`internal/model` no está en la lista de la spec: se añade para que `dockerx`, `scan` y `rules` compartan tipos sin importarse entre sí (ADR 1).

### Quién puede importar a quién
```
cmd/kagectl -> ui, scan, guard, actions, config, (todas las implementaciones para cablear)
guard    -> model, rules, notify, actions, config        (solo interfaces)
scan     -> model, rules, dockerx (interfaz), firewall (interfaz), config
actions  -> model, dockerx (interfaz), firewall (interfaz), config
rules    -> model
dockerx, firewall, notify/telegram, config, ui -> model
model    -> nada
```
Prohibido: que `rules` o `model` importen algo con E/S; que `ui` se importe fuera de `cmd/kagectl`; que algo distinto de `actions` llame a `Docker.Stop`, `Firewall.CloseDoor` o escriba un compose. Un test de arquitectura (`go list -deps` sobre cada paquete) lo comprueba en CI local.

## Flujos
**`kagectl scan`**: `dockerx.ListServices` → por cada contenedor con labels de compose, leer su archivo y `ComposeParser.Parse` → unir (el contenedor manda en puertos; el compose aporta lo que no se ve en runtime: variables y línea) → `rules.Evaluate` → marcar allowlist → `rules.Score` → `firewall.Status(publicados)` → `Renderer`.

**`kagectl scan --file`**: `ComposeParser.Parse` → `Evaluate` → `Score` → `Renderer`. Sin Docker, sin firewall, sin red. Es el camino que comparte casos con compose-city.

**Guardián (v0.2)**: `Docker.Events` (stream, sin polling) → al `start`, esperar 2 s y `Inspect` → `Evaluate` → descartar lo ya permitido, pospuesto o avisado → `Tokens.Issue` por botón → `Notifier.Send`. En paralelo: `Notifier.Presses` → `Tokens.Verify` (firma, caducidad, nonce, chat) → `Executor.Do` → `ActionLog.Append` → `Notifier.Update` con el resultado. Reconexión del stream con espera creciente y un `scan` completo al reconectar para no perder arranques.

**Arreglar de raíz (v0.3)**: `ComposePatcher.BindLoopback` produce diff → se enseña → segunda confirmación (botón nuevo con token nuevo) → backup junto al archivo → escribir → `Docker.ComposeUp` → si falla, restaurar el backup.

## Decisiones (ADR cortos; copiarlos a `docs/adr/` del repo)
1. **`internal/model` añadido** a la estructura de la spec. Motivo: tipos sin ciclos. Alternativa: tipos dentro de `rules`, que obligaría a `dockerx` a importar `rules`.
2. **Regla = `check` en código + datos en YAML.** Motivo: dos implementaciones (Go y JS) de un lenguaje de reglas declarativo completo serían más código y más divergencia que diez funciones pequeñas con casos compartidos. Alternativa descartada: DSL declarativo.
3. **Paridad con compose-city por casos, no por código.** `testdata/cases/*.json` (entrada YAML → hallazgos y nota esperados) se ejecuta en Go (go test) y en JS (Vitest). `scripts/sync-rules.mjs` de compose-city copia `rules.yaml` y esos casos.
4. **Parser de compose propio y pequeño** sobre el subconjunto que usan las reglas (ports corto y largo con rangos, volumes, environment en lista y mapa, privileged, network_mode, mem_limit y deploy.resources, healthcheck, restart, image). Sin interpolación ni lectura de `.env`: `${VAR}` se trata como referencia. Motivo: la misma gramática debe existir en JS. Alternativa a evaluar por `researcher` antes de implementar: la librería oficial de compose-spec para Go (ruta y licencia sin verificar).
5. **Variables de entorno solo desde el compose.** En runtime no se lee `Config.Env` del contenedor: evita tener secretos en memoria y en informes. R6 es solo estática.
6. **Cliente de Telegram propio** (`getUpdates`, `sendMessage`, `editMessageText`, `answerCallbackQuery`) sobre `net/http`. Motivo: cuatro llamadas, tests con `httptest`, cero dependencias y control total de que el token no salga en errores. Alternativa: una librería de bots (ninguna verificada).
7. **Botones con estado en el servidor.** `callback_data` admite 64 bytes como máximo, así que el token es `v1.<kind>.<nonce>.<mac>`: nonce de 8 bytes y HMAC-SHA256 truncado a 16 bytes, ambos en base64url (unos 40 bytes). El MAC cubre kind, nonce, chat_id y caducidad; la acción pendiente (contenedor, hallazgo, caducidad) se guarda en disco por nonce y se borra al usarla. La clave HMAC se genera en `kagectl pair telegram`.
8. **Firewall: solo UFW sobre Debian/Ubuntu en v1.** En otras distros `Status` devuelve `Unsupported` con el motivo y las acciones de cierre se desactivan. Lectura de reglas con los binarios del sistema mediante `Runner` (sin shell). Sin librería de netlink.
9. **Cierre de puerta = regla propia en `DOCKER-USER`** con comentario `kage:<id>`, con las reglas exactas guardadas antes en un archivo de estado (`door-<id>.json`) y verificación posterior; si la verificación falla o el proceso muere a mitad, al arrancar se borran solo las reglas propias que llegaron a insertarse (nunca se restaura ni se vacía la tabla). Los flags exactos se verifican en F4 contra `iptables --help` y la documentación de Docker.
10. **Puntuación en `rules.yaml`**, no en código, y **fijada** (decisión de kagebit, 2026-11-15): penalizaciones 25/12/6/2, nota = 100 menos la suma con suelo en 0, grados A–F con E. Los 3 ejemplos y su resultado esperado están en `testdata/` y son la prueba de paridad con compose-city.
11. **El MVP HTML es solo referencia conceptual** (idea de R1–R10, los 3 YAML y el Modo Intruso). No se copia su código, su estructura ni su estética.

## Dependencias verificadas (`go list -m <mod>@latest`, 2026-11-15)
| Uso | Módulo | Versión | Nota |
|---|---|---|---|
| CLI | `github.com/spf13/cobra` | v1.10.2 | |
| Docker | `github.com/moby/moby/client` + `github.com/moby/moby/api` | v0.6.3 / v1.57.0 | Ruta nueva del SDK. `github.com/docker/docker` sigue existiendo (v28.5.2+incompatible). El cliente es v0.x: su API puede cambiar, por eso vive solo en `dockerx` |
| TUI | `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, `charm.land/huh/v2` | v2.1.1 / v2.1.1 / v2.0.3 | Las rutas `github.com/charmbracelet/*` son la v1 |
| YAML | `go.yaml.in/yaml/v3` | v3.0.6 | `gopkg.in/yaml.v3` no publica desde 2022. Hace falta la API de nodos para parchear conservando comentarios |
| TOML | `github.com/BurntSushi/toml` | v1.6.0 | |
| Vulnerabilidades | `golang.org/x/vuln` (govulncheck) | v1.9.0 | |
| Hooks | `github.com/evilmartians/lefthook` | v1.13.6 | |

Go: la última estable es **1.27.4** (go.dev, 2026-11-15), instalada en `~/.local/go` con SHA-256 verificado; el 1.24.4 de apt queda detrás en el PATH. `go.mod` empieza con `go 1.27`. Licencias leídas del archivo de licencia de cada módulo descargado: cobra y moby (client y api) Apache-2.0; bubbletea, lipgloss, huh, yaml, toml y lefthook MIT; x/vuln BSD de 3 cláusulas. Todas compatibles con un proyecto de código abierto; anotarlas en `LICENSES.md` del repo al añadir cada una. Sin verificar: golangci-lint, GoReleaser y la herramienta del GIF.

## Qué entra en cada hito
| Hito | Paquetes que se tocan | Queda fuera |
|---|---|---|
| **v0.1.0** | model, rules, scan, dockerx (list/inspect/ping), firewall (solo `Status`), config (leer), ui, cmd: `kagectl`, `scan`, `scan --file`, `doctor`, `version` | guard, notify, actions |
| **v0.2.0** | guard, notify/telegram, actions (tokens, log, `stop`, `allow`, `snooze`), config (secretos, allowlist), systemd, cmd: `guard`, `pair telegram`, `log` | cierre por firewall, fix |
| **v0.3.0** | actions (parcheador, `fix`, `undo`), firewall (`CloseDoor`/`OpenDoor` con rollback), cmd: `fix`, `undo` | exposure |
| **v0.4.0** | firewall sin UFW, instalación, empaquetado | — |
| **v0.5.0** | `kagectl exposure`: cliente de pulse (`internal/exposure`) con contrato compartido; probado solo con mocks | — |

## Tests (qué prueba cada cosa)
- `rules`: una tabla por check + los casos compartidos de `testdata/cases`. Cobertura objetivo ≥ 80 % (DoD).
- `scan`: tabla grande del parser de puertos (corto, largo, rangos, IPv6 entre corchetes, solo puerto de contenedor, udp).
- `actions`: HMAC (firma mala, caducado, nonce reutilizado, chat distinto), golden files del parcheador, log y undo.
- `guard`: con todas las dependencias falsas y un `Clock` controlado: arranque → aviso → pulsación → acción; duplicados; pospuestos; reconexión.
- `notify/telegram`: `httptest`; un test afirma que ningún error ni log contiene el token.
- `firewall`: salidas grabadas de `ufw status` e `iptables -S` como fixtures; `Runner` falso.
- Integración con Docker real: build tag `integration`, se salta sin daemon. **Hoy no hay Docker en WSL.**

## Plan de arranque para F2 (v0.1.0), en orden
1. `git init` + archivos base + `go mod init` (ruta del módulo **definitiva**: `github.com/kagebit/kage`; sin remoto).
2. `internal/model` (copiar de `INTERFACES.md`).
3. `internal/rules`: carga y validación de `rules.yaml` + puntuación, con tests primero.
4. `internal/scan`: parser de compose con su tabla de tests; luego los 10 checks uno a uno (un commit por regla).
5. Copiar `arch/kage/testdata/` (3 ejemplos + `cases/expected.json`) a `testdata/` y hacer que el test de casos pase.
6. `cmd/kagectl scan --file` + `ui` + `--json` + `--no-color`. Aquí ya hay algo que enseñar.
7. `dockerx` + `scan` en vivo + `firewall.Status` + `doctor`.
8. Revisión (`reviewer`, `security-auditor`), DoD y tag `v0.1.0`.

## Preguntas abiertas de esta arquitectura
- Unidad systemd: ¿servicio de sistema con `User=` y `CAP_NET_ADMIN` ambiental, o root con el endurecimiento de la spec? ver la nota de capacidades en `THREAT_MODEL.md`. Decidir antes de v0.2.
- Keyring del sistema para el token: la spec lo da como opción; v0.2 empieza solo con archivo 0600.
- R4 trata igual el 80/443 que cualquier otro puerto; se resuelve con la allowlist. Si genera ruido en los ejemplos, añadir un parámetro de puertos web.
