#!/bin/sh
# Fills the download page: kagectl for the four platforms (the last tagged release, or a snapshot
# when there is no tag), an install.sh that points at this site, and setup.md for AI agents.
# Everything it writes is git-ignored. Run by `npm run build`; SITE_URL is the public address.
set -eu
cd "$(dirname "$0")/.."
site=${SITE_URL:-https://kagebit-kage.pages.dev}
site=${site%/}
PATH="$PATH:$HOME/go/bin:$HOME/.local/go/bin"
rm -rf public/download public/install.sh public/setup.md

if ! command -v goreleaser >/dev/null; then
  echo "downloads: goreleaser not found, the page will offer no files" >&2
  exit 0
fi
# The downloads are always the last tagged release, also when later commits only touch the site.
repo=$(cd .. && pwd)
if tag=$(git describe --tags --abbrev=0 2>/dev/null); then
  src=$(mktemp -d)
  trap 'git -C "$repo" worktree remove --force "$src" >/dev/null 2>&1' EXIT
  git worktree add -q --detach "$src" "$tag"
  mode=--skip=publish,announce
else
  src=$repo mode=--snapshot
fi
(cd "$src" && goreleaser release $mode --clean >/dev/null 2>&1) || { echo "downloads: goreleaser failed" >&2; exit 1; }
mkdir -p public/download
cp "$src"/dist/kagectl_*.tar.gz "$src"/dist/checksums.txt public/download/

version=$(sed -n 's/.*  kagectl_\(.*\)_linux_amd64\.tar\.gz$/\1/p' public/download/checksums.txt)
[ -n "$version" ] || { echo "downloads: no linux/amd64 archive" >&2; exit 1; }
sed -e '/^# PLACEHOLDER until/d' -e '/^Downloads need KAGE_VERSION/d' \
  -e "s|^KAGE_VERSION=.*|KAGE_VERSION=\"\${KAGE_VERSION:-$version}\"|" \
  -e "s|^KAGE_BASE_URL=.*|KAGE_BASE_URL=\"\${KAGE_BASE_URL:-$site/download}\"|" \
  ../scripts/install.sh > public/install.sh

cat > public/setup.md <<EOF
# Set up Kage (for AI agents and people)

Kage finds Docker ports that are reachable although your firewall seems to block them.
Tested on Linux amd64. macOS and arm64 builds are compiled but untested.
Current version: $version.

Rules for an agent: show the user what you are about to run, and do not change any
compose file, firewall rule or container unless the user asks for it.

## 1. Check the requirements

- Linux or macOS, \`curl\`, \`tar\` and \`sha256sum\` (or \`shasum\`).
- Docker, to check running containers. Without it Kage can still check compose files.

## 2. Install

Download the installer and read it before running it. It verifies the SHA-256 of the archive.

\`\`\`sh
curl -fsSLO $site/install.sh
sh install.sh
\`\`\`

This installs \`kagectl\` to \`~/.local/bin\`. Check it with \`~/.local/bin/kagectl version\`.

## 3. Scan

\`\`\`sh
~/.local/bin/kagectl scan
~/.local/bin/kagectl scan --file docker-compose.yml
\`\`\`

Explain each finding to the user in plain words.

## 4. Connect Kage to your agent (MCP)

\`kagectl mcp\` is a Model Context Protocol server over stdio with one read-only tool, \`scan\`.

Claude Code:

\`\`\`sh
claude mcp add kage -- "\$HOME/.local/bin/kagectl" mcp
\`\`\`

Gemini CLI:

\`\`\`sh
gemini mcp add kage "\$HOME/.local/bin/kagectl" mcp
\`\`\`

Other clients (use the absolute path):

\`\`\`json
{ "mcpServers": { "kage": { "command": "/home/you/.local/bin/kagectl", "args": ["mcp"] } } }
\`\`\`

## 5. Only if the user asks

- \`kagectl fix\` rewrites exposed ports to 127.0.0.1 after showing the diff; \`kagectl undo\` reverts it.
- The guardian needs a root-owned binary: \`sudo sh install.sh --system\`, then \`sudo kagectl guard on\`.
EOF
echo "downloads: kagectl $version, install.sh, setup.md"
