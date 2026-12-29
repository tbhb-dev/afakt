// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    include: ["proof/vitest_most_branches/*.test.ts"],
    coverage: {
      provider: "v8",
      include: ["proof/vitest_most_branches/size.ts"],
    },
  },
});
