#!/usr/bin/env bash
# Packs the package and installs the tarball into a scratch project outside the
# repo, under the foundry install-policy settings, the way a consumer would.
# Then it checks that:
#   1. Node imports every entry point and decodes an invoice from the tarball.
#   2. The types resolve under moduleResolution nodenext and bundler.
#   3. Every source map points at a source file the tarball ships.
#   4. btc-hrt-assets copies the assets for a public/ folder.
#   5. Vite bundles the package and emits the .wasm the asset URLs name.
#
# Run pnpm wasm and pnpm build first. KEEP=1 keeps the scratch project.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
scratch="$(mktemp -d "${TMPDIR:-/tmp}/btc-hrt-pack.XXXXXX")"
cleanup() { if [ "${KEEP:-}" != 1 ]; then rm -rf "$scratch"; else echo "pack-test: kept $scratch"; fi; }
trap cleanup EXIT

step() { echo "pack-test: $*"; }

step "packing"
(cd "$root" && pnpm pack --pack-destination "$scratch" > /dev/null)
tarball="$(ls "$scratch"/cteic-btc-hrt-*.tgz)"
tar -tzf "$tarball" | sort > "$scratch/contents.txt"
for required in package/dist/index.js package/dist/index.d.ts package/dist/node.js \
  package/dist/assets.js package/dist/cli.js package/src/index.ts \
  package/wasm/btc-hrt.wasm package/wasm/wasm_exec.js package/wasm/go-wasm.json \
  package/wasm/THIRD_PARTY_LICENSES.txt package/LICENSE package/NOTICE; do
  grep -qx "$required" "$scratch/contents.txt" || { echo "pack-test: $required is not in the tarball" >&2; exit 1; }
done
if grep -E '\.test\.ts$|test-support|vendor/' "$scratch/contents.txt"; then
  echo "pack-test: the tarball ships test or vendor files" >&2
  exit 1
fi
step "$(wc -l < "$scratch/contents.txt" | tr -d ' ') files, $(du -k "$tarball" | cut -f1) KB packed"

app="$scratch/app"
mkdir -p "$app/src"
cat > "$app/package.json" <<JSON
{
  "name": "btc-hrt-consumer",
  "private": true,
  "type": "module",
  "packageManager": "pnpm@11.5.2",
  "dependencies": {
    "@cteic/btc-hrt": "file:$tarball"
  },
  "devDependencies": {
    "@types/node": "24.19.2",
    "typescript": "6.0.3",
    "vite": "8.4.0"
  }
}
JSON

# The foundry install-policy baseline. The override stands in for
# @cteic/go-wasm until it is on npm; delete it then.
go_wasm="$(ls "$root"/vendor/cteic-go-wasm-*.tgz)"
cat > "$app/pnpm-workspace.yaml" <<YAML
minimumReleaseAge: 4320
minimumReleaseAgeExclude:
  - '@cteic/*'
minimumReleaseAgeStrict: true
strictDepBuilds: true
trustPolicy: no-downgrade
blockExoticSubdeps: true
allowBuilds:
  # esbuild downloads its platform binary in postinstall
  esbuild: true
overrides:
  '@cteic/go-wasm': file:$go_wasm
YAML

step "installing into $app"
(cd "$app" && pnpm install --silent)

step "1. Node imports and decodes"
cat > "$app/src/decode.mjs" <<'JS'
import assert from 'node:assert/strict';

import * as browser from '@cteic/btc-hrt';
import { assetNames, assetUrls } from '@cteic/btc-hrt/assets';
import { BtcHrtError, close, describeMsat, explain, isExplainResult, load } from '@cteic/btc-hrt/node';

const coffee =
  'lnbc2500u1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpu9qrsgquk0rl77nj30yxdy8j9vdx85fkpmdla2087ne0xh8nhedh8w27kyke0lp53ut353s06fv3qfegext0eh0ymjpf39tuven09sam30g4vgpfna3rh';

assert.equal(typeof browser.createBtcHrt, 'function');
assert.equal(assetNames.wasm, 'btc-hrt.wasm');
assert.match(assetUrls().wasm.href, /node_modules\/.*@cteic\/btc-hrt\/wasm\/btc-hrt\.wasm$/);
const loaded = await load();
const result = await explain(coffee, { nowUnix: 1764000000 });
assert.ok(isExplainResult(result));
assert.equal(result.kind, 'invoice');
assert.equal(describeMsat(result.invoice.amount_msat).sats, '250,000 sats');
await assert.rejects(explain('hello', { nowUnix: 1764000000 }), (error) => error instanceof BtcHrtError && error.code === 'unrecognised');
await close();
console.log(`decoded with ${loaded.goVersion} in ${Math.round(loaded.timing.totalMs)} ms: ${result.headline}`);
JS
(cd "$app" && node src/decode.mjs)

