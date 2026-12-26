// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What no compiler or build refuses in the site's code: a cycle, and code
// outside a test that imports a test file or a test helper.

// The second and third alternatives are the helpers that only tests import.
const test = '\\.test\\.(ts|mjs)$|^terms\\.mjs$|^src/records/exceptions\\.ts$'

/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  forbidden: [
    { name: 'no-cycle', severity: 'error', from: {}, to: { circular: true } },
    { name: 'no-test-import', severity: 'error', from: { pathNot: test }, to: { path: test } },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
