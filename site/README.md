# kage site

The kage website: English at `/`, Spanish at `/es/`. Static Astro, plain CSS, one small script
(copy buttons and the rules Kage's mood). Design: Direction A "Shadow", see
[`docs/design/directions/a-shadow.md`](docs/design/directions/a-shadow.md).

## What the page is built from
- **One screen:** the landing is a rail of panels; the first one is a compose checker (`src/engine`).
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
Nothing that does not exist yet is shown as if it worked:
- `COMPOSE_CITY` in `src/i18n.ts` is `null` until Compose City has a URL; while it is, every
  "Try it in your browser" link and the Compose City section are left out.
- `REPO_PUBLIC` is `false` until `https://github.com/kagebit/kage` is public; while it is, repository
  files (`scripts/install.sh`, `docs/json-schema.json`) and the source are plain text, not links.
- No hreflang alternates until the domain is decided: relative ones are invalid.

## Deployment headers
The page carries its CSP as a `<meta>` tag (production builds only), which cannot set
`frame-ancestors`. Serve these as HTTP headers wherever the site is hosted:
```
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-src 'none'; manifest-src 'self'; frame-ancestors 'none'
Strict-Transport-Security: max-age=63072000; includeSubDomains
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=()
```
Keep the header CSP and the one in `src/layouts/Base.astro` identical, apart from `frame-ancestors`.

Once a release exists, the install section's `scripts/install.sh` link must point at that release's
tag or commit, not at `main`: the reader must read the exact script they run (`src/components/RepoPath.astro`).