step "2. types resolve"
cat > "$app/src/types.ts" <<'TS'
import { createBtcHrt, type ExplainResult, type ErrorCode } from '@cteic/btc-hrt';
import { assetUrls } from '@cteic/btc-hrt/assets';
import { copyAssets, explain } from '@cteic/btc-hrt/node';

const code: ErrorCode = 'invalid_invoice';
const decoder = createBtcHrt({ baseUrl: '/wasm/btc-hrt/' });
export async function run(): Promise<[ExplainResult, string, URL, ErrorCode, string[]]> {
  const result = await explain('lnbc1', { nowUnix: 0, network: 'signet' });
  const headline = (await decoder.explain('x', { nowUnix: 0 })).headline;
  return [result, headline, assetUrls().wasm, code, await copyAssets('public')];
}
TS
for resolution in nodenext bundler; do
  module=esnext
  [ "$resolution" = nodenext ] && module=nodenext
  cat > "$app/tsconfig.$resolution.json" <<JSON
{
  "compilerOptions": {
    "strict": true,
    "exactOptionalPropertyTypes": true,
    "noEmit": true,
    "module": "$module",
    "moduleResolution": "$resolution",
    "target": "es2022",
    "lib": ["es2022", "dom"],
    "types": ["node"]
  },
  "files": ["src/types.ts"]
}
JSON
  (cd "$app" && pnpm exec tsc -p "tsconfig.$resolution.json")
  step "   moduleResolution $resolution: ok"
done

step "3. source maps point at shipped sources"
(cd "$app/node_modules/@cteic/btc-hrt" && node --input-type=module -e '
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
let checked = 0;
for (const file of readdirSync("dist").filter((name) => name.endsWith(".map"))) {
  const map = JSON.parse(readFileSync(join("dist", file), "utf8"));
  for (const source of map.sources) {
    const path = join("dist", dirname(file), source);
    if (!existsSync(path)) throw new Error(`${file} points at ${source}, which is not in the package`);
    checked += 1;
  }
}
console.log(`pack-test:    ${checked} sources found`);
')

step "4. btc-hrt-assets copy"
(cd "$app" && pnpm exec btc-hrt-assets copy public/wasm/btc-hrt > /dev/null && ls public/wasm/btc-hrt | tr '\n' ' ' && echo)

step "5. Vite bundles the wasm"
cat > "$app/index.html" <<'HTML'
<!doctype html>
<script type="module" src="/src/main.js"></script>
HTML
cat > "$app/src/main.js" <<'JS'
import { createBtcHrt, unixSeconds } from '@cteic/btc-hrt';

const coffee =
  'lnbc2500u1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpu9qrsgquk0rl77nj30yxdy8j9vdx85fkpmdla2087ne0xh8nhedh8w27kyke0lp53ut353s06fv3qfegext0eh0ymjpf39tuven09sam30g4vgpfna3rh';
const decoder = createBtcHrt();
const started = performance.now();
decoder
  .load()
  .then((loaded) => {
    const result = loaded.explain(coffee, { nowUnix: unixSeconds(Date.now()) });
    document.body.dataset.status = 'ok';
    document.body.textContent = `${result.headline} | ${loaded.goVersion} | ready ${Math.round(performance.now() - started)} ms (compile ${Math.round(loaded.timing.compileMs)} ms, Go start ${Math.round(loaded.timing.readyMs)} ms)`;
  })
  .catch((error) => {
    document.body.dataset.status = 'error';
    document.body.textContent = `${error.code}: ${error.detail}`;
  });
JS
(cd "$app" && pnpm exec vite build --logLevel warn)
wasm_out="$(find "$app/dist/assets" -name 'btc-hrt-*.wasm' | head -1)"
exec_out="$(find "$app/dist/assets" -name 'wasm_exec-*.js' | head -1)"
bundle="$(find "$app/dist/assets" -name 'index-*.js' | head -1)"
[ -n "$wasm_out" ] && [ -n "$exec_out" ] || {
  echo "pack-test: vite did not emit the wasm and wasm_exec.js" >&2
  ls -R "$app/dist" >&2
  exit 1
}
cmp -s "$wasm_out" "$root/wasm/btc-hrt.wasm" || { echo "pack-test: the emitted wasm differs" >&2; exit 1; }
cmp -s "$exec_out" "$root/wasm/wasm_exec.js" || { echo "pack-test: the emitted wasm_exec.js differs" >&2; exit 1; }
# The manifest is under Vite's 4 KB inline limit, so it becomes a data: URL.
if find "$app/dist/assets" -name 'go-wasm-*.json' | grep -q .; then
  manifest_out="emitted as a file"
elif grep -q 'data:application/json' "$bundle"; then
  manifest_out="inlined as a data: URL"
else
  echo "pack-test: the bundle has no manifest" >&2
  exit 1
fi
grep -q "$(basename "$wasm_out")" "$bundle" || { echo "pack-test: the bundle does not reference the wasm" >&2; exit 1; }
step "   emitted $(basename "$wasm_out") and $(basename "$exec_out"); manifest $manifest_out"
step "ok"
