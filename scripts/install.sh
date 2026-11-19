#!/bin/sh
# Installs kage. Short on purpose: read it before you run it.
#
#   sh install.sh                     # to ~/.local/bin/kage
#   sudo sh install.sh --system       # to /usr/local/bin/kage, owned by root
#                                     # (sudo kage guard on refuses a binary root does not own)
#   sh install.sh --from-dir dist     # from a local `goreleaser release --snapshot` build
#
# It downloads the archive for this OS and CPU plus checksums.txt, checks the SHA-256 and
# copies one file. Limitation: checksums.txt comes from the same place as the archive, so
# it catches a corrupt download, not a tampered release (there is no signature yet).
# Only linux/amd64 is tested; darwin and arm64 builds are compiled but untested.
set -eu

# PLACEHOLDER until the first public release: set both, or pass --from-dir.
KAGE_VERSION="${KAGE_VERSION:-PLACEHOLDER}"
KAGE_BASE_URL="${KAGE_BASE_URL:-https://PLACEHOLDER.invalid/kage/releases/download/v$KAGE_VERSION}"

system=0
from_dir=""
while [ $# -gt 0 ]; do
  case "$1" in
    --system) system=1 ;;
    --from-dir) from_dir="${2:?--from-dir needs a directory}"; shift ;;
    -h|--help) sed -n '2,12p' "$0"; exit 0 ;;
    *) echo "install.sh: unknown option $1" >&2; exit 2 ;;
  esac
  shift
done
if [ "$system" = 1 ] && [ "$(id -u)" != 0 ]; then
  echo "install.sh: --system needs root (sudo sh install.sh --system)" >&2; exit 1
fi

case "$(uname -s)" in
  Linux) os=linux ;; Darwin) os=darwin ;;
  *) echo "install.sh: unsupported OS $(uname -s)" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;;
  *) echo "install.sh: unsupported CPU $(uname -m)" >&2; exit 1 ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ -n "$from_dir" ]; then
  set -- "$from_dir"/kage_*_"${os}_${arch}".tar.gz
  [ -f "$1" ] || { echo "install.sh: no kage_*_${os}_${arch}.tar.gz in $from_dir" >&2; exit 1; }
  archive=$(basename "$1")
  cp "$from_dir/$archive" "$from_dir/checksums.txt" "$tmp/"
else
  case "$KAGE_BASE_URL" in *PLACEHOLDER*)
    echo "install.sh: no release published yet; set KAGE_VERSION and KAGE_BASE_URL, or use --from-dir" >&2; exit 1 ;;
  esac
  archive="kage_${KAGE_VERSION}_${os}_${arch}.tar.gz"
  curl -fsSL -o "$tmp/$archive" "$KAGE_BASE_URL/$archive"
  curl -fsSL -o "$tmp/checksums.txt" "$KAGE_BASE_URL/checksums.txt"
fi

# Verify before extracting anything.
line=$(grep "  $archive\$" "$tmp/checksums.txt") || { echo "install.sh: $archive is not in checksums.txt" >&2; exit 1; }
if command -v sha256sum >/dev/null; then
  (cd "$tmp" && echo "$line" | sha256sum -c -)
else
  (cd "$tmp" && echo "$line" | shasum -a 256 -c -)
fi
tar -xzf "$tmp/$archive" -C "$tmp" kage

if [ "$system" = 1 ]; then
  dest=/usr/local/bin/kage
  install -o 0 -g 0 -m 0755 "$tmp/kage" "$dest"
else
  dest="$HOME/.local/bin/kage"
  mkdir -p "$HOME/.local/bin"
  install -m 0755 "$tmp/kage" "$dest"
  case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo "Add ~/.local/bin to your PATH." ;; esac
fi
echo "Installed $("$dest" version) to $dest"
