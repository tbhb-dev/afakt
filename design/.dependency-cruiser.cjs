// What Bazel doesn't refuse: a cycle between files of one target, a relative
// path into another package, a path below a package's name, and code outside
// a test that imports a test file or a test helper.

// Stories are tests: they run in Chromium with play(). They, the other tests,
// and the fixtures may import each other and the helpers of testing-library,
// which storybook/test carries.
const test = '\\.(stories|test)\\.(tsx?|mjs)$|\\.fixtures\\.mjs$|^packages/fixtures/'
const testLibrary = '^storybook/test$|(^|/)@testing-library/'

/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  forbidden: [
    { name: 'no-cycle', severity: 'error', from: {}, to: { circular: true } },
    {
      name: 'no-path-into-another-package',
      severity: 'error',
      from: { path: '^packages/([^/]+)/' },
      to: { dependencyTypes: ['local'], dependencyTypesNot: ['aliased'], pathNot: '^packages/$1/' },
    },
    {
      name: 'package-name-alone',
      severity: 'error',
      from: { path: '^packages/.+\\.tsx?$' },
      to: { dependencyTypes: ['aliased'], pathNot: '^packages/[^/]+/index\\.ts$' },
    },
    {
      name: 'package-name-alone-unresolved',
      severity: 'error',
      from: { path: '^packages/.+\\.tsx?$' },
      to: { couldNotResolve: true, path: '^@afakt/' },
    },
    {
      name: 'no-test-import',
      severity: 'error',
      from: { pathNot: test },
      to: { path: `${test}|${testLibrary}` },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
