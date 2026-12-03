/**
 * The Node entry point, for tests, scripts and CLIs. It reads the module from disk, checks
 * both files against the manifest's sha384 digests and needs no Go toolchain.
 */
import { copyFile, mkdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runInThisContext } from 'node:vm';

import {
  assertIntegrity,
  isWasmManifest,
  loadGoWasm,
  type GoWasmModule,
  type WasmManifest,
} from '@cteic/go-wasm';

import { assetNames, assetUrls } from './assets.ts';
import { createDecoder, DEFAULT_NAMESPACE, type Decoder } from './decoder.ts';

export * from './shared.ts';

export interface NodeLoadOptions {
  /** The folder that holds the assets. Default: this package's `wasm/` folder. */
  dir?: string | undefined;
  /** The global the Go side registers on. Default: `btcHrt`. One per decoder per process. */
  namespace?: string | undefined;
  /** How long to wait for Go to start. Default: 10 seconds. */
  readyTimeoutMs?: number | undefined;
}

/** The absolute path of the package's `wasm/` folder. */
export function assetDir(): string {
  return fileURLToPath(new URL('.', assetUrls().manifest));
}

/** Reads and checks the manifest in `dir`. */
export async function readManifest(dir: string = assetDir()): Promise<WasmManifest> {
  const file = join(dir, assetNames.manifest);
  const manifest: unknown = JSON.parse(await readFile(file, 'utf8'));
  if (!isWasmManifest(manifest)) throw new Error(`${file} is not a go-wasm-build manifest.`);
  return manifest;
}

/**
 * Runs the shipped wasm_exec.js once per process, after checking its digest. A
 * `globalThis.Go` that is already defined is kept: the loader then checks its imports and
 * Go version against the module and fails loudly on a mismatch.
 */
async function ensureGoRuntime(dir: string, manifest: WasmManifest): Promise<void> {
  if (typeof Reflect.get(globalThis, 'Go') === 'function') return;
  const file = join(dir, manifest.wasmExec.name);
  const source = await readFile(file);
  await assertIntegrity(new Uint8Array(source), manifest.wasmExec.integrity);
  runInThisContext(source.toString('utf8'), { filename: file });
}

/** Opens the module from disk. */
export async function openNodeModule(options: NodeLoadOptions = {}): Promise<GoWasmModule> {
  const dir = options.dir ?? assetDir();
  const manifest = await readManifest(dir);
  await ensureGoRuntime(dir, manifest);
  const bytes = await readFile(join(dir, manifest.wasm.name));
  return loadGoWasm({
    source: new Uint8Array(bytes),
    namespace: options.namespace ?? DEFAULT_NAMESPACE,
    expectedGoVersion: manifest.goVersion,
    integrity: manifest.wasm.integrity,
    ...(options.readyTimeoutMs === undefined ? {} : { readyTimeoutMs: options.readyTimeoutMs }),
  });
}

/** Creates a Node decoder. It loads nothing until the first call. */
export function createBtcHrt(options: NodeLoadOptions = {}): Decoder {
  return createDecoder(() => openNodeModule(options));
}

/**
 * Copies the assets a browser needs (module, wasm_exec.js, manifest, sizes and licences)
 * into `dest`, then checks the copies against the manifest. Returns the copied file names.
 */
export async function copyAssets(dest: string, from: string = assetDir()): Promise<string[]> {
  const manifest = await readManifest(from);
  await mkdir(dest, { recursive: true });
  const names = [
    manifest.wasm.name,
    manifest.wasmExec.name,
    assetNames.manifest,
    assetNames.sizes,
    assetNames.licenses,
  ];
  await Promise.all(names.map((name) => copyFile(join(from, name), join(dest, name))));
  await assertIntegrity(
    new Uint8Array(await readFile(join(dest, manifest.wasm.name))),
    manifest.wasm.integrity
  );
  await assertIntegrity(
    new Uint8Array(await readFile(join(dest, manifest.wasmExec.name))),
    manifest.wasmExec.integrity
  );
  return names;
}

const processDecoder = createBtcHrt();

/** Decodes one input with the process's shared decoder, loading it on first use. */
export const explain: Decoder['explain'] = (input, options) =>
  processDecoder.explain(input, options);

/** Loads the process's shared decoder, or returns it. */
export const load: Decoder['load'] = () => processDecoder.load();

/** Closes the process's shared decoder. The next call loads it again. */
export const close: Decoder['close'] = () => processDecoder.close();
