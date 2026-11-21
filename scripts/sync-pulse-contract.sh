#!/usr/bin/env bash
# Copies pulse's /whoami + /exposure contract (source of truth: ../pulse/contract) into
# internal/exposure/testdata/contract. Run after the contract changes in pulse, then go test ./...
set -euo pipefail
cd "$(dirname "$0")/.."
src=${PULSE_DIR:-../pulse}/contract
[ -f "$src/exposure.schema.json" ] || { echo "no pulse contract at $src" >&2; exit 1; }
cp "$src/exposure.schema.json" "$src/examples.json" internal/exposure/testdata/contract/
echo "synced from $src"
