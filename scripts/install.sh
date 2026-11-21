#!/bin/sh
# Installs kagectl. Short on purpose: read it before you run it.
#
# It downloads the archive for this OS and CPU plus checksums.txt, checks the SHA-256 and
# copies one regular file. Limitation: checksums.txt comes from the same place as the
# archive, so it catches a corrupt download, not a tampered release (no signature yet).
# Only linux/amd64 is tested; darwin and arm64 builds are compiled but untested.
set -eu

usage() {
  cat <<'EOF'
Usage: sh install.sh [--system] [--from-dir DIR]
  (default)        install to ~/.local/bin/kagectl
  --system         install to /usr/local/bin/kagectl owned by root (run with sudo);
                   sudo kagectl guard on refuses a binary root does not own
  --from-dir DIR   install from a local `goreleaser release --snapshot` build. Its
                   checksums.txt sits next to the archive, so it only catches corruption:
                   it adds no trust beyond that directory's own.
Downloads need KAGE_VERSION and KAGE_BASE_URL (both PLACEHOLDER until the first release).
EOF
}

# PLACEHOLDER until the first public release.
KAGE_VERSION="${KAGE_VERSION:-PLACEHOLDER}"
KAGE_BASE_URL="${KAGE_BASE_URL:-https://PLACEHOLDER.invalid/kage/releases/download/v$KAGE_VERSION}"

fail() { echo "install.sh: $*" >&2; exit 1; }

system=0
from_dir=""
while [ $# -gt 0 ]; do
  case "$1" in
    --system) system=1 ;;
    --from-dir) from_dir="${2:?--from-dir needs a directory}"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
  esac
  shift
done
if [ "$system" = 1 ] && [ "$(id -u)" != 0 ]; then
  fail "--system needs root (sudo sh install.sh --system)"
fi

case "$(uname -s)" in
  Linux) os=linux ;; Darwin) os=darwin ;;
  *) fail "unsupported OS $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;;
  *) fail "unsupported CPU $(uname -m)" ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

if [ -n "$from_dir" ]; then
  set -- "$from_dir"/kagectl_*_"${os}_${arch}".tar.gz
  { [ $# = 1 ] && [ -f "$1" ]; } || fail "need exactly one kagectl_*_${os}_${arch}.tar.gz in $from_dir"
  archive=$(basename "$1")
  cp "$1" "$from_dir/checksums.txt" "$tmp/"
else
  case "$KAGE_VERSION" in
    ""|*PLACEHOLDER*|*[!0-9A-Za-z.+-]*) fail "set KAGE_VERSION to a release version (letters, digits, . + - only), or use --from-dir" ;;
  esac
  case "$KAGE_BASE_URL" in
    *PLACEHOLDER*) fail "no release published yet; set KAGE_BASE_URL, or use --from-dir" ;;
    https://*) ;;
    *) fail "KAGE_BASE_URL must be https" ;;
  esac
  archive="kagectl_${KAGE_VERSION}_${os}_${arch}.tar.gz"
  curl -fsSL --proto '=https' --tlsv1.2 -o "$tmp/$archive" "$KAGE_BASE_URL/$archive"
  curl -fsSL --proto '=https' --tlsv1.2 -o "$tmp/checksums.txt" "$KAGE_BASE_URL/checksums.txt"
fi

# Verify before extracting anything. The file name is matched as a fixed string.
line=$(grep -F -- "  $archive" "$tmp/checksums.txt" | awk -v n="$archive" '$2 == n') || true
[ "$(printf '%s' "$line" | grep -c .)" = 1 ] || fail "$archive must be listed once in checksums.txt"
if command -v sha256sum >/dev/null; then
  (cd "$tmp" && echo "$line" | sha256sum -c -) || fail "SHA-256 mismatch: nothing installed"
else
  (cd "$tmp" && echo "$line" | shasum -a 256 -c -) || fail "SHA-256 mismatch: nothing installed"
fi
mkdir "$tmp/x"
tar -xzf "$tmp/$archive" -C "$tmp/x" kagectl
{ [ -f "$tmp/x/kagectl" ] && [ ! -L "$tmp/x/kagectl" ]; } || fail "the archive's kagectl is not a regular file"

if [ "$system" = 1 ]; then
  dest=/usr/local/bin/kagectl
  install -o 0 -g 0 -m 0755 "$tmp/x/kagectl" "$dest"
else
  dest="$HOME/.local/bin/kagectl"
  mkdir -p "$HOME/.local/bin"
  install -m 0755 "$tmp/x/kagectl" "$dest"
  case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo "Add ~/.local/bin to your PATH." ;; esac
fi
echo "Installed $("$dest" version) to $dest"
