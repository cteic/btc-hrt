/**
 * The browser loader, run in Node: a fake fetch serves the real built files, and the Node
 * entry point has already defined globalThis.Go, so loadWasmExecScript returns at once.
 */
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

import { assetUrls } from './assets.ts';
import { createBtcHrt } from './index.ts';
import { assetDir, close as closeNode, load as loadNode } from './node.ts';

const NOW = 1_764_000_000;
const coffee =
  'lnbc25m1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q5sqqqqqqqqqqqqqqqqsgq2a25dxl5hrntdtn6zvydt7d66hyzsyhqs4wdynavys42xgl6sgx9c4g7me86a27t07mdtfry458rtjr0v92cnmswpsjscgt2vcse3sgpz3uapa';

const requested: string[] = [];

/** Serves files from the package's wasm/ folder for any URL whose last segment matches. */
async function fakeFetch(input: RequestInfo | URL): Promise<Response> {
  const url = input instanceof Request ? input.url : String(input);
  requested.push(url);
  const name = url.slice(url.lastIndexOf('/') + 1);
  try {
    const body = await readFile(join(assetDir(), name));
    const type = name.endsWith('.wasm') ? 'application/wasm' : 'application/json';
    return new Response(body, { headers: { 'content-type': type } });
  } catch {
    return new Response('not found', { status: 404 });
  }
}

beforeAll(async () => {
  // Defines globalThis.Go from the shipped wasm_exec.js.
  await loadNode();
  await closeNode();
});

afterAll(async () => {
  await closeNode();
});

describe('createBtcHrt in a browser', () => {
  it('loads from a baseUrl, manifest first', async () => {
    requested.length = 0;
    const decoder = createBtcHrt({
      baseUrl: 'https://example.test/wasm/btc-hrt/',
      fetch: fakeFetch,
      namespace: 'btcHrtBrowser',
    });
    const result = await decoder.explain(coffee, { nowUnix: NOW });
    expect(result.kind).toBe('invoice');
    expect(requested).toEqual([
      'https://example.test/wasm/btc-hrt/go-wasm.json',
      'https://example.test/wasm/btc-hrt/btc-hrt.wasm',
    ]);
    await decoder.close();
  });

  it('defaults to the package asset URLs', async () => {
    requested.length = 0;
    const decoder = createBtcHrt({ fetch: fakeFetch, namespace: 'btcHrtDefault' });
    await decoder.load();
    expect(requested).toEqual([String(assetUrls().manifest), String(assetUrls().wasm)]);
    await decoder.close();
  });

  it('fails with load_failed when the manifest is missing', async () => {
    const decoder = createBtcHrt({
      baseUrl: 'https://example.test/missing/',
      fetch: () => Promise.resolve(new Response('', { status: 404 })),
      namespace: 'btcHrtMissing',
    });
    await expect(decoder.load()).rejects.toMatchObject({ code: 'load_failed' });
  });
});

describe('a relative baseUrl', () => {
  it('needs a page URL to resolve against', async () => {
    const decoder = createBtcHrt({ baseUrl: '/wasm/btc-hrt/', fetch: fakeFetch });
    const error: unknown = await decoder.load().catch((reason: unknown) => reason);
    expect(error).toMatchObject({ code: 'load_failed' });
    expect(String(error)).toContain('relative');
  });
});

describe('the page decoder', () => {
  it('loads from the package URLs, which a bundler rewrites, and closes cleanly', async () => {
    const { close, explain } = await import('./index.ts');
    // Node's fetch cannot read file: URLs, so outside a bundler the load fails cleanly.
    const error: unknown = await explain(coffee, { nowUnix: NOW }).catch(
      (reason: unknown) => reason
    );
    expect(error).toMatchObject({ code: 'load_failed' });
    await expect(close()).resolves.toBeUndefined();
  });
});
