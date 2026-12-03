/**
 * Refuses to pack a package that would be broken: missing build output or WebAssembly
 * assets, or a manifest whose digests do not match its files.
 */
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { assertIntegrity, isWasmManifest } from '@cteic/go-wasm';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const required = [
  'dist/index.js',
  'dist/node.js',
  'dist/assets.js',
  'dist/cli.js',
  'wasm/go-wasm.json',
  'wasm/sizes.json',
  'wasm/THIRD_PARTY_LICENSES.txt',
  'LICENSE',
  'NOTICE',
];
const missing = required.filter((file) => !existsSync(join(root, file)));
if (missing.length > 0) {
  throw new Error(`prepack: missing ${missing.join(', ')}. Run pnpm wasm and pnpm build.`);
}

const manifest: unknown = JSON.parse(readFileSync(join(root, 'wasm/go-wasm.json'), 'utf8'));
if (!isWasmManifest(manifest)) throw new Error('prepack: wasm/go-wasm.json is not a manifest.');
for (const file of [manifest.wasm, manifest.wasmExec]) {
  await assertIntegrity(
    new Uint8Array(readFileSync(join(root, 'wasm', file.name))),
    file.integrity
  );
}
process.stdout.write(`prepack: ok, module built with ${manifest.goVersion}\n`);
