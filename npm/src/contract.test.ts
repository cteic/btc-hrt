/**
 * Drift protection. The Go test TestContract writes the golden file from the Go structs by
 * reflection, with real envelopes for known inputs. These tests fail when the TypeScript
 * shapes, types or error codes no longer match it.
 */
import { describe, expect, it } from 'vitest';

import { isRecord, type Guard } from '@cteic/go-wasm';

import { goErrorCodes } from './errors.ts';
import {
  featureShape,
  inputShape,
  invoiceShape,
  isExplainResult,
  outputShape,
  resultFields,
  transactionShape,
} from './result.ts';
import { cloneJson, readContract, type ContractField } from './test-support/contract.ts';

const contract = readContract();

/** Each Go struct and the guards the TypeScript side checks it with. */
const shapes: Record<string, Readonly<Record<string, Guard<unknown>>>> = {
  'invoice.Feature': featureShape,
  'invoice.Summary': invoiceShape,
  'tx.Input': inputShape,
  'tx.Output': outputShape,
  'tx.Summary': transactionShape,
};

/** A value of the wrong JSON type for a field, which its guard must refuse. */
const wrongValue: Record<ContractField['type'], unknown> = {
  string: 7,
  boolean: 'true',
  integer: '7',
  decimal: 7,
  timestamp: 1_700_000_000,
  object: 'object',
  array: {},
};

function successValues(): Record<string, unknown>[] {
  return contract.samples.flatMap((sample) =>
    sample.envelope.ok === true && isRecord(sample.envelope.value) ? [sample.envelope.value] : []
  );
}

describe('the contract from the Go structs', () => {
  it('describes exactly the objects this package guards', () => {
    expect(Object.keys(contract.objects).sort()).toEqual(
      [contract.root, ...Object.keys(shapes)].sort()
    );
  });

  it('lists the same result fields', () => {
    expect(contract.objects[contract.root]?.map((field) => field.name)).toEqual([...resultFields]);
  });

  for (const [object, shape] of Object.entries(shapes)) {
    describe(object, () => {
      const fields = contract.objects[object] ?? [];

      it('has a guard for every Go field and no other', () => {
        expect(Object.keys(shape)).toEqual(fields.map((field) => field.name));
      });

      for (const field of fields) {
        it(`${field.name} is ${field.optional ? 'optional' : 'required'} and refuses the wrong type`, () => {
          const guard = shape[field.name];
          expect(guard?.(undefined)).toBe(field.optional);
          expect(guard?.(wrongValue[field.type])).toBe(false);
          expect(guard?.(null)).toBe(false);
        });
      }
    });
  }

  it('lists the same Go error codes, in the same order', () => {
    expect(contract.codes).toEqual([...goErrorCodes]);
  });
});

describe('the Go samples', () => {
  const values = successValues();

  it('include invoices and transactions', () => {
    expect(values.map((value) => value.kind)).toContain('invoice');
    expect(values.map((value) => value.kind)).toContain('transaction');
  });

  it.each(values.map((value, index) => [index, value] as const))(
    'sample %i passes the guard',
    (_, value) => {
      expect(isExplainResult(value)).toBe(true);
    }
  );

  it('fail the guard when any required field is removed', () => {
    for (const value of values) {
      const kind = String(value.kind);
      const object = kind === 'invoice' ? 'invoice.Summary' : 'tx.Summary';
      for (const field of contract.objects[object] ?? []) {
        if (field.optional) continue;
        const copy = cloneJson(value);
        if (!isRecord(copy) || !isRecord(copy[kind])) throw new Error('sample has no summary');
        Reflect.deleteProperty(copy[kind], field.name);
        expect(isExplainResult(copy), `${kind} without ${field.name}`).toBe(false);
      }
    }
  });
});
