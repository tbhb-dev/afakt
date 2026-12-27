// The instructions name @afakt/ui and react, so an answer imports nothing else.
const documented =
  '(^|/)(@afakt/ui/index\\.ts|packages/ui/index\\.(d\\.)?ts|react/index\\.js|@types/react/index\\.d\\.ts)$'

/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  forbidden: [
    {
      name: 'documented-imports-only',
      severity: 'error',
      from: { path: '/answer\\.tsx$' },
      to: { pathNot: documented },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules|packages/' },
    tsPreCompilationDeps: true,
  },
}
