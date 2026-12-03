#!/usr/bin/env node
/**
 * btc-hrt-assets: copies the WebAssembly files into a folder a framework serves as-is,
 * such as Next.js's public/, or prints where they are.
 */
import { parseArgs } from 'node:util';

import { assetDir, copyAssets } from './node.ts';

const USAGE = `Usage:
  btc-hrt-assets copy <dir>   copy the module, wasm_exec.js, manifest and licences into <dir>
  btc-hrt-assets path         print the folder that holds them

Serve <dir> at a URL and pass it as baseUrl to createBtcHrt.
`;

async function main(argv: string[]): Promise<number> {
  const { positionals, values } = parseArgs({
    args: argv,
    allowPositionals: true,
    options: { help: { type: 'boolean', short: 'h' } },
  });
  const [command, dest] = positionals;
  if (values.help === true) {
    process.stdout.write(USAGE);
    return 0;
  }
  if (command === 'path' && dest === undefined) {
    process.stdout.write(`${assetDir()}\n`);
    return 0;
  }
  if (command === 'copy' && dest !== undefined && positionals.length === 2) {
    const names = await copyAssets(dest);
    process.stdout.write(`btc-hrt-assets: copied ${names.join(', ')} to ${dest}\n`);
    return 0;
  }
  process.stderr.write(USAGE);
  return 2;
}

try {
  process.exitCode = await main(process.argv.slice(2));
} catch (error) {
  process.stderr.write(
    `btc-hrt-assets: ${error instanceof Error ? error.message : String(error)}\n`
  );
  process.exitCode = 1;
}
