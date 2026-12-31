// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineConfig } from 'vitest/config'

export default defineConfig({
  test: {
    coverage: { include: ['src/client.ts', 'src/index.ts'] },
  },
})
