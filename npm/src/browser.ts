/**
 * Loads the module in a browser: the manifest first, then the matching wasm_exec.js with a
 * script tag, then the module itself. Both files are checked against the manifest's sha384
 * digests, and the Go version the module reports against the manifest's.
 */
import {
  isRecord,
  loadGoWasm,
  loadManifest,
  loadWasmExecScript,
  type GoWasmModule,
} from '@cteic/go-wasm';

import { assetNames, assetUrls } from './assets.ts';
import { DEFAULT_NAMESPACE } from './decoder.ts';

export interface BrowserLoadOptions {
  /**
   * The URL of the folder that holds the copied assets, for example `/wasm/btc-hrt/`.
   * Default: the package's own files, resolved by the bundler from `import.meta.url`.
   */
  baseUrl?: string | URL | undefined;
  /** The global the Go side registers on. Default: `btcHrt`. One per decoder per page. */
  namespace?: string | undefined;
  /** How long to wait for Go to start. Default: 30 seconds, for slow phones. */
  readyTimeoutMs?: number | undefined;
  /** The fetch to use. Default: the global fetch. */
  fetch?: typeof fetch | undefined;
}

const DEFAULT_READY_TIMEOUT_MS = 30_000;

interface Located {
  manifest: URL;
  file: (name: string) => URL;
}

/** Resolves a relative baseUrl against the page, so `/wasm/btc-hrt/` works. */
function resolveBase(baseUrl: string | URL): URL {
  if (baseUrl instanceof URL || URL.canParse(baseUrl)) return new URL(baseUrl);
  const page: unknown = Reflect.get(globalThis, 'location');
  const href: unknown = isRecord(page) ? page.href : undefined;
  if (typeof href !== 'string') {
    throw new Error(
      `baseUrl ${baseUrl} is relative, and there is no page URL to resolve it against.`
    );
  }
  return new URL(baseUrl, href);
}

function locate(baseUrl: string | URL | undefined): Located {
  if (baseUrl === undefined) {
    const urls = assetUrls();
    return {
      manifest: urls.manifest,
      file: (name) => (name === assetNames.wasmExec ? urls.wasmExec : urls.wasm),
    };
  }
  const base = resolveBase(baseUrl);
  return { manifest: new URL(assetNames.manifest, base), file: (name) => new URL(name, base) };
}

/** Opens the module in a browser. */
export async function openBrowserModule(options: BrowserLoadOptions = {}): Promise<GoWasmModule> {
  const fetchFile = options.fetch ?? ((input, init) => fetch(input, init));
  const located = locate(options.baseUrl);
  const manifest = await loadManifest(located.manifest, fetchFile);
  await loadWasmExecScript(String(located.file(manifest.wasmExec.name)), {
    integrity: manifest.wasmExec.integrity,
  });
  return loadGoWasm({
    // fetch checks the digest itself and keeps streaming compile.
    source: fetchFile(located.file(manifest.wasm.name), { integrity: manifest.wasm.integrity }),
    namespace: options.namespace ?? DEFAULT_NAMESPACE,
    expectedGoVersion: manifest.goVersion,
    readyTimeoutMs: options.readyTimeoutMs ?? DEFAULT_READY_TIMEOUT_MS,
  });
}
