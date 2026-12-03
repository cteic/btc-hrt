import { describe, expect, it } from 'vitest';

import { isRecord } from '@cteic/go-wasm';

import { isExplainResult, isIntegerString, isInvoiceSummary, isNetwork } from './result.ts';
import { cloneJson, readContract } from './test-support/contract.ts';

function sample(kind: 'invoice' | 'transaction'): Record<string, unknown> {
  const found = readContract().samples.find(
    (item) =>
      item.envelope.ok === true &&
      isRecord(item.envelope.value) &&
      item.envelope.value.kind === kind
  );
  const copy = cloneJson(found?.envelope.value);
  if (!isRecord(copy)) throw new Error(`no ${kind} sample`);
  return copy;
}

function withInvoice(change: (invoice: Record<string, unknown>) => void): unknown {
  const value = sample('invoice');
  if (!isRecord(value.invoice)) throw new Error('no invoice');
  change(value.invoice);
  return value;
}

function withTransaction(change: (transaction: Record<string, unknown>) => void): unknown {
  const value = sample('transaction');
  if (!isRecord(value.transaction)) throw new Error('no transaction');
  change(value.transaction);
  return value;
}

describe('isExplainResult refuses hostile values', () => {
  const hostile: [string, unknown][] = [
    ['undefined', undefined],
    ['null', null],
    ['a string', 'invoice'],
    ['an array', [sample('invoice')]],
    ['an empty object', {}],
    ['an unknown kind', { ...sample('invoice'), kind: 'offer' }],
    ['a blank headline', { ...sample('invoice'), headline: '   ' }],
    ['a headline that is not a string', { ...sample('invoice'), headline: 1 }],
    ['an invoice that also carries a transaction', { ...sample('invoice'), transaction: {} }],
    ['a kind that does not match the summary', { ...sample('invoice'), kind: 'transaction' }],
    ['a summary under the wrong key', { kind: 'invoice', headline: 'x', invoice: undefined }],
    ['an amount as a number', withInvoice((invoice) => (invoice.amount_msat = 250_000_000))],
    ['an amount as a BigInt', withInvoice((invoice) => (invoice.amount_msat = 250_000_000n))],
    ['an amount in exponent form', withInvoice((invoice) => (invoice.amount_msat = '1e3'))],
    ['an amount with a leading zero', withInvoice((invoice) => (invoice.amount_msat = '0100'))],
    ['an amount with spaces', withInvoice((invoice) => (invoice.amount_msat = ' 100'))],
    ['an amount in hex', withInvoice((invoice) => (invoice.amount_msat = '0x10'))],
    ['a short payment hash', withInvoice((invoice) => (invoice.payment_hash = 'abcd'))],
    [
      'an upper-case payee',
      withInvoice((invoice) => {
        invoice.payee = String(invoice.payee).toUpperCase();
      }),
    ],
    [
      'a timestamp that is not a date',
      withInvoice((invoice) => (invoice.created_at = '2017-13-45T99')),
    ],
    ['a negative expiry', withInvoice((invoice) => (invoice.expiry_seconds = -1))],
    ['a fractional expiry', withInvoice((invoice) => (invoice.expiry_seconds = 1.5))],
    ['an expiry above 2^53', withInvoice((invoice) => (invoice.expiry_seconds = 2 ** 53))],
    ['NaN route hints', withInvoice((invoice) => (invoice.route_hints = Number.NaN))],
    ['Infinity blinded paths', withInvoice((invoice) => (invoice.blinded_paths = Infinity))],
    ['features that are not an array', withInvoice((invoice) => (invoice.features = {}))],
    ['a malformed feature', withInvoice((invoice) => (invoice.features = [{ bit: '8' }]))],
    [
      'both description and description_hash',
      withInvoice((invoice) => (invoice.description_hash = 'ab'.repeat(32))),
    ],
    [
      'neither description nor description_hash',
      withInvoice((invoice) => Reflect.deleteProperty(invoice, 'description')),
    ],
    ['an expired flag as a string', withInvoice((invoice) => (invoice.expired = 'false'))],
    [
      'an unknown lock status',
      withTransaction((transaction) => (transaction.locktime_status = 'soon')),
    ],
    [
      'odd-length script hex',
      withTransaction(
        (transaction) =>
          (transaction.outputs = [{ value_sats: '1', script_hex: 'abc', script_type: 'x' }])
      ),
    ],
    [
      'an output value as a number',
      withTransaction(
        (transaction) =>
          (transaction.outputs = [{ value_sats: 1, script_hex: '', script_type: 'x' }])
      ),
    ],
    [
      'a txid that is not hex',
      withTransaction((transaction) => (transaction.txid = 'z'.repeat(64))),
    ],
    [
      'inputs that are not an array',
      withTransaction((transaction) => (transaction.inputs = 'none')),
    ],
    [
      'a blank locktime meaning',
      withTransaction((transaction) => (transaction.locktime_meaning = '')),
    ],
  ];

  it.each(hostile)('refuses %s', (_, value) => {
    expect(isExplainResult(value)).toBe(false);
  });

  it('does not throw on an object whose prototype is null', () => {
    const value: unknown = Object.create(null);
    Reflect.set(Object(value), 'kind', 'invoice');
    Reflect.set(Object(value), 'headline', 'x');
    expect(isExplainResult(value)).toBe(false);
  });

  it('ignores a __proto__ key from JSON', () => {
    const value: unknown = JSON.parse(
      JSON.stringify(sample('invoice')).replace('{', '{"__proto__":{"polluted":true},')
    );
    expect(isExplainResult(value)).toBe(true);
    expect(Reflect.get({}, 'polluted')).toBeUndefined();
  });

  it('accepts an extra field from a newer module', () => {
    expect(isExplainResult({ ...sample('transaction'), confidence: 'high' })).toBe(true);
  });

  it('accepts a negative output value from a malformed transaction', () => {
    const value = withTransaction((transaction) => {
      transaction.outputs = [{ value_sats: '-1', script_hex: '', script_type: 'non-standard' }];
    });
    expect(isExplainResult(value)).toBe(true);
  });
});

describe('small guards', () => {
  it.each(['0', '1', '-1', '18446744073709551615'])('isIntegerString accepts %s', (value) => {
    expect(isIntegerString(value)).toBe(true);
  });

  it.each(['', '-', '-0x1', '1.0', '01', '+1', '1n'])('isIntegerString refuses %s', (value) => {
    expect(isIntegerString(value)).toBe(false);
  });

  it('isNetwork accepts the four networks only', () => {
    expect(['mainnet', 'testnet', 'signet', 'regtest'].every(isNetwork)).toBe(true);
    expect(isNetwork('Mainnet')).toBe(false);
  });

  it('isInvoiceSummary refuses a transaction summary', () => {
    expect(isInvoiceSummary(sample('transaction').transaction)).toBe(false);
  });
});
