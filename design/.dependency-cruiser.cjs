// What Bazel doesn't refuse: a cycle between files of one target, a relative
// path into another package, a path below a package's name, and imports of
// tests, stories, or test helpers from other code.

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
      name: 'no-test-imports',
      severity: 'error',
      from: { pathNot: '(\\.(stories|test)\\.[cm]?[jt]sx?$|^packages/fixtures/)' },
      to: {
        path: '(\\.(stories|test|spec)\\.[cm]?[jt]sx?$|^packages/fixtures(/|$)|^@afakt/fixtures(/|$)|(^|/)@testing-library(/|$)|(^|/)storybook(/dist|/src)?/test(/|$))',
      },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
