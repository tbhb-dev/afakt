// The imports that each folder under src/ is permitted. Any other import is an error, as is one from an unknown folder.
const src = (path) => `^src/${path}`
// An npm package, by its name alone or by the file that the name resolves to.
const npm = (...names) => names.map((name) => `(^|node_modules/)${name}(/|$)`)
const layer = (from, inside, packages = [], except) => ({
  from: { path: src(from) },
  to: { path: [...inside.map(src), ...npm(...packages)], ...(except && { pathNot: src(except) }) },
})
// What a module's pages and components get.
const SCREEN = ['react', 'react-router', '@tanstack/react-query', '@afakt/ui']
// Another module's public file, for pages and components. Their own module's is excepted.
const PUBLIC = 'modules/[^/]+/index\\.ts$'
const OWN = 'modules/$1/index\\.ts$'

/** @type {import("dependency-cruiser").IConfiguration} */
module.exports = {
  allowedSeverity: 'error',
  allowed: [
    // Nothing imports app/main.tsx.
    layer(
      'app/',
      ['app/', 'modules/[^/]+/(routes|index)\\.ts$', 'shared/'],
      ['react', 'react-dom', 'react-router', '@tanstack/react-query', '@afakt/ui'],
      'app/main\\.tsx$',
    ),
    // A module's routes.ts and index.ts, and their tests.
    layer(
      'modules/([^/]+)/(routes|index)(\\.ts|\\.test\\.tsx?)$',
      ['modules/$1/(routes|index)\\.ts$', 'modules/$1/(pages|components|api)/', 'shared/'],
      ['react', 'react-router', '@afakt/ui'],
    ),
    layer('modules/([^/]+)/pages/', ['modules/$1/(pages|components|api)/', 'shared/', PUBLIC], SCREEN, OWN),
    layer('modules/([^/]+)/components/', ['modules/$1/(components|api)/', 'shared/', PUBLIC], SCREEN, OWN),
    layer('modules/([^/]+)/api/', ['modules/$1/api/', 'shared/api/'], ['@tanstack/react-query']),
    layer('shared/', ['shared/']),
    layer('shared/api/', [], ['openapi-fetch']),
    // A test also gets the test runner, and renders on the server.
    layer('(app|shared|modules/[^/]+)/.*\\.test\\.tsx?$', [], ['vitest', 'react-dom']),

    // The folders that the code leaves. These rows go once it has moved.
    layer(
      'main\\.tsx$',
      ['routes/', 'features/', 'data/', 'api/'],
      ['react', 'react-dom', 'react-router', '@tanstack/react-query'],
    ),
    layer('routes/', ['routes/', 'features/', 'data/'], ['react', 'react-router', '@afakt/ui']),
    layer('features/([^/]+)/', ['features/$1/', 'data/'], SCREEN),
    layer('data/', ['api/'], ['@tanstack/react-query']),
    layer('api/', ['api/'], ['openapi-fetch']),
    layer('data/([^/]+)\\.test\\.ts$', ['data/$1\\.ts$']),
    layer('(routes|features|data|api)/.*\\.test\\.tsx?$', [], ['vitest', 'react-dom']),
  ],
  forbidden: [
    { name: 'no-cycle', severity: 'error', from: {}, to: { circular: true } },
    // Modules can form a cycle while no files do, so this one compares their folders.
    {
      name: 'no-module-cycle',
      severity: 'error',
      scope: 'folder',
      from: { path: src('modules/[^/]+$') },
      to: { path: src('modules/[^/]+$'), circular: true },
    },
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
