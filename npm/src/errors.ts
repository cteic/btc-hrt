/**
 * The stable error codes a decode can fail with, and words a person can act on for each.
 * Branch on `code`, never on message text. `detail` keeps the decoder's own message,
 * because it names the exact fault.
 */
import { GoCallError, isOneOf, type Guard } from '@cteic/go-wasm';

/**
 * Codes the Go side returns. They match internal/wasmcall's Code constants, in the same
 * order, and the contract test checks that.
 */
export const goErrorCodes = [
  'empty_input',
  'unrecognised',
  'input_too_long',
  'missing_now',
  'invalid_invoice',
  'unknown_network',
  'not_hex',
  'invalid_tx',
  'bad_argument',
  'out_of_range',
  'internal',
] as const;

/** Codes the loader returns for a call that never reached Go, or whose result failed the guard. */
export const loaderErrorCodes = ['not_found', 'bad_result', 'closed'] as const;

/** This package's own code: the module could not be fetched, verified or started. */
export const packageErrorCodes = ['load_failed'] as const;

export const errorCodes = [...goErrorCodes, ...loaderErrorCodes, ...packageErrorCodes] as const;

export type ErrorCode = (typeof errorCodes)[number];

export const isErrorCode: Guard<ErrorCode> = isOneOf(errorCodes);

export interface ErrorMessage {
  title: string;
  help: string;
}

const messages: Record<ErrorCode, ErrorMessage> = {
  empty_input: {
    title: 'Nothing to decode',
    help: 'Paste a BOLT 11 invoice (it starts with lnbc, lntb, lntbs or lnbcrt) or a raw transaction in hex.',
  },
  unrecognised: {
    title: 'Not an invoice or a transaction',
    help: 'Only BOLT 11 invoices and raw transaction hex are supported. Addresses, BOLT 12 offers and LNURLs are not.',
  },
  input_too_long: {
    title: 'Too long to decode',
    help: 'The decoder reads up to 800,000 characters: a 400 kB transaction in hex. Check that only one invoice or transaction was pasted.',
  },
  missing_now: {
    title: 'The caller did not pass the time',
    help: 'This is a bug in the calling code: pass the current time as nowUnix to check invoice expiry.',
  },
  invalid_invoice: {
    title: 'Invalid Lightning invoice',
    help: 'The prefix looks like an invoice, but it failed BOLT 11 decoding or its signature check. Check it was copied in full.',
  },
  unknown_network: {
    title: 'Unknown network',
    help: 'Pick mainnet, testnet, signet or regtest for the address format.',
  },
  not_hex: {
    title: 'Not valid hex',
    help: 'A raw transaction is hex: the characters 0 to 9 and a to f, in pairs.',
  },
  invalid_tx: {
    title: 'Invalid transaction',
    help: 'The hex is not a complete, well-formed Bitcoin transaction. It may be cut short.',
  },
  bad_argument: {
    title: 'The decoder was called wrongly',
    help: 'This is a bug in the calling code, not in the input.',
  },
  out_of_range: {
    title: 'A number is too large to show',
    help: 'The decoded data holds a number JavaScript cannot represent exactly, so the decoder refuses to round it.',
  },
  internal: {
    title: 'The decoder hit an internal error',
    help: 'The Go module recovered from a crash. Try again, and report the input if it repeats.',
  },
  not_found: {
    title: 'The decoder is missing a function',
    help: 'The WebAssembly module does not export explain. The module and this package are out of step: reinstall the package.',
  },
  bad_result: {
    title: 'The decoder returned data that failed its type check',
    help: 'The module and this package are out of step. Serve the module files from the same package version.',
  },
  closed: {
    title: 'The decoder has shut down',
    help: 'Call explain again to load a fresh decoder.',
  },
  load_failed: {
    title: 'The decoder could not start',
    help: 'Fetching, verifying or starting the WebAssembly module failed. Check that its files are served from the configured URL.',
  },
};

/** Words for a code. An unknown code, from a newer module, gets the internal error's words. */
export function messageForCode(code: string): ErrorMessage {
  return isErrorCode(code) ? messages[code] : messages.internal;
}

/** Every failure of a decode. `code` is stable; `detail` is the decoder's own message. */
export class BtcHrtError extends Error {
  override name = 'BtcHrtError';
  readonly code: ErrorCode;
  readonly detail: string;
  readonly title: string;
  readonly help: string;

  constructor(code: ErrorCode, detail: string, options?: ErrorOptions) {
    super(`${code}: ${detail}`, options);
    this.code = code;
    this.detail = detail;
    const message = messageForCode(code);
    this.title = message.title;
    this.help = message.help;
  }
}

/**
 * Turns anything a call threw into a BtcHrtError. A code this version does not know becomes
 * `internal`, with the unknown code kept in `detail`.
 */
export function toCallError(error: unknown): BtcHrtError {
  if (error instanceof BtcHrtError) return error;
  if (error instanceof GoCallError) {
    if (isErrorCode(error.code)) return new BtcHrtError(error.code, error.detail, { cause: error });
    return new BtcHrtError('internal', `${error.code}: ${error.detail}`, { cause: error });
  }
  const detail = error instanceof Error ? error.message : String(error);
  return new BtcHrtError('internal', detail, { cause: error });
}

/** Turns anything a load threw into a `load_failed` BtcHrtError. */
export function toLoadError(error: unknown): BtcHrtError {
  if (error instanceof BtcHrtError) return error;
  const detail = error instanceof Error ? error.message : String(error);
  return new BtcHrtError('load_failed', detail, { cause: error });
}
