// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Two rules, so that a planted case can break the wrong one or both.
/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  forbidden: [
    {
      name: "no-circular",
      severity: "error",
      from: {},
      to: { circular: true },
    },
    {
      name: "no-helper",
      severity: "error",
      from: {},
      to: { path: "^src/helper" },
    },
  ],
  options: {
    tsConfig: { fileName: "tsconfig.json" },
  },
};
