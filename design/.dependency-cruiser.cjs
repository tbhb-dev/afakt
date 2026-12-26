// What Bazel doesn't refuse: a cycle between files of one target, a relative
// path into another package, and a path below a package's name.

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
      from: { pathNot: '(\\.test\\.(mjs|tsx?)|\\.stories\\.tsx)$|^packages/fixtures/' },
      to: { path: '(\\.test\\.(mjs|tsx?)|\\.stories\\.tsx)$|^packages/fixtures/' },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
