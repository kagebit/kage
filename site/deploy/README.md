# Edge protection (prepared, not deployed)

Assumes the static build on S3 behind CloudFront. If the site is hosted elsewhere, port these rules.
Nothing here has run on AWS; `test/deploy.test.ts` calls the two functions with fake events.

| File | CloudFront event | What it does |
|---|---|---|
| `viewer-request.js` | viewer request | 403 for empty or AI-crawler user agents, and for scripts and headless browsers on pages; decoy JSON on `/internal-data-map`; `index.html` for folders |
| `viewer-response.js` | viewer response | Security headers and `X-Robots-Tag` |

## On the CloudFront flat-rate Free plan
From the plan's feature table (read 2026-12-21,
https://docs.aws.amazon.com/AmazonCloudFront/latest/DeveloperGuide/flat-rate-pricing-plan.html):

| Needed here | Free plan |
|---|---|
| CloudFront Functions (these two files) | included |
| Custom response headers policies | not included, so the headers are set in `viewer-response.js` |
| IP rate limiting | included (5 WAF rules in total) |
| Access logs | not included: hits on the trap leave no log there |
| KeyValueStore (needed for an automatic IP block list) | not included |

So on that plan the trap only serves decoy data: it neither logs nor blocks. Turn on the rate-limit
rule, and point the 403/404 error response at `/404.html` if the plan lets you. No `_headers` or
`functions/` files (Cloudflare) are used.

After deploying, check: `curl -sI -A Mozilla https://DOMAIN/` shows `X-Robots-Tag`;
`curl -o /dev/null -w '%{http_code}' -A '' https://DOMAIN/` and `-A python-requests/2.31` print `403`.
Lighthouse and uptime monitors with a headless or script user agent get 403 too.
