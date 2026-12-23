# @cteic/btc-hrt

Human-readable Bitcoin and Lightning. Paste a BOLT 11 invoice or a raw transaction, get one plain-English headline and typed data:

```ts
import { explain, unixSeconds } from '@cteic/btc-hrt';

const result = await explain('lnbc2500u1pvjluez...', { nowUnix: unixSeconds(Date.now()) });
result.headline; // 'Pay 250,000 sats to 03e715...d9ad for "1 cup coffee". Expired 1 Jun 2017.'
```

The decoder is Go (btcd and lnd's zpay32), compiled to WebAssembly and shipped in this package. You do not need Go installed.

## Install

`@cteic/btc-hrt` is not yet published to npm, so `pnpm add @cteic/btc-hrt` fails today. Until the first release, build the package from the repository: see Development below. After the first release:

```sh
pnpm add @cteic/btc-hrt
```

Node 24 or later for the Node entry point. Any browser with WebAssembly for the browser entry point.

## Entry points

| Import                     | Use it for                                                              |
| -------------------------- | ----------------------------------------------------------------------- |
| `@cteic/btc-hrt`           | Browsers and bundlers. Loads the module over `fetch`                    |
| `@cteic/btc-hrt/node`      | Node: tests, scripts, CLIs. Loads the module from disk                  |
| `@cteic/btc-hrt/assets`    | The asset URLs, for a bundler or a service worker                       |
| `@cteic/btc-hrt/wasm/*`    | The raw files: `btc-hrt.wasm`, `wasm_exec.js`, `go-wasm.json` and more  |
| `btc-hrt-assets` (command) | Copies the files into a folder a framework serves as-is, like `public/` |

Both entry points export the same API:

| Export                                        | What it is                                                                             |
| --------------------------------------------- | -------------------------------------------------------------------------------------- |
| `explain(input, { nowUnix, network? })`       | Decodes with the shared decoder. Loads the module on first call. Rejects `BtcHrtError` |
| `load()`                                      | Loads the shared decoder. Its `explain` is synchronous                                 |
| `close()`                                     | Stops the Go runtime and frees its memory. The next call loads it again                |
| `createBtcHrt(options)`                       | Another decoder, for example one loading from `baseUrl`                                |
| `ExplainResult`, `isExplainResult`            | The result union and its runtime guard                                                 |
| `ErrorCode`, `errorCodes`, `messageForCode`   | The stable codes and a title and help line for each                                    |
| `describeMsat`, `describeSats`, `parseAmount` | BigInt-only amount formatting                                                          |
| `unixSeconds(ms)`, `networks`, `isNetwork`    | Small helpers                                                                          |

`nowUnix` is required. The decoder judges invoice expiry and timestamp locktimes against your clock and never reads one itself, so a test passes a fixed time.

## Vite

```ts
import { createBtcHrt, unixSeconds } from '@cteic/btc-hrt';

const decoder = createBtcHrt(); // one per page, at module scope
const result = await decoder.explain(input, { nowUnix: unixSeconds(Date.now()) });
```

The package names its files with `new URL('../wasm/btc-hrt.wasm', import.meta.url)`. `vite build` copies them into `dist/assets` and rewrites the URLs. The pack test in this repo checks that with Vite 8 and runs the result in a browser.

In `vite dev`, dependency pre-bundling moves the code away from its files. Exclude the package:

```ts
// vite.config.ts
export default defineConfig({ optimizeDeps: { exclude: ['@cteic/btc-hrt'] } });
```

## Next.js, including OpenNext on Cloudflare

Copy the files into `public/` at build time and load them from there:

```jsonc
// package.json
"scripts": {
  "prebuild": "btc-hrt-assets copy public/wasm/btc-hrt",
  "predev": "btc-hrt-assets copy public/wasm/btc-hrt"
}
```

```ts
'use client';

import { createBtcHrt, unixSeconds } from '@cteic/btc-hrt';

export const decoder = createBtcHrt({ baseUrl: '/wasm/btc-hrt/' });
// In a component or event handler:
const result = await decoder.explain(input, { nowUnix: unixSeconds(Date.now()) });
```

Add `public/wasm/btc-hrt/` to `.gitignore`. On Cloudflare, OpenNext serves `public/` as static assets. The module is 10.8 MB. Cloudflare documents a 25 MiB limit per static asset; check it for your plan. Call the decoder from client code only: it loads `wasm_exec.js` with a script tag.

## Node

```ts
import { close, explain } from '@cteic/btc-hrt/node';

const result = await explain(rawTxHex, { nowUnix: 1_764_000_000, network: 'signet' });
await close(); // lets the process exit
```

The Node entry reads the module and `wasm_exec.js` from the package, checks both against the manifest's sha384 digests, and needs no Go toolchain.

## Errors

Every failure is a `BtcHrtError` with a stable `code`. Branch on the code; show `title` and `help` to a person; log `detail`, the decoder's own words.

```ts
try {
  await explain(input, { nowUnix });
} catch (error) {
  if (error instanceof BtcHrtError && error.code === 'invalid_invoice') showHint(error.help);
}
```

| Code              | When                                                                              |
| ----------------- | --------------------------------------------------------------------------------- |
| `empty_input`     | Nothing but whitespace                                                            |
| `unrecognised`    | Not an invoice or transaction hex. `detail` says what it looks like instead       |
| `input_too_long`  | More than 800,000 bytes after trimming. Nothing is decoded                        |
| `invalid_invoice` | An invoice prefix that fails BOLT 11 decoding or its signature check              |
| `invalid_tx`      | Hex that is not a well-formed transaction                                         |
| `unknown_network` | A `network` other than mainnet, testnet, signet or regtest                        |
| `missing_now`     | `nowUnix` is -62135596800, which is Go's zero time                                |
| `bad_argument`    | `nowUnix` is not a whole number, or `input` is not a string                       |
| `not_hex`         | Reserved. Explain checks hex before parsing, so it does not return this today     |
| `out_of_range`    | A number the decoder refuses to round into a JavaScript number                    |
| `internal`        | The Go side recovered from a panic, or returned a code this version does not know |
| `not_found`       | The module does not export `explain`: module and package out of step              |
| `bad_result`      | The result failed `isExplainResult`: module and package out of step               |
| `closed`          | A `load()`ed decoder used after `close()`                                         |
| `load_failed`     | Fetching, verifying or starting the module failed                                 |

## Amounts

Amounts cross the boundary as decimal strings, because an msat amount can exceed `Number.MAX_SAFE_INTEGER`. Never pass them to `Number`.

```ts
describeMsat('967878534'); // { sats: '967,878 sats + 534 msat', btc: '0.00967878534 BTC' }
parseAmount(output.value_sats); // bigint
```

## Size and cold-load cost

| Measure             | Bytes      |
| ------------------- | ---------- |
| `btc-hrt.wasm`, raw | 10,759,793 |
| gzip -9             | 3,221,770  |
| brotli -q 11        | 2,499,056  |
| `wasm_exec.js`, raw | 16,992     |

A cold load costs the download, then compile, then Go's start-up:

- Download: serve the module with brotli or gzip. At 2.5 MB brotli, a 10 Mbit/s connection takes about 2 seconds. Uncompressed, it takes about 9.
- Compile and start: 123 ms to ready on a desktop (Apple silicon, Chromium, loopback server). Phones are slower. That number is unmeasured here.
- Memory: the Go runtime holds its heap until `close()`.

`load()` resolves with `timing.compileMs`, `timing.readyMs` and `timing.totalMs`. Report `totalMs` as time to ready. Load the decoder when the page that needs it mounts, not on every page.

`size-budget.json` fails the build if any of the three sizes grows more than 2%.

Most of the size is not the decoder. lnd's `zpay32` imports `lnwire`, which pulls in `input`, `keychain`, btcwallet and neutrino, none of which an invoice decode runs. Cutting that edge means a trimmed BOLT 11 parser, a rewrite this package has not started.

## Security

- Every value from WebAssembly is untrusted. `isExplainResult` checks every field before it gets a type; extra fields pass, so a newer module does not break an older page.
- Both files are checked against sha384 digests from the manifest: the module through `fetch`'s `integrity` option, `wasm_exec.js` with a script tag's `integrity`.
- A page with a Content Security Policy needs `script-src 'self' 'wasm-unsafe-eval'`.

## Licences

The package is MIT. `btc-hrt.wasm` links the Go runtime and third-party Go modules, and `wasm_exec.js` is BSD-3-Clause from the Go project. `wasm/THIRD_PARTY_LICENSES.txt` carries every licence text; keep it next to the files when you copy them. `btc-hrt-assets copy` does.

## Development

```sh
pnpm install
pnpm wasm           # builds wasm/ with the go on PATH
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build
pnpm size           # the size budget
pnpm test:pack      # packs, installs into a scratch project, decodes, bundles with Vite
```

`src/contract.test.ts` reads `internal/wasmcall/testdata/contract.json`, which the Go test `TestContract` writes from the Go result structs. Change a Go result field and both suites fail until the golden file and `src/result.ts` agree.
