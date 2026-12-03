/**
 * Builds the WebAssembly assets into wasm/:
 *
 * - btc-hrt.wasm and wasm_exec.js, with go-wasm-build: GOOS=js GOARCH=wasm, -trimpath,
 *   -ldflags='-s -w', and the wasm_exec.js of the same Go release.
 * - go-wasm.json, go-wasm-build's manifest: Go version, sizes and sha384 digests.
 * - sizes.json: raw, gzip -9 and brotli -q 11 sizes of the module.
 * - THIRD_PARTY_LICENSES.txt: the licence of Go and of every module linked into the build,
 *   which BSD, ISC and MIT require to travel with the binary.
 *
 * Needs the go command on PATH. The Go module is the parent of this package.
 */
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { buildGoWasm } from '@cteic/go-wasm/build';

import { measure } from './sizes.ts';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const goDir = resolve(root, '..');
const out = join(root, 'wasm');
const goPackage = './cmd/btc-hrt-wasm';

function go(args: string[], env: Record<string, string> = {}): string {
  return execFileSync('go', args, {
    cwd: goDir,
    encoding: 'utf8',
    env: { ...process.env, ...env },
  }).trim();
}

const LICENSE_FILE = /^(?:licen[cs]e|copying)(?:\.(?:md|txt))?$/i;

function licenseText(dir: string): string {
  const name = readdirSync(dir).find((file) => LICENSE_FILE.test(file));
  if (name === undefined) throw new Error(`No licence file in ${dir}`);
  return readFileSync(join(dir, name), 'utf8').trim();
}

/** The Go licence. Homebrew keeps it one level above GOROOT. */
function goLicense(): string {
  const goRoot = go(['env', 'GOROOT']);
  const candidates = [goRoot, dirname(goRoot)];
  const dir = candidates.find((candidate) => existsSync(join(candidate, 'LICENSE')));
  if (dir === undefined) throw new Error(`No Go LICENSE in ${candidates.join(' or ')}`);
  return licenseText(dir);
}

function thirdPartyLicenses(goVersion: string): string {
  const listed = go(
    [
      'list',
      '-deps',
      '-f',
      '{{if .Module}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}}{{end}}',
      goPackage,
    ],
    { GOOS: 'js', GOARCH: 'wasm' }
  );
  const modules = [...new Set(listed.split('\n').filter((line) => line !== ''))]
    .map((line) => line.split(' '))
    .filter(([path]) => path !== undefined && !path.startsWith('github.com/cteic/btc-hrt'))
    .sort((a, b) => String(a[0]).localeCompare(String(b[0])));
  const sections = [
    `The Go standard library and runtime (${goVersion}), including wasm_exec.js\n\n${goLicense()}`,
    ...modules.map(([path, version, dir]) => {
      if (dir === undefined || dir === '')
        throw new Error(`go list gave no directory for ${String(path)}`);
      return `${String(path)} ${String(version)}\n\n${licenseText(dir)}`;
    }),
  ];
  const rule = `\n\n${'='.repeat(78)}\n\n`;
  return `Third-party software compiled into btc-hrt.wasm, and wasm_exec.js.\n${rule}${sections.join(rule)}\n`;
}

const manifest = await buildGoWasm({
  package: goPackage,
  dir: goDir,
  out,
  name: 'btc-hrt.wasm',
});
const sizes = measure(join(out, manifest.wasm.name));
writeFileSync(join(out, 'sizes.json'), `${JSON.stringify(sizes, null, 2)}\n`);
writeFileSync(join(out, 'THIRD_PARTY_LICENSES.txt'), thirdPartyLicenses(manifest.goVersion));
process.stdout.write(`${JSON.stringify({ goVersion: manifest.goVersion, ...sizes })}\n`);
