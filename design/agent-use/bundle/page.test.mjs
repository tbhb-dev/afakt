// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The page of one button in Chromium. It's outside Storybook, as the web UI
// is, so it shows what @afakt/ui/styles.css brings by itself.
import assert from 'node:assert/strict'
import { readdirSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import('playwright')

const tags = readdirSync('dist/assets').map((file) =>
  file.endsWith('.css') ? `<link rel="stylesheet" href="/assets/${file}">`
    : file.endsWith('.js') ? `<script type="module" src="/assets/${file}"></script>` : '')
const html = `<!doctype html><meta charset="utf-8"><div id="root"></div>${tags.join('')}`

const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  await page.route('http://app.test/**', (route) => {
    const { pathname } = new URL(route.request().url())
    return route.fulfill(pathname === '/' ? { contentType: 'text/html', body: html } : { path: `dist${pathname}` })
  })
  await page.goto('http://app.test/')
  await page.getByRole('button').waitFor()
  const styles = await page.evaluate(async () => {
    await document.fonts.ready
    const body = getComputedStyle(document.body)
    return {
      font: body.fontFamily.split(',')[0],
      loaded: [...document.fonts].some((face) => face.family.includes('IBM Plex Sans') && face.status === 'loaded'),
      margin: body.margin,
      boxSizing: getComputedStyle(document.getElementById('root')).boxSizing,
    }
  })
  assert.deepEqual(styles, { font: '"IBM Plex Sans"', loaded: true, margin: '0px', boxSizing: 'border-box' })
} finally {
  await browser.close()
}
