import { startVitest } from 'vitest/node'
import { resolve } from 'node:path'
const [kind, ...files] = process.argv.slice(2)
const stories = kind === 'stories'
process.env.STORIES = JSON.stringify(files)
const session = await startVitest('test', [], {
  watch: false,
  environment: 'jsdom',
  include: stories ? ['stories.test.mjs'] : files,
  cache: false,
  testTimeout: 0, // Bazel ends a test that hangs.
  setupFiles: ['setup-tests.mjs'],
}, {
  resolve: { preserveSymlinks: Boolean(process.env.TEST_TMPDIR), alias: Object.fromEntries(['ui','views','tokens','fixtures'].map(name => ['@afakt/'+name, resolve('packages', name, 'index.ts')])) },
  cacheDir: process.env.TEST_TMPDIR,
})
await session.close()
