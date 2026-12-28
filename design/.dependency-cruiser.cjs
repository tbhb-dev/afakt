// What Bazel doesn't refuse: a cycle between files of one target, a relative
// path into another package, and a path below a package's name other than a
// component's folder, such as @afakt/ui/Button.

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
      to: {
        dependencyTypes: ['aliased'],
        // A package's index.ts, or a component's. Its folder starts with a capital,
        // except line-overview.
        pathNot: [
          '^packages/[^/]+/index\\.ts$',
          '^packages/[^/]+/[A-Z][^/]*/index\\.ts$',
          '^packages/ui/line-overview/index\\.ts$',
        ],
      },
    },
    {
      name: 'package-name-alone-unresolved',
      severity: 'error',
      from: { path: '^packages/.+\\.tsx?$' },
      to: { couldNotResolve: true, path: '^@afakt/' },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
