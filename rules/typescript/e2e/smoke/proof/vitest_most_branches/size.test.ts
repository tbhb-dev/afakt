// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { expect, it } from "vitest";
import { size } from "./size.ts";

// Planted: "endless" never comes back.
it("names a size", () => {
  expect([0, 5, 50, 500, 5000].map(size)).toEqual([
    "none",
    "small",
    "medium",
    "large",
    "huge",
  ]);
});
