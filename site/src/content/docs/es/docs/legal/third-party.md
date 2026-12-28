---
title: Avisos de terceros
description: Los módulos de código abierto compilados en kagectl y las tipografías de este sitio, con sus licencias.
---

Esta página resume `THIRD_PARTY_NOTICES.md`. Ese archivo, y los textos completos de licencia del directorio `licenses/`, se distribuyen con kage y son la lista con validez. Los avisos los genera `scripts/third-party-licenses.sh`.

## Módulos de Go compilados en `kagectl`

Los módulos tienen estas licencias:

| Licencia | Ejemplos |
|---|---|
| MIT | Lip Gloss, BurntSushi/toml, colorprofile, ultraviolet y los paquetes `charmbracelet/x`, go-runewidth, uniseg |
| Apache-2.0 | cobra, el cliente y la API de Moby, containerd errdefs, distribution/reference, go-connections y go-units de Docker, paquetes de OpenTelemetry, go-logr |
| BSD-3-Clause | pflag, `golang.org/x/sync`, `golang.org/x/sys`, `golang.org/x/term` |
| MIT AND Apache-2.0 | `go.yaml.in/yaml/v3` |

## Dependencias del sitio

El sitio compilado sirve estas tipografías, con licencia **OFL-1.1**: Hanken Grotesk y JetBrains Mono, las tipografías de la marca kagebit. El sitio se construye con Astro (MIT); `yaml` (ISC) también es una dependencia directa.

## Dónde encontrarlo todo

- `THIRD_PARTY_NOTICES.md`: la tabla completa con las versiones exactas.
- `licenses/go/` (dentro de la descarga): el texto de licencia de cada módulo de Go. Los de los paquetes de la web están enlazados abajo.
- `LICENSE` y `NOTICE`: la licencia del propio kage. Mira [Términos y licencia](/es/docs/legal/terms/).

<!-- licence-texts -->
Textos de licencia servidos con esta web: [@astrojs/starlight](/licenses/astrojs-starlight.txt) · [Hanken Grotesk](/licenses/hanken-grotesk-OFL.txt) · [JetBrains Mono](/licenses/jetbrains-mono-OFL.txt) · [astro](/licenses/astro.txt) · [yaml](/licenses/yaml.txt) · [pagefind](/licenses/pagefind.txt).
