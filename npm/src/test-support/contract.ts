/**
 * Reads the golden contract file the Go tests write (internal/wasmcall/testdata) and checks
 * its shape, so the tests that use it get typed data without a cast.
 */
import { readFileSync } from 'node:fs';

import {
  isArrayOf,
  isBoolean,
  isOneOf,
  isOptional,
  isRecord,
  isShape,
  isString,
  type Guard,
} from '@cteic/go-wasm';

export const fieldTypes = [
  'string',
  'boolean',
  'integer',
  'decimal',
  'timestamp',
  'object',
  'array',
] as const;

export interface ContractField {
  name: string;
  type: (typeof fieldTypes)[number];
  ref?: string | undefined;
  optional: boolean;
}

export interface ContractSample {
  name: string;
  input: string;
  options: Record<string, unknown>;
  envelope: Record<string, unknown>;
}

export interface Contract {
  root: string;
  objects: Record<string, ContractField[]>;
  codes: string[];
  samples: ContractSample[];
}

const isField: Guard<ContractField> = isShape<ContractField>({
  name: isString,
  type: isOneOf(fieldTypes),
  ref: isOptional(isString),
  optional: isBoolean,
});

function isRecordOf<T>(guard: Guard<T>): Guard<Record<string, T>> {
  return (value: unknown): value is Record<string, T> =>
    isRecord(value) && Object.values(value).every(guard);
}

const isContract: Guard<Contract> = isShape<Contract>({
  root: isString,
  objects: isRecordOf(isArrayOf(isField)),
  codes: isArrayOf(isString),
  samples: isArrayOf(
    isShape<ContractSample>({
      name: isString,
      input: isString,
      options: isRecord,
      envelope: isRecord,
    })
  ),
});

export const contractUrl = new URL(
  '../../../internal/wasmcall/testdata/contract.json',
  import.meta.url
);

export function readContract(): Contract {
  const parsed: unknown = JSON.parse(readFileSync(contractUrl, 'utf8'));
  if (!isContract(parsed)) throw new Error(`${contractUrl.pathname} is not a contract file.`);
  return parsed;
}

/** A deep copy of a JSON value, so a test can mutate it. */
export function cloneJson(value: unknown): unknown {
  return JSON.parse(JSON.stringify(value));
}
