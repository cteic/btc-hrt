#!/usr/bin/env bash
# Packs the unpublished foundry packages this package needs into vendor/, so
# pnpm-workspace.yaml can point its overrides at them. It reads the foundry
# checkout and never writes to it: pnpm pack writes only the tarball, and the
# packages must already be built there.
#
# Delete this script, vendor/ and the overrides in pnpm-workspace.yaml once
# @cteic/go-wasm and @cteic/install-policy are on npm.
#
# FOUNDRY_DIR points at a foundry checkout. Default: ~/src/foundry-wt-go.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
foundry="${FOUNDRY_DIR:-$HOME/src/foundry-wt-go}"
mkdir -p "$root/vendor"

pack() {
  local dir="$foundry/packages/$1"
  if [ ! -f "$dir/dist/index.js" ]; then
    echo "vendor: $dir/dist is missing. Run pnpm build in $foundry first." >&2
    exit 1
  fi
  if [ -n "$(find "$dir/src" -name '*.ts' ! -name '*.test.ts' -newer "$dir/dist/index.js" -print -quit)" ]; then
    echo "vendor: $dir/src is newer than its dist. Run pnpm build in $foundry first." >&2
    exit 1
  fi
  (cd "$dir" && pnpm pack --pack-destination "$root/vendor" > /dev/null)
  echo "vendor: packed $1 from $(git -C "$foundry" rev-parse --short HEAD)"
}

pack go-wasm
pack install-policy
ls -l "$root/vendor"
