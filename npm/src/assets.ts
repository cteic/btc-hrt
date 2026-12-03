/**
 * Where the WebAssembly files sit inside this package. Each URL is a literal
 * `new URL('...', import.meta.url)`, the form Vite, webpack and Turbopack recognise, so a
 * bundler copies the file and rewrites the URL. A framework that serves files from
 * `public/` instead runs `btc-hrt-assets copy <dir>` and passes `baseUrl`.
 */

/** File names of the assets, as the manifest records them. */
export const assetNames = {
  wasm: 'btc-hrt.wasm',
  wasmExec: 'wasm_exec.js',
  manifest: 'go-wasm.json',
  sizes: 'sizes.json',
  licenses: 'THIRD_PARTY_LICENSES.txt',
} as const;

export interface AssetUrls {
  /** The Go program, compiled with GOOS=js GOARCH=wasm. */
  wasm: URL;
  /** The Go runtime glue from the same Go release, BSD-3-Clause. */
  wasmExec: URL;
  /** go-wasm-build's manifest: Go version, sizes and sha384 digests. */
  manifest: URL;
}

/** The package's own asset URLs. */
export function assetUrls(): AssetUrls {
  return {
    wasm: new URL('../wasm/btc-hrt.wasm', import.meta.url),
    wasmExec: new URL('../wasm/wasm_exec.js', import.meta.url),
    manifest: new URL('../wasm/go-wasm.json', import.meta.url),
  };
}
