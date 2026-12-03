import { execFile } from 'node:child_process';
import { mkdtemp, readdir, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

import { assetDir } from './node.ts';

const run = promisify(execFile);
const cli = fileURLToPath(new URL('cli.ts', import.meta.url));

async function exitCode(args: string[]): Promise<number> {
  try {
    await run(process.execPath, [cli, ...args]);
    return 0;
  } catch (error) {
    const code: unknown = error instanceof Error ? Reflect.get(error, 'code') : undefined;
    return typeof code === 'number' ? code : -1;
  }
}

describe('btc-hrt-assets', () => {
  let dest = '';

  beforeAll(async () => {
    dest = await mkdtemp(join(tmpdir(), 'btc-hrt-cli-'));
  });

  afterAll(async () => {
    await rm(dest, { recursive: true, force: true });
  });

  it('copies the assets into a folder', async () => {
    const { stdout } = await run(process.execPath, [cli, 'copy', dest]);
    expect(stdout).toContain('copied btc-hrt.wasm');
    expect((await readdir(dest)).sort()).toEqual([
      'THIRD_PARTY_LICENSES.txt',
      'btc-hrt.wasm',
      'go-wasm.json',
      'sizes.json',
      'wasm_exec.js',
    ]);
  });

  it('prints the asset folder', async () => {
    const { stdout } = await run(process.execPath, [cli, 'path']);
    expect(stdout.trim()).toBe(assetDir());
  });

  it('prints usage', async () => {
    const { stdout } = await run(process.execPath, [cli, '--help']);
    expect(stdout).toContain('btc-hrt-assets copy <dir>');
  });

  it('exits 2 on a bad command', async () => {
    expect(await exitCode(['move'])).toBe(2);
  });

  it('exits 2 on extra arguments', async () => {
    expect(await exitCode(['copy', join(dest, 'a'), 'extra'])).toBe(2);
  });
});
