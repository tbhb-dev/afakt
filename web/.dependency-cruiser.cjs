// The imports that each folder under src/ is permitted. Any other import is an error, as is one from an unknown folder.
const src = (path) => `^src/${path}`
// An npm package, by its name alone or by the file that the name resolves to.
const npm = (...names) => names.map((name) => `(^|node_modules/)${name}(/|$)`)
const layer = (from, inside, packages = []) => ({
  from: { path: src(from) },
  to: { path: [...inside.map(src), ...npm(...packages)] },
})

/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  allowedSeverity: 'error',
  allowed: [
    layer(
      'main\\.tsx$',
      ['routes/', 'features/', 'data/', 'api/'],
      ['react', 'react-dom', 'react-router', '@tanstack/react-query'],
    ),
    layer('routes/', ['routes/', 'features/', 'data/'], ['react', 'react-router', '@afakt/ui']),
    layer(
      'features/([^/]+)/',
      ['features/$1/', 'data/'],
      ['react', 'react-router', '@tanstack/react-query', '@afakt/ui'],
    ),
    layer('data/', ['api/'], ['@tanstack/react-query']),
    // openapi-fetch joins this line with the first request.
    layer('api/', ['api/']),
    // A resource imports no other one, but its test imports the resource.
    layer('data/([^/]+)\\.test\\.ts$', ['data/$1\\.ts$']),
    // A test also gets the test runner, and renders on the server.
    layer('(routes|features|data|api)/.*\\.test\\.tsx?$', [], ['vitest', 'react-dom']),
  ],
  forbidden: [
    { name: 'no-cycle', severity: 'error', from: {}, to: { circular: true } },
    {
      name: 'no-test-import',
      severity: 'error',
      from: { pathNot: '\\.test\\.tsx?$' },
      to: { path: '(\\.test|(^|/)testing)\\.tsx?$' },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
  },
}
