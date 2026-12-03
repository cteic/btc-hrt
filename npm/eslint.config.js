import { createConfig } from '@cteic/eslint-config';

export default [
  { ignores: ['dist/**', 'coverage/**', 'vendor/**', 'wasm/**'] },
  ...createConfig({ tsconfigRootDir: import.meta.dirname }),
];
