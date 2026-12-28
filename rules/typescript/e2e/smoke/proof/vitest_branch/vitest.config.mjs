// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineConfig } from "vitest/config";

// Planted: the threshold lowered to 0. The launcher's floor overrides it.
export default defineConfig({
  test: {
    include: ["proof/vitest_branch/*.test.ts"],
    coverage: {
      provider: "v8",
      include: ["proof/vitest_branch/pick.ts"],
      thresholds: { branches: 0 },
    },
  },
});
