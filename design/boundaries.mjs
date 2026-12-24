import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { posix } from 'node:path'

const allowed = {
  'starlight-breadcrumbs': [],
  'starlight-d2': ['tokens'],
  'starlight-frontmatter': [],
  'starlight-lightbox': [],
  'starlight-links': [],
  'starlight-sidebar': ['starlight-links', 'starlight-theme'],
  'starlight-theme': ['tokens'],
  tokens: [],
  ui: ['tokens'],
  views: ['ui', 'tokens'],
  fixtures: ['tokens', 'ui', 'views'],
}
function check(file, specifier) {
  const owner = file.split('/')[1]
  if (specifier.startsWith('.')) {
    const target = posix.join(posix.dirname(file), specifier)
    assert(target.startsWith('packages/' + owner + '/'), file + ': non-public import ' + specifier)
  }
  if (!specifier.startsWith('@afakt/')) return
  const name = specifier.slice('@afakt/'.length)
  assert(Object.hasOwn(allowed, name), file + ': non-public import ' + specifier)
  if (!/\.(stories|test)\.tsx?$/.test(file)) {
    assert(allowed[owner].includes(name), file + ': forbidden dependency ' + specifier)
  }
}
for (const path of readdirSync('packages', { recursive: true })) {
  if (!/\.tsx?$/.test(path)) continue
  const file = 'packages/' + path
  const source = readFileSync(file, 'utf8')
  for (const [, specifier] of source.matchAll(/(?:\bfrom\s*|\bimport\s*\(?\s*)['"]([^'"]+)['"]/g)) {
    check(file, specifier)
  }
}

const invalid = readFileSync('forbidden.ts.fixture', 'utf8')
const [, specifier] = invalid.match(/from '([^']+)'/)
assert.throws(() => check('packages/ui/Button/Button.tsx', specifier), /forbidden dependency/)
