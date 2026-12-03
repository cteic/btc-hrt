import { describe, expect, it } from 'vitest';

import {
  describeMsat,
  describeSats,
  formatInteger,
  groupDigits,
  parseAmount,
  toDecimal,
} from './amount.ts';

describe('amounts', () => {
  it('groups digits in threes', () => {
    expect(groupDigits('2500000')).toBe('2,500,000');
    expect(groupDigits('999')).toBe('999');
  });

  it('formats negative integers', () => {
    expect(formatInteger(-1234567n)).toBe('-1,234,567');
  });

  it('prints an exact decimal without trailing zeros', () => {
    expect(toDecimal(250_000n, 8)).toBe('0.0025');
    expect(toDecimal(100_000_000n, 8)).toBe('1');
    expect(toDecimal(-1n, 8)).toBe('-0.00000001');
  });

  it('keeps a uint64 msat amount exact, past Number.MAX_SAFE_INTEGER', () => {
    expect(describeMsat('18446744073709551615')).toEqual({
      sats: '18,446,744,073,709,551 sats + 615 msat',
      btc: '184,467,440.73709551615 BTC',
    });
  });

  it('uses the singular for one sat', () => {
    expect(describeSats('1')).toEqual({ sats: '1 sat', btc: '0.00000001 BTC' });
    expect(describeMsat('1000').sats).toBe('1 sat');
  });

  it('describes a negative output value', () => {
    expect(describeSats('-5')).toEqual({ sats: '-5 sats', btc: '-0.00000005 BTC' });
  });

  it.each(['1e3', '0x10', ' 5', '5.0', '', 'NaN'])('parseAmount refuses %j', (value) => {
    expect(() => parseAmount(value)).toThrow(RangeError);
  });

  it('parseAmount returns a BigInt', () => {
    expect(parseAmount('9007199254740993')).toBe(9_007_199_254_740_993n);
  });
});
