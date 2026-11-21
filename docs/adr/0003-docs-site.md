# ADR 0003 · Documentation site: Astro Starlight inside `site/`

Status: **accepted** (2026-11-21, owner's OK; phase 1 built on branch `feat/docs`). Starlight took the brand: own sun/moon toggle, footer, tokens and fonts; no fallback to option 2 was needed.

## Context
kage needs full documentation (overview, install, quickstart, `kagectl` reference, config, rules,
guard and Telegram, firewall, exposure, security, troubleshooting, FAQ, changelog) and legal pages,
in English and Spanish, with local search, keeping Kage's identity (tokens of `_hq/brand`, sun/moon
theme). The landing in `site/` is Astro 7.4.12 with its own design. The CLI reference and the rules
page must be generated and must fail CI when stale. Footer and legal pages are reused by Compose City,
pulse, the portfolio and shell-dojo.

## Options
1. **Starlight in `site/`**: docs under `/docs/` (EN) and `/es/docs/` (ES); the landing stays as it is.
2. **Docs built by hand in `site/`**: our own layout, sidebar, i18n and search.

## Facts checked (2026-11-21)
- `@astrojs/starlight` 0.43.1, MIT (npm metadata), peer dependency `astro: ^7.2.10`, so it fits 7.4.12
  (https://registry.npmjs.org/@astrojs/starlight/latest). Build with our site not tried yet.
- Built-in i18n with a root locale without prefix and Spanish UI strings, overridable
  (https://starlight.astro.build/guides/i18n/). Built-in search with Pagefind
  (https://starlight.astro.build/guides/site-search/). The footer can be overridden
  (https://starlight.astro.build/guides/overriding-components/). Overriding the theme toggle and
  using our own tokens and fonts: **to verify** in the overrides reference and the CSS guide.
- Pagefind 1.6.0, MIT, static index built at build time, one index per `lang`
  (https://registry.npmjs.org/pagefind/latest, https://pagefind.app/docs/multilingual/).
- `github.com/spf13/cobra/doc` (Apache-2.0, same module as cobra) pulls `go-md2man` and YAML through
  its man and YAML generators (checked with `go list -deps`). Our generator walks the cobra tree
  itself (`Commands()`, `Flags()`): about 80 lines, no new dependency.

## Decision (proposed)
Option 1. Starlight gives sidebar, i18n, search, accessible navigation and dark/light out of the box;
building that by hand would cost more and be worse tested. Custom pieces stay ours: theme tokens and
fonts, the footer (4 columns, only pages that exist), the sun/moon toggle if Starlight's can't be
restyled, and the generated pages.

## Consequences
- New dependencies in `site/`: `@astrojs/starlight` and its `pagefind` (both MIT); THIRD_PARTY_NOTICES
  regenerated.
- `go run ./tools/gendocs` writes the `kagectl` reference (commands, flags, examples, exit codes, JSON
  schema) and the rules page (from `rules/rules.yaml`) into `site/src/content/docs/`; with `-check` it
  fails if the committed pages differ. The CI runs it.
- Footer and legal pages live in a shared kit (one source, copied into each site by a sync script and
  pinned by sha256 in tests, like the pulse contract), with per-project texts.
- If the build with Astro 7.4.12 or the theming fails, fall back to option 2 and record it here.
