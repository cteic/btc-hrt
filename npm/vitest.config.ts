import { defineConfig, mergeConfig } from 'vitest/config';

import { coverageExclude, createVitestConfig } from '@cteic/vitest-config';

// cli.ts runs in a child process in cli.test.ts, where coverage cannot see it.
export default mergeConfig(
  createVitestConfig({
    include: ['src/**/*.test.ts'],
    environment: 'node',
    coverageInclude: ['src/*.ts'],
    coverageFloor: { statements: 90, branches: 85, functions: 90, lines: 90 },
  }),
  defineConfig({ test: { coverage: { exclude: [...coverageExclude, 'src/cli.ts'] } } })
);
