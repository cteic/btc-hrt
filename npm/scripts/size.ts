/**
 * The size budget. Fails when the built module grows more than `marginPercent` past the
 * baseline in size-budget.json, in raw, gzip or brotli bytes. A deliberate growth updates
 * the baseline in the same change: `node scripts/size.ts --update`.
 */
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { measure, type Sizes } from './sizes.ts';

interface Budget {
  marginPercent: number;
  baseline: Sizes;
}

function isBudget(value: unknown): value is Budget {
  if (typeof value !== 'object' || value === null) return false;
  const margin: unknown = Reflect.get(value, 'marginPercent');
  const baseline: unknown = Reflect.get(value, 'baseline');
  return (
    typeof margin === 'number' &&
    typeof baseline === 'object' &&
    baseline !== null &&
    ['rawBytes', 'gzipBytes', 'brotliBytes'].every((key) =>
      Number.isSafeInteger(Reflect.get(baseline, key))
    )
  );
}

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const budgetFile = join(root, 'size-budget.json');
const actual = measure(join(root, 'wasm', 'btc-hrt.wasm'));

if (process.argv.includes('--update')) {
  const budget: Budget = { marginPercent: 2, baseline: actual };
  writeFileSync(budgetFile, `${JSON.stringify(budget, null, 2)}\n`);
  process.stdout.write(`size: baseline set to ${JSON.stringify(actual)}\n`);
} else {
  const budget: unknown = JSON.parse(readFileSync(budgetFile, 'utf8'));
  if (!isBudget(budget)) throw new Error(`${budgetFile} is not a size budget.`);
  const keys = ['rawBytes', 'gzipBytes', 'brotliBytes'] as const;
  let failed = false;
  for (const key of keys) {
    const limit = Math.floor(budget.baseline[key] * (1 + budget.marginPercent / 100));
    const status = actual[key] > limit ? 'OVER' : 'ok';
    if (status === 'OVER') failed = true;
    process.stdout.write(
      `size: ${key} ${String(actual[key])} (baseline ${String(budget.baseline[key])}, limit ${String(limit)}) ${status}\n`
    );
  }
  if (failed) {
    process.stderr.write(
      'size: the module grew past its budget. Cut the growth, or run node scripts/size.ts --update and say why in the change.\n'
    );
    process.exitCode = 1;
  }
}
