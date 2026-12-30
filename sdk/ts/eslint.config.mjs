// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import tseslint from 'typescript-eslint'

export default tseslint.config(
  { ignores: ['src/*/gen.ts'] },
  ...tseslint.configs.strictTypeChecked,
  {
    languageOptions: { parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname } },
    linterOptions: { noInlineConfig: true },
  },
  { files: ['*.mjs'], ...tseslint.configs.disableTypeChecked },
)
