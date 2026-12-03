/**
 * Money formatting with BigInt only. A float cannot hold 0.1 BTC in msat exactly, and an
 * msat amount can exceed Number.MAX_SAFE_INTEGER, so no amount here becomes a number.
 */
import { isIntegerString } from './result.ts';

export const MSAT_PER_SAT = 1000n;
export const SATS_PER_BTC = 100_000_000n;
const SAT_DECIMALS = 8;
const MSAT_DECIMALS = 11;

export interface AmountDisplay {
  /** The amount in sats, with any msat remainder: "967,878 sats + 534 msat". */
  sats: string;
  /** The same amount in BTC, exact: "0.00967878534 BTC". */
  btc: string;
}

/**
 * Parses a decimal amount string from a result into a BigInt. Throws a RangeError on
 * anything that is not a plain base-10 integer, such as "1e3", "0x10" or " 5".
 */
export function parseAmount(value: string): bigint {
  if (!isIntegerString(value))
    throw new RangeError(`Not a decimal integer: ${JSON.stringify(value)}`);
  return BigInt(value);
}

/** Puts a comma between each group of three digits: "2500000" becomes "2,500,000". */
export function groupDigits(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
}

/** Formats a whole number with digit grouping, keeping a leading minus. */
export function formatInteger(value: bigint): string {
  const sign = value < 0n ? '-' : '';
  const magnitude = value < 0n ? -value : value;
  return `${sign}${groupDigits(magnitude.toString())}`;
}

/**
 * Divides by 10^decimals and prints the exact decimal, with trailing zeros dropped:
 * toDecimal(250000n, 8) is "0.0025".
 */
export function toDecimal(value: bigint, decimals: number): string {
  const sign = value < 0n ? '-' : '';
  const magnitude = value < 0n ? -value : value;
  const scale = 10n ** BigInt(decimals);
  const whole = magnitude / scale;
  const fraction = (magnitude % scale).toString().padStart(decimals, '0').replace(/0+$/, '');
  const fractionPart = fraction === '' ? '' : `.${fraction}`;
  return `${sign}${groupDigits(whole.toString())}${fractionPart}`;
}

function satsNoun(sats: bigint): string {
  return sats === 1n || sats === -1n ? 'sat' : 'sats';
}

/** Describes an amount in whole sats, such as a transaction output's value_sats. */
export function describeSats(sats: string): AmountDisplay {
  const value = parseAmount(sats);
  return {
    sats: `${formatInteger(value)} ${satsNoun(value)}`,
    btc: `${toDecimal(value, SAT_DECIMALS)} BTC`,
  };
}

/** Describes an amount in millisatoshis, such as an invoice's amount_msat. */
export function describeMsat(msat: string): AmountDisplay {
  const value = parseAmount(msat);
  const sats = value / MSAT_PER_SAT;
  const remainder = value % MSAT_PER_SAT;
  const satsText = `${formatInteger(sats)} ${satsNoun(sats)}`;
  return {
    sats: remainder === 0n ? satsText : `${satsText} + ${formatInteger(remainder)} msat`,
    btc: `${toDecimal(value, MSAT_DECIMALS)} BTC`,
  };
}
