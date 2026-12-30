// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from 'node:assert/strict'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { startDevServer } from './dev.mjs'

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import('playwright')

const server = await startDevServer(process.cwd(), { port: 0, cacheDir: join(process.env.TEST_TMPDIR, 'vite') })
try {
  const browser = await chromium.launch()
  try {
    const page = await browser.newPage()
    const errors = []
    page.on('pageerror', (error) => errors.push(error.message))
    const [tokens, firstPage] = await Promise.all([
      page.waitForResponse((response) => new URL(response.url()).pathname.endsWith('/tokens/index.ts')),
      page.goto(server.resolvedUrls.local[0]),
    ])
    assert.equal(firstPage.status(), 200)
    assert.equal(tokens.status(), 200)
    await page.getByRole('button', { name: 'Navigation' }).waitFor()

    const asset = await page.evaluate(async (url) => (await import(url)).tokenFile, tokens.url())
    const response = await page.request.get(new URL(asset, page.url()).href)
    assert.equal(response.status(), 200)
    assert.match(response.headers()['content-type'], /^application\/json/)
    assert.ok(Object.keys(await response.json()).length > 0)
    const canvas = await page.evaluate(() =>
      getComputedStyle(document.body).getPropertyValue('--afakt-color-surface-canvas'),
    )
    assert.ok(canvas)
    assert.deepEqual(errors, [])
  } finally {
    await browser.close()
  }
} finally {
  await server.close()
}
