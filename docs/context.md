# Contexto de kage

## Qué es
CLI en Go: lee compose y contenedores en marcha, aplica R1–R10 y da una nota A–F. Módulo `github.com/kagebit/kage`.

## Estado (2026-11-19)
Rama `feat/v0.4` (sin etiquetar: v0.3 y v0.4 las etiqueta el dueño). v0.4: `scan --fail-on` + códigos de salida 0/1/2/3, `docs/json-schema.json`, firewall sin UFW (iptables-nft/legacy/nftables, reglas solo lectura con CAP_NET_ADMIN), tests `integration` con Docker real, GoReleaser + `scripts/install.sh` + `packaging/`, `scripts/gen-terminal.sh`.

Antes: `v0.2.0`. Hecho: v0.1 + `guard run|on|off|status`, `pair telegram`, `log`, botones firmados (stop, allow, snooze), allowlist atada al compose. Sin `fix`, `undo` ni cierre por firewall (v0.3). Guardián probado solo con Docker y Telegram falsos; prueba real en `docs/manual-test-telegram.md`.

## Arquitectura (ver `docs/architecture.md`)
```
cmd/kagectl       cobra; cablea dependencias (struct deps, sustituible en tests)
internal/model    tipos compartidos, sin dependencias
internal/rules    carga rules.yaml (embebido desde /rules), 10 checks, puntuación, textos EN/ES
internal/scan     parser de compose + Scanner (Files estático, Live con Docker)
internal/dockerx  único importador del SDK de Moby; toService() mapea un inspect al modelo
internal/firewall Host: detecta backend sin root; con CAP_NET_ADMIN lista DOCKER-USER/nft (solo lectura); DockerUser escribe (Cerrar puerta)
internal/config   ~/.config/kage/config.toml (lang, allowlist, [telegram] chat_id) + secrets 0600 + StateDir
internal/actions  tokens HMAC (pending.json), ejecutor stop/allow/snooze, actions.log, snooze.json
internal/notify/telegram  cliente Bot API propio (5 llamadas); el token nunca sale en errores
internal/guard    bucle eventos → aviso → botón → acción; emparejado
internal/service  unidad systemd endurecida, guard on/off
internal/ui       salida bonita (Lip Gloss v2) y JSON
```

## Comandos
`go test ./... -cover` · `gofmt -l . && go vet ./...` · `go build -o kagectl ./cmd/kagectl` · `govulncheck ./...` · `go test -tags integration ./...` · `goreleaser release --snapshot --clean`

## Decisiones locales (respecto a `_hq/arch/kage/`)
- **Firewall sin `Runner`:** `ufw status` exige root; se lee `ufw.conf` (`ENABLED=yes`), que no lo exige. El `Runner` llegará en v0.3 con las reglas de `DOCKER-USER`.
- **Sin Bubble Tea ni Huh en v0.1:** no hay nada interactivo; solo Lip Gloss. Huh entra con `kagectl pair telegram`.
- **Escaneo en vivo + compose:** las reglas que solo aplican a compose (hoy R6) se evalúan sobre el archivo del que salió cada contenedor; el resto, sobre el contenedor.
- **`model.Service.Build`** añadido para que R7 pueda saltarse servicios solo con `build:`.
- **Un bloque por regla** en la salida: el arreglo se muestra con los datos del primer aviso del grupo.
- Commits por paquete, no uno por regla como decía el plan de arranque.
- **El comando es `kagectl`** (cambio sin publicar en una versión): la marca sigue siendo Kage; módulo, rutas `~/.config/kage` y `~/.local/state/kage`, unidad `kage-guard`, variables `KAGE_*`, ids de reglas y la etiqueta `kage:<id>` no cambian.

## Deuda técnica y límites conocidos (v0.1.0)
- ~~Sin probar contra un Docker real~~: tests `integration` en v0.4 (busybox:1.37.0, etiqueta `kage.test`).
- ~~Allowlist por nombre de servicio~~: resuelto en v0.2 (entrada atada a la ruta absoluta del compose; ADR 0002).
- `DOCKER_HOST` remoto: kage no avisa de que los contenedores son remotos y los compose locales.
- `.claude/settings.json`, `lefthook.yml` y `.gitignore` se pueden endurecer (auditoría, hallazgo bajo): sin CI, gitleaks solo en pre-commit.
- Puertos atados a una dirección concreta no generan aviso (decisión, ver `_hq/DECISIONS.md`).
- Test de arquitectura (que solo `dockerx` importe Moby) sin escribir.
- GoReleaser, `install.sh`, Homebrew y PKGBUILD hechos en v0.4 con URLs/hashes PLACEHOLDER; darwin y arm64 compilados sin probar. checksums.txt sin firma (solo detecta corrupción). GIF: sin hacer.
- `THIRD_PARTY_NOTICES.md` sin generar. IPv6 en Cerrar puerta: sin tratar.
- FAQ de la web ampliada (EN/ES) en la rama `docs/faq`: borrador sin fusionar, pendiente de revisión.
- Web (fusionada en `main` local el 2026-12-22, sin push ni despliegue): protección anti-copia en la compilación de producción (ofuscación de scripts propios, robots.txt, trampa) y funciones de CloudFront en `deploy/` sin desplegar; `SITE_URL` activa canonical/hreflang.
