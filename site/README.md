# kage site

The kage website: English at `/`, Spanish at `/es/`. Static Astro, plain CSS, one small script
(copy buttons and the rules Kage's mood). Design: Direction A "Shadow", see
[`docs/design/directions/a-shadow.md`](docs/design/directions/a-shadow.md).

## What the page is built from
- **Terminal:** `src/fixtures/terminal.txt`, real output recorded by `../scripts/gen-terminal.sh`.
  Never edit it by hand; re-run the script from the repo root. The close-door block comes from
  kage's tests and the page says so.
- **Rules:** `../rules/rules.yaml`, read when the site is built (`src/lib/rules.ts`), the same file the
  scanner uses. Change a rule there and rebuild.
- **Text:** `src/i18n.ts`, both languages with the same keys (a test checks it).

## Run
Node 22, from this folder:
```
npm ci
npm run dev        # http://localhost:4321 (no CSP in dev: the dev server needs inline styles)
npm run build      # dist/, with the strict CSP meta tag
npm run preview
```

## Test
```
npm test           # vitest: fixture parser, rules from the YAML, EN/ES key parity
npm run build && npm run e2e         # Playwright at 375 px with Debian's /usr/bin/chromium, axe, screenshots
npm run build && npm run lighthouse  # mobile, EN and ES; JSON in docs/lighthouse/ (not versioned)
npm audit --omit=dev
```
`npm run e2e` also rewrites `docs/screenshots/` (375, 768, 1280, 1920: first screen, and `-full`
for the whole page with reduced motion). Set `CHROME_PATH` to use another Chromium.

## Motion
Scroll-driven CSS (`animation-timeline: view()`) inside `@supports` and
`prefers-reduced-motion: no-preference`. Without either, the four sessions stay stacked and static.
After a change to the motion CSS, check the built CSS still has `animation-timeline` as its own
declaration: the minifier may fold it into the `animation` shorthand.

## Placeholders
- `/compose-city/` is a relative placeholder until Compose City's URL is decided (`COMPOSE_CITY` in `src/i18n.ts`).
- `https://github.com/kagebit/kage` is not public yet (`REPO` in `src/i18n.ts`).
- No hreflang alternates until the domain is decided: relative ones are invalid.
