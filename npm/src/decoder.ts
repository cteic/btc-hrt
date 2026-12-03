/**
 * The decoder: one Go module, loaded once on first use and shared by every call until
 * close(). Loading is the platform's job (browser or Node), passed in as `open`, so this
 * file runs anywhere and a test can pass a fake module.
 */
import { isSafeInteger, type GoWasmModule, type LoadTiming } from '@cteic/go-wasm';

import { BtcHrtError, toCallError, toLoadError } from './errors.ts';
import { isExplainResult, isNetwork, type ExplainResult, type Network } from './result.ts';

/** The global the Go side registers explain() on, unless a caller picks another. */
export const DEFAULT_NAMESPACE = 'btcHrt';

export interface ExplainOptions {
  /**
   * The caller's clock, in whole seconds since the Unix epoch. Go judges invoice expiry and
   * timestamp locktimes against it and never reads a clock itself. `unixSeconds(Date.now())`.
   */
  nowUnix: number;
  /** The address format for transaction outputs. Default: mainnet. Invoices carry their own. */
  network?: Network | undefined;
}

/** A loaded decoder. `explain` is synchronous: the module is already running. */
export interface LoadedDecoder {
  /** The Go release that built the module, for example `go1.27.4`. */
  readonly goVersion: string;
  /** How long the load took. Report `totalMs` as time to ready. */
  readonly timing: LoadTiming;
  /** Decodes one input. Throws a BtcHrtError. */
  explain: (input: string, options: ExplainOptions) => ExplainResult;
}

export interface Decoder {
  /** Loads the module on first use, decodes one input and resolves with the checked result. */
  explain: (input: string, options: ExplainOptions) => Promise<ExplainResult>;
  /** Loads the module, or returns the loaded one. Use it to warm up, or for synchronous calls. */
  load: () => Promise<LoadedDecoder>;
  /** Shuts the Go runtime down and frees its memory. The next call loads it again. */
  close: () => Promise<void>;
}

/** Opens one Go module. Called once until close(), or again after a failed load. */
export type OpenModule = () => Promise<GoWasmModule>;

/** Whole seconds since the Unix epoch, from a millisecond time such as `Date.now()`. */
export function unixSeconds(milliseconds: number): number {
  return Math.floor(milliseconds / 1000);
}

/** Checks options on this side, so a caller bug fails with bad_argument before Go runs. */
function goOptions(options: ExplainOptions): Record<string, unknown> {
  if (!isSafeInteger(options.nowUnix)) {
    throw new BtcHrtError(
      'bad_argument',
      `options.nowUnix must be a whole number of seconds, got ${String(options.nowUnix)}`
    );
  }
  if (options.network === undefined) return { nowUnix: options.nowUnix };
  if (!isNetwork(options.network)) {
    throw new BtcHrtError(
      'unknown_network',
      `unknown network ${JSON.stringify(options.network)}: want mainnet, testnet, signet or regtest`
    );
  }
  return { nowUnix: options.nowUnix, network: options.network };
}

function loaded(module: GoWasmModule): LoadedDecoder {
  return {
    goVersion: module.goVersion,
    timing: module.timing,
    explain(input, options) {
      if (typeof input !== 'string') {
        throw new BtcHrtError('bad_argument', `input must be a string, got ${typeof input}`);
      }
      try {
        return module.call('explain', [input, goOptions(options)], isExplainResult);
      } catch (error) {
        throw toCallError(error);
      }
    },
  };
}

/** Creates a decoder that loads its module with `open` on first use. */
export function createDecoder(open: OpenModule): Decoder {
  let current: Promise<GoWasmModule> | undefined;

  function moduleOnce(): Promise<GoWasmModule> {
    if (current !== undefined) return current;
    const opening = open().catch((error: unknown) => {
      // Forget a failed load, so the next call tries again.
      if (current === opening) current = undefined;
      throw toLoadError(error);
    });
    current = opening;
    return opening;
  }

  async function load(): Promise<LoadedDecoder> {
    return loaded(await moduleOnce());
  }

  return {
    load,
    async explain(input, options) {
      return (await load()).explain(input, options);
    },
    async close() {
      const closing = current;
      current = undefined;
      if (closing === undefined) return;
      try {
        await (await closing).close();
      } catch {
        // A failed load has nothing to close.
      }
    },
  };
}
