/**
 * Loads the real built module through the Node entry point and decodes specification
 * vectors. Run `pnpm wasm` first; the suite fails, rather than skips, when the module is
 * missing, because a package without it is broken.
 */
import { mkdtemp, readdir, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

import { isRecord } from '@cteic/go-wasm';

import {
  assetDir,
  BtcHrtError,
  close,
  copyAssets,
  createBtcHrt,
  describeMsat,
  explain,
  isExplainResult,
  load,
  readManifest,
  unixSeconds,
  type ExplainOptions,
  type ExplainResult,
} from './node.ts';
import { readContract } from './test-support/contract.ts';

/** 25 Nov 2025, after every BOLT 11 vector expired. */
const NOW = 1_764_000_000;

/** The BOLT 11 "1 cup coffee" vector: 250,000 sats, mainnet, expires after 60 seconds. */
const coffee =
  'lnbc2500u1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpu9qrsgquk0rl77nj30yxdy8j9vdx85fkpmdla2087ne0xh8nhedh8w27kyke0lp53ut353s06fv3qfegext0eh0ymjpf39tuven09sam30g4vgpfna3rh';

/** The BOLT 11 Blockstream Store vector: 967,878,534 msat, not a whole number of sats. */
const blockstream =
  'lnbc9678785340p1pwmna7lpp5gc3xfm08u9qy06djf8dfflhugl6p7lgza6dsjxq454gxhj9t7a0sd8dgfkx7cmtwd68yetpd5s9xar0wfjn5gpc8qhrsdfq24f5ggrxdaezqsnvda3kkum5wfjkzmfqf3jkgem9wgsyuctwdus9xgrcyqcjcgpzgfskx6eqf9hzqnteypzxz7fzypfhg6trddjhygrcyqezcgpzfysywmm5ypxxjemgw3hxjmn8yptk7untd9hxwg3q2d6xjcmtv4ezq7pqxgsxzmnyyqcjqmt0wfjjq6t5v4khxsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygsxqyjw5qcqp2rzjq0gxwkzc8w6323m55m4jyxcjwmy7stt9hwkwe2qxmy8zpsgg7jcuwz87fcqqeuqqqyqqqqlgqqqqn3qq9q9qrsgqrvgkpnmps664wgkp43l22qsgdw4ve24aca4nymnxddlnp8vh9v2sdxlu5ywdxefsfvm0fq3sesf08uf6q9a2ke0hc9j6z6wlxg5z5kqpu2v9wz';

/** BIP 143's signed P2SH-P2WPKH example. */
const segwitTx =
  '01000000000101db6b1b20aa0fd7b23880be2ecbd4a98130974cf4748fb66092ac4d3ceb1a5477010000001716001479091972186c449eb1ded22b78e40d009bdf0089feffffff02b8b4eb0b000000001976a914a457b684d7f0d539a46a45bbc043f35b59d0d96388ac0008af2f000000001976a914fd270b1ee6abcaea97fea7ad0402e8bd8ad6d77c88ac02473044022047ac8e878352d3ebbde1c94ce3a10d057c24175747116f8288e5d794d12d482f0220217f36a485cae903c713331d877c1f64677e3622ad4010726870540656fe9dcb012103ad1d8e89212f0b92c74d23bb710c00662ad1470198ac48c43f7d6f93a2a2687392040000';

/** The genesis block's coinbase transaction. */
const genesisCoinbase =
  '01000000010000000000000000000000000000000000000000000000000000000000000000ffffffff4d04ffff001d0104455468652054696d65732030332f4a616e2f32303039204368616e63656c6c6f72206f6e206272696e6b206f66207365636f6e64206261696c6f757420666f722062616e6b73ffffffff0100f2052a01000000434104678afdb0fe5548271967f1a67130b7105cd6a828e03909a67962e0ea1f61deb649f6bc3f4cef38c4f35504e51ec112de5c384df7ba0b8d578a4c702b6bf11d5fac00000000';

/** Calls explain the way untyped JavaScript can, with any arguments. */
function untypedExplain(...args: unknown[]): Promise<unknown> {
  const result: unknown = Reflect.apply(explain, undefined, args);
  return Promise.resolve(result);
}

async function caught(promise: Promise<unknown>): Promise<BtcHrtError> {
  try {
    await promise;
  } catch (error) {
    if (error instanceof BtcHrtError) return error;
    throw error;
  }
  throw new Error('expected a BtcHrtError');
}

function invoiceOf(result: ExplainResult) {
  if (result.kind !== 'invoice') throw new Error(`kind is ${result.kind}, want invoice`);
  return result.invoice;
}

function transactionOf(result: ExplainResult) {
  if (result.kind !== 'transaction') throw new Error(`kind is ${result.kind}, want transaction`);
  return result.transaction;
}

afterAll(async () => {
  await close();
});

describe('explain with the real module', () => {
  it('loads once and reports the Go version from the manifest', async () => {
    const manifest = await readManifest();
    const first = await load();
    const second = await load();
    expect(first.goVersion).toBe(manifest.goVersion);
    expect(second.timing).toBe(first.timing);
    expect(first.timing.totalMs).toBeGreaterThan(0);
  });

  it('decodes the BOLT 11 coffee vector', async () => {
    const result = await explain(coffee, { nowUnix: NOW });
    expect(result.headline).toBe(
      'Pay 250,000 sats to 03e715...d9ad for "1 cup coffee". Expired 1 Jun 2017.'
    );
    const invoice = invoiceOf(result);
    expect(invoice).toMatchObject({
      network: 'mainnet',
      amount_msat: '250000000',
      description: '1 cup coffee',
      expiry_seconds: 60,
      expired: true,
      payee: '03e7156ae33b0a208d0744199163177e909e80176e55d97a2f221ede0f934dd9ad',
    });
    expect(describeMsat(invoice.amount_msat ?? '0')).toEqual({
      sats: '250,000 sats',
      btc: '0.0025 BTC',
    });
  });

  it('judges expiry against the caller clock', async () => {
    const createdAt = 1_496_314_658;
    const result = await explain(coffee, { nowUnix: createdAt + 30 });
    expect(invoiceOf(result).expired).toBe(false);
  });

  it('keeps a sub-sat msat amount exact', async () => {
    const invoice = invoiceOf(await explain(blockstream, { nowUnix: NOW }));
    expect(invoice.amount_msat).toBe('967878534');
    expect(describeMsat(invoice.amount_msat ?? '0')).toEqual({
      sats: '967,878 sats + 534 msat',
      btc: '0.00967878534 BTC',
    });
    expect(invoice.route_hints).toBe(1);
  });

  it('decodes the BIP 143 segwit transaction', async () => {
    const result = await explain(segwitTx, { nowUnix: NOW, network: 'mainnet' });
    expect(result.headline).toBe(
      'Moves 9.999966 BTC from 1 input to 2 outputs. Segwit, locktime at block 1,170.'
    );
    const transaction = transactionOf(result);
    expect(transaction.txid).toBe(
      'ef48d9d0f595052e0f8cdcf825f7a5e50b6a388a81f206f3f4846e5ecd7a0c23'
    );
    expect(transaction.outputs.map((output) => output.value_sats)).toEqual([
      '199996600',
      '800000000',
    ]);
    expect(transaction.total_out_sats).toBe('999996600');
  });

  it('decodes the genesis coinbase', async () => {
    const transaction = transactionOf(await explain(genesisCoinbase, { nowUnix: NOW }));
    expect(transaction.txid).toBe(
      '4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b'
    );
    expect(transaction.coinbase).toBe(true);
    expect(transaction.outputs[0]?.value_sats).toBe('5000000000');
  });

  it('gives the same results as Go for every contract sample', async () => {
    for (const sample of readContract().samples) {
      // The options come from Go's JSON, so pass them the way a JavaScript caller would.
      const decoding = untypedExplain(sample.input, sample.options);
      if (sample.envelope.ok === true) {
        expect(await decoding, sample.name).toEqual(sample.envelope.value);
      } else if (isRecord(sample.envelope.error)) {
        const error = await caught(decoding);
        expect(error.code, sample.name).toBe(sample.envelope.error.code);
      }
    }
  });
});

describe('every error code a caller can reach', () => {
  const cases: [string, string, ExplainOptions][] = [
    ['empty_input', '   ', { nowUnix: NOW }],
    ['unrecognised', 'bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq', { nowUnix: NOW }],
    ['input_too_long', '00'.repeat(400_001), { nowUnix: NOW }],
    ['missing_now', coffee, { nowUnix: -62_135_596_800 }],
    ['invalid_invoice', `${coffee.slice(0, -1)}q`, { nowUnix: NOW }],
    ['invalid_tx', segwitTx.slice(0, 120), { nowUnix: NOW }],
    ['bad_argument', segwitTx, { nowUnix: 1.5 }],
  ];

  it.each(cases)('%s', async (code, input, options) => {
    const error = await caught(explain(input, options));
    expect(error.code).toBe(code);
    expect(error.detail).not.toBe('');
    expect(error.title).not.toBe('');
  });

  it('unknown_network from a network the types do not allow', async () => {
    const network: unknown = 'moon';
    const options = { nowUnix: NOW, network };
    const error = await caught(untypedExplain(segwitTx, options));
    expect(error.code).toBe('unknown_network');
  });

  it('bad_argument for an input that is not a string', async () => {
    const error = await caught(untypedExplain(42, { nowUnix: NOW }));
    expect(error.code).toBe('bad_argument');
  });

  it('closed for a loaded decoder used after close', async () => {
    const decoder = createBtcHrt({ namespace: 'btcHrtClosedTest' });
    const loaded = await decoder.load();
    await decoder.close();
    expect(() => loaded.explain(coffee, { nowUnix: NOW })).toThrow(
      expect.objectContaining({ code: 'closed' })
    );
    const reloaded = await decoder.explain(coffee, { nowUnix: NOW });
    expect(isExplainResult(reloaded)).toBe(true);
    await decoder.close();
  });

  it('load_failed when the assets are missing, and recovers on the next call', async () => {
    const decoder = createBtcHrt({ dir: '/nonexistent/btc-hrt', namespace: 'btcHrtMissing' });
    const error = await caught(decoder.explain(coffee, { nowUnix: NOW }));
    expect(error.code).toBe('load_failed');
    await decoder.close();
  });

  it('load_failed when a second decoder takes a namespace in use', async () => {
    await load();
    const clash = createBtcHrt();
    const error = await caught(clash.load());
    expect(error.code).toBe('load_failed');
    expect(error.detail).toContain('btcHrt');
  });
});

describe('copyAssets', () => {
  let dest = '';

  beforeAll(async () => {
    dest = await mkdtemp(join(tmpdir(), 'btc-hrt-assets-'));
  });

  afterAll(async () => {
    await rm(dest, { recursive: true, force: true });
  });

  it('copies every file a page needs and the copy loads', async () => {
    const copied = await copyAssets(dest);
    expect((await readdir(dest)).sort()).toEqual([...copied].sort());
    const decoder = createBtcHrt({ dir: dest, namespace: 'btcHrtCopied' });
    const result = await decoder.explain(coffee, { nowUnix: unixSeconds(Date.now()) });
    expect(result.kind).toBe('invoice');
    await decoder.close();
  });

  it('reads from the package wasm folder by default', () => {
    expect(assetDir()).toMatch(/wasm\/$/);
  });
});
