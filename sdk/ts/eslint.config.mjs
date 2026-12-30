// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import tseslint from 'typescript-eslint'

const STORE = 'Keep data out of the browser’s storage.'
const STORAGE = ['localStorage', 'sessionStorage', 'indexedDB'].map((name) => ({ name, message: STORE }))

export default tseslint.config(
  { ignores: ['src/*/gen.ts'] },
  ...tseslint.configs.strictTypeChecked,
  {
    languageOptions: { parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname } },
    linterOptions: { noInlineConfig: true },
  },
  { files: ['*.mjs'], ...tseslint.configs.disableTypeChecked },
  {
    files: ['src/**'],
    languageOptions: { globals: { window: 'readonly', self: 'readonly' } },
    rules: {
      'no-restricted-globals': ['error', { globals: STORAGE, checkGlobalObject: true }],
      'no-restricted-properties': ['error', { object: 'document', property: 'cookie', message: STORE }],
    },
  },
)
