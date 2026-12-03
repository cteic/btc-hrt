/**
 * The decoder core with a fake module: load-once sharing, close, and the codes a real
 * module never returns.
 */
import { describe, expect, it } from 'vitest';

import { GoCallError, GoExitError, type GoWasmModule, type Guard } from '@cteic/go-wasm';

import { createDecoder, unixSeconds } from './decoder.ts';
import { BtcHrtError, errorCodes, messageForCode } from './errors.ts';

const NOW = 1_764_000_000;

const invoiceValue = {
  kind: 'invoice',
  headline: 'Pay 1 sat.',
  invoice: {
    network: 'mainnet',
    description: 'x',
    payment_hash: 'ab'.repeat(32),
    payee: '02' + 'cd'.repeat(32),
    created_at: '2017-06-01T10:57:38Z',
    expiry_seconds: 3600,
    expires_at: '2017-06-01T11:57:38Z',
    expired: true,
    min_final_cltv_delta: 18,
    route_hints: 0,
    blinded_paths: 0,
    features: [],
  },
};

interface FakeOptions {
  call?: (name: string, args: readonly unknown[]) => unknown;
}

function fakeModule(
  options: FakeOptions = {}
): GoWasmModule & { closed: number; calls: unknown[][] } {
  const calls: unknown[][] = [];
  const state = { closed: 0, calls };
  return {
    goVersion: 'go1.27.4',
    timing: { compileMs: 1, readyMs: 1, totalMs: 2 },
    get closed() {
      return state.closed;
    },
    calls: state.calls,
    call<T>(name: string, args: readonly unknown[], guard: Guard<T>): T {
      state.calls.push([name, ...args]);
      const value = options.call === undefined ? invoiceValue : options.call(name, args);
      if (!guard(value))
        throw new GoCallError('bad_result', `${name} returned a value its guard rejected.`);
      return value;
    },
    close() {
      state.closed += 1;
      return Promise.resolve();
    },
  };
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

describe('createDecoder', () => {
  it('opens the module once for concurrent calls', async () => {
    let opens = 0;
    const module = fakeModule();
    const decoder = createDecoder(() => {
      opens += 1;
      return Promise.resolve(module);
    });
    await Promise.all([
      decoder.explain('a', { nowUnix: NOW }),
      decoder.explain('b', { nowUnix: NOW }),
      decoder.load(),
    ]);
    expect(opens).toBe(1);
    expect(module.calls).toEqual([
      ['explain', 'a', { nowUnix: NOW }],
      ['explain', 'b', { nowUnix: NOW }],
    ]);
  });

  it('passes the network only when set', async () => {
    const module = fakeModule();
    const decoder = createDecoder(() => Promise.resolve(module));
    await decoder.explain('a', { nowUnix: NOW, network: 'signet' });
    expect(module.calls[0]).toEqual(['explain', 'a', { nowUnix: NOW, network: 'signet' }]);
  });

  it('closes the module and opens a fresh one on the next call', async () => {
    const modules = [fakeModule(), fakeModule()];
    let next = 0;
    const decoder = createDecoder(() => Promise.resolve(modules[next++] ?? fakeModule()));
    await decoder.load();
    await decoder.close();
    await decoder.close();
    expect(modules[0]?.closed).toBe(1);
    await decoder.load();
    expect(next).toBe(2);
  });

  it('turns a failed load into load_failed and retries on the next call', async () => {
    let attempt = 0;
    const decoder = createDecoder(() => {
      attempt += 1;
      return attempt === 1
        ? Promise.reject(new GoExitError('The Go program exited before it called ready.'))
        : Promise.resolve(fakeModule());
    });
    const error = await caught(decoder.load());
    expect(error.code).toBe('load_failed');
    expect(error.cause).toBeInstanceOf(GoExitError);
    await expect(decoder.load()).resolves.toMatchObject({ goVersion: 'go1.27.4' });
  });

  it('close after a failed load does not throw', async () => {
    const decoder = createDecoder(() => Promise.reject(new Error('offline')));
    await caught(decoder.load());
    await expect(decoder.close()).resolves.toBeUndefined();
  });

  it.each([
    ['not_found', new GoCallError('not_found', 'The Go side registered no function explain.')],
    ['bad_result', new GoCallError('bad_result', 'explain returned a string, not {ok, value}.')],
    ['closed', new GoCallError('closed', 'The module is closed.')],
    ['out_of_range', new GoCallError('out_of_range', 'number out of range for JavaScript')],
    ['not_hex', new GoCallError('not_hex', 'transaction is not valid hex')],
    ['internal', new GoCallError('internal', 'panic: kaboom')],
  ])('maps the %s code', async (code, thrown) => {
    const decoder = createDecoder(() =>
      Promise.resolve(
        fakeModule({
          call: () => {
            throw thrown;
          },
        })
      )
    );
    const error = await caught(decoder.explain('x', { nowUnix: NOW }));
    expect(error.code).toBe(code);
    expect(error.detail).toBe(thrown.detail);
    expect(error.message).toBe(`${code}: ${thrown.detail}`);
  });

  it('maps a code from a newer module to internal and keeps it in detail', async () => {
    const decoder = createDecoder(() =>
      Promise.resolve(
        fakeModule({
          call: () => {
            throw new GoCallError('rate_limited', 'slow down');
          },
        })
      )
    );
    const error = await caught(decoder.explain('x', { nowUnix: NOW }));
    expect(error.code).toBe('internal');
    expect(error.detail).toBe('rate_limited: slow down');
  });

  it('turns a guard rejection into bad_result', async () => {
    const decoder = createDecoder(() =>
      Promise.resolve(fakeModule({ call: () => ({ kind: 'invoice', headline: 'x' }) }))
    );
    expect((await caught(decoder.explain('x', { nowUnix: NOW }))).code).toBe('bad_result');
  });

  it.each([Number.NaN, 1.5, 2 ** 53, Infinity])(
    'refuses nowUnix %s before Go runs',
    async (nowUnix) => {
      const module = fakeModule();
      const decoder = createDecoder(() => Promise.resolve(module));
      expect((await caught(decoder.explain('x', { nowUnix }))).code).toBe('bad_argument');
      expect(module.calls).toEqual([]);
    }
  );

  it('turns a plain thrown value into internal', async () => {
    const decoder = createDecoder(() =>
      Promise.resolve(
        fakeModule({
          call: () => {
            throw new TypeError('boom');
          },
        })
      )
    );
    expect((await caught(decoder.explain('x', { nowUnix: NOW }))).code).toBe('internal');
  });
});

describe('error messages', () => {
  it.each(errorCodes.map((code) => [code]))('%s has a title and help', (code) => {
    const message = messageForCode(code);
    expect(message.title).not.toBe('');
    expect(message.help).not.toBe('');
  });

  it('gives an unknown code the internal words', () => {
    expect(messageForCode('nope')).toEqual(messageForCode('internal'));
  });
});

describe('unixSeconds', () => {
  it('floors milliseconds to whole seconds', () => {
    expect(unixSeconds(1_764_000_000_999)).toBe(1_764_000_000);
  });
});
