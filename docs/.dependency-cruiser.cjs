// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What Astro and Bazel don't refuse: a cycle between modules, and an import of
// a test file or test helper from other code. dependency-cruiser 18.9.1
// doesn't parse imports in .astro files, so this covers .ts and .mjs only.

/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  forbidden: [
    { name: 'no-cycle', severity: 'error', from: {}, to: { circular: true } },
    {
      name: 'no-test-import',
      severity: 'error',
      from: {
        pathNot: '(\\.test\\.(mjs|ts)|^terms\\.mjs|^vale_alerts\\.mjs|^vale_alerts_check\\.mjs)$',
      },
      to: {
        path: '(\\.test\\.(mjs|ts)|^terms\\.mjs|^vale_alerts\\.mjs|^vale_alerts_check\\.mjs)$',
      },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
