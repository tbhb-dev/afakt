import assert from 'node:assert/strict'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { preview } from 'vite'
import { readFileSync } from 'node:fs'

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import('playwright')
const entries = Object.values(JSON.parse(readFileSync('storybook-static/index.json')).entries)
const server = await preview({ build: { outDir: 'storybook-static' }, preview: { host: '127.0.0.1' } })
const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  const stories = entries.filter(entry => entry.type === 'story')
  assert(stories.length > 0)
  for (const { id } of stories) {
    await page.goto(new URL('iframe.html?viewMode=story&id=' + id, server.resolvedUrls.local[0]).href)
    await page.locator('#storybook-root > *').first().waitFor()
    assert.deepEqual(errors, [], id)
  }
} finally {
  await browser.close()
  await server.close()
}
