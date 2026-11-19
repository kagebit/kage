#!/usr/bin/env sh
# Lighthouse (mobile, the default form factor) on the built site, EN and ES.
# The Chrome profile lives under /tmp so no profile folders land in the repo.
# Usage: npm run build && npm run lighthouse      (RUNS=5 npm run lighthouse for five runs per page)
set -eu
cd "$(dirname "$0")/.."
export TMPDIR=/tmp TEMP=/tmp TMP=/tmp
CHROME_PATH=${CHROME_PATH:-/usr/bin/chromium}
export CHROME_PATH
profile=$(mktemp -d /tmp/lh-profile.XXXXXX)
out=docs/lighthouse
mkdir -p "$out"
npx astro preview --host 127.0.0.1 --port 4328 > /dev/null 2>&1 &
server=$!
trap 'kill "$server" 2> /dev/null || true; rm -rf "$profile"' EXIT
sleep 3
runs=${RUNS:-1}
for page in en es; do
  path=/; [ "$page" = es ] && path=/es/
  i=0
  while [ "$i" -lt "$runs" ]; do
  i=$((i + 1))
  npx lighthouse "http://127.0.0.1:4328$path" --quiet --output=json --output-path="$out/mobile-$page.json" \
    --chrome-flags="--headless=new --no-sandbox --user-data-dir=$profile" < /dev/null
  # shellcheck disable=SC2016 # JavaScript, not shell: ${} is a template literal
  node -e '
    const r = require(process.argv[1]);
    const s = Object.values(r.categories).map((c) => `${c.title} ${Math.round(c.score * 100)}`).join(" · ");
    const bad = Object.values(r.audits).filter((a) => a.score !== null && a.score < 0.9 && a.scoreDisplayMode !== "informative").map((a) => a.id);
    const tbt = r.audits["total-blocking-time"].displayValue;
    console.log(`${process.argv[2]}: ${s} · TBT ${tbt}${bad.length ? `  (below 0.9: ${bad.join(", ")})` : ""}`);
  ' "./$out/mobile-$page.json" "$page #$i"
  done
done
