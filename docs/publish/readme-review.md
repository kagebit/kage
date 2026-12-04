# kage: revisión de README (BORRADOR)

Base revisada: rama `main`, 18 commits por delante de la etiqueta `v0.5.0`. Fecha: 2026-12-04. Los README no se han modificado. No se han ejecutado tests ni comandos del proyecto: se ha contrastado texto contra ficheros, git y documentos del repo. Enlaces externos: no comprobados (sin red).

## Comprobado
- 10 reglas (R1 a R10) en `rules/rules.yaml`: coincide con la tabla.
- Etiquetas listadas en «Versions»: coinciden con `git tag`.
- Enlaces relativos de ambos README: ninguno roto. EN y ES tienen la misma estructura.

## Problemas y cambios propuestos
1. **Estado desfasado.** «tagged locally, not published / all local» ya no es exacto: `main` está en un repositorio privado de GitHub. Además `main` va por delante de `v0.5.0` (docs Starlight, CI, SECURITY).
   - EN: `**Status: v0.5.0, no public release.** main is ahead of that tag. No release archives exist yet; build from source. kagectl exposure is tested with mocks, not live.`
   - ES: `**Estado: v0.5.0, sin release pública.** main va por delante de esa etiqueta. Aún no hay archivos de release; compila desde el código. kagectl exposure está probado con mocks, no en vivo.`
   - En «Versions / Versiones»: quitar «all local, none published / todas locales, ninguna publicada» y poner «no public release yet / sin release pública todavía».
2. **CHANGELOG `[Unreleased]` vacío** pese a esos commits. Borrador: `### Added - Documentation site (EN/ES). - CI: tests with -race, golangci-lint, govulncheck, gitleaks, Docker integration. - security.txt and private vulnerability reporting text.`
3. **No se menciona la documentación** de `site/`. EN: `Documentation (EN/ES) lives in site/; it is not deployed yet.` ES: `La documentación (EN/ES) está en site/; aún no está desplegada.`
4. **Enlace a pulse** (`github.com/kagebit/pulse`): repo privado, dará 404. Añadir «(private for now) / (privado por ahora)» o publicar pulse antes.
5. **Salida de ejemplo** rotulada v0.4 con cabecera `kage ·`: regenerar con la versión actual antes de publicar.
6. **«Promo video: coming soon»**: quitar la línea o enlazar el vídeo cuando esté alojado.
7. **«Go 1.27 or newer»**: `go.mod` pide `go 1.27.4`. Poner «Go 1.27.4 or newer».
8. **«Private vulnerability reporting»** (SECURITY.md/docs): GitHub solo permite activarlo con el repo público; activarlo al publicar.
9. Manuales enlazados solo en español: ya se avisa en EN. Correcto.

## Sin verificar
Reproducibilidad de los snapshots, resultados de la VM y el comportamiento de los comandos: no se han repetido.
