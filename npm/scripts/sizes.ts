/** Measures a file the way the size budget does: raw, gzip -9 and brotli -q 11. */
import { readFileSync } from 'node:fs';
import { brotliCompressSync, constants, gzipSync } from 'node:zlib';

export interface Sizes {
  rawBytes: number;
  gzipBytes: number;
  brotliBytes: number;
}

export function measure(file: string): Sizes {
  const bytes = readFileSync(file);
  return {
    rawBytes: bytes.length,
    gzipBytes: gzipSync(bytes, { level: 9 }).length,
    brotliBytes: brotliCompressSync(bytes, {
      params: { [constants.BROTLI_PARAM_QUALITY]: 11 },
    }).length,
  };
}
