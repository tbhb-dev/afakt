// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// dependency-cruiser 18.9.1 does not read .astro files, so this checks .ts
// and .mjs files in docs/ and docs/src/.

/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  forbidden: [
    { name: 'no-cycle', severity: 'error', from: {}, to: { circular: true } },
    {
      name: 'no-test-imports',
      severity: 'error',
      from: { pathNot: '(\\.test\\.(mjs|ts)$|^terms\\.mjs$)' },
      to: { path: '(\\.test\\.(mjs|ts)$|^terms\\.mjs$)' },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    exclude: { path: '(^|/)node_modules(/|$)' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
