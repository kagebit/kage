# Edge protection & deployment (prepared, not deployed)

Primary target: **Cloudflare Pages (Free plan)** via direct upload:
```sh
SITE_URL=https://kage.kagebit.qzz.io npm run build && wrangler pages deploy dist --project-name kagebit-kage --branch main
```
Optional S3/CloudFront Functions (`viewer-request.js`, `viewer-response.js`) are also included and tested in `test/deploy.test.ts`.

It raises the cost of scraping and cloning. **It cannot stop it**: a browser needs the code to run it, and the
source in this repository is open under its licence.

| File | What it does |
|---|---|
| `../functions/_middleware.js` | Cloudflare Pages Function: 403 for empty or AI-crawler user agents, and for scripts/headless browsers on HTML pages; decoy JSON on `/internal-data-map` |
| `../public/_headers` | Cloudflare Pages response headers (`frame-ancestors 'none'`, HSTS, `X-Robots-Tag`, immutable `/_astro/*` cache; per-page Starlight CSP `<meta>` hashes stay intact) |
| `viewer-request.js` / `viewer-response.js` | Equivalent CloudFront Functions (optional) |
| `../public/robots.txt` | Asks AI crawlers to stay out and disallows `/internal-data-map` |
| `../scripts/obfuscate.mjs` | Obfuscates our own scripts in production; no source maps. Third-party chunks and licence notices stay |

## Notes
- A forged browser user agent passes the filter. Headless Lighthouse and `curl` uptime checks get 403 on HTML pages.
- On Cloudflare Pages Free, Functions have a 100,000 requests/day quota; static assets are served with unlimited bandwidth.
