# Contexto de kage

## Qué es
CLI en Go: lee compose y contenedores en marcha, aplica R1–R10 y da una nota A–F. Módulo `github.com/kagebit/kage`.

## Estado (2026-11-15)
`v0.1.0-rc.1`. Hecho: `scan --file`, `scan` en vivo, `--json`, `--no-color`, `--lang`, `doctor`, `version`, allowlist. Sin guardián, Telegram, `fix` ni `undo`.

## Arquitectura (ver `docs/architecture.md`)
```
cmd/kage          cobra; cablea dependencias (struct deps, sustituible en tests)
internal/model    tipos compartidos, sin dependencias
internal/rules    carga rules.yaml (embebido desde /rules), 10 checks, puntuación, textos EN/ES
internal/scan     parser de compose + Scanner (Files estático, Live con Docker)
internal/dockerx  único importador del SDK de Moby; toService() mapea un inspect al modelo
internal/firewall lee /etc/ufw/ufw.conf y /etc/os-release; no ejecuta nada
internal/config   ~/.config/kage/config.toml (lang + allowlist)
internal/ui       salida bonita (Lip Gloss v2) y JSON
```

## Comandos
`go test ./... -cover` · `gofmt -l . && go vet ./...` · `go build -o kage ./cmd/kage` · `govulncheck ./...`

## Decisiones locales (respecto a `_hq/arch/kage/`)
- **Firewall sin `Runner`:** `ufw status` exige root; se lee `ufw.conf` (`ENABLED=yes`), que no lo exige. El `Runner` llegará en v0.3 con las reglas de `DOCKER-USER`.
- **Sin Bubble Tea ni Huh en v0.1:** no hay nada interactivo; solo Lip Gloss. Huh entra con `kage pair telegram`.
- **Escaneo en vivo + compose:** las reglas que solo aplican a compose (hoy R6) se evalúan sobre el archivo del que salió cada contenedor; el resto, sobre el contenedor.
- **`model.Service.Build`** añadido para que R7 pueda saltarse servicios solo con `build:`.
- **Un bloque por regla** en la salida: el arreglo se muestra con los datos del primer aviso del grupo.
- Commits por paquete, no uno por regla como decía el plan de arranque.

## Deuda técnica y lo que falta para cerrar v0.1.0
- **Sin probar contra un Docker real** (no hay demonio en WSL). Falta un test con build tag `integration`.
- **golangci-lint no instalado** (pendiente del permiso de kagebit). Hoy: `gofmt` + `go vet`.
- **Revisión de `reviewer` y `security-auditor` sin hacer.**
- Test de arquitectura (que solo `dockerx` importe Moby) sin escribir.
- GIF de la terminal, GoReleaser, `install.sh`, formula de Homebrew y PKGBUILD: sin hacer.
- `THIRD_PARTY_NOTICES.md` sin generar (hace falta `go-licenses`).
- nftables/iptables sin UFW: solo se informa como "sin UFW".
