import assert from 'node:assert/strict'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { preview } from 'vite'

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import('playwright')
const server = await preview({ build: { outDir: 'storybook_dist' }, preview: { host: '127.0.0.1' } })
const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  const story = id => page.goto(new URL('iframe.html?viewMode=story&id=' + id, server.resolvedUrls.local[0]).href)
  await story('components-alarm-list--levels-and-states')
  await page.locator('.alarm-list').waitFor()
  await checkAlarms(page, checkGrayAlarms)
  await story('components-alarm-list--long-text')
  await page.locator('.alarm-list').waitFor()
  await checkAlarms(page)
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}

// A phone's width, without colors.
async function checkAlarms(page, check) {
  const viewport = page.viewportSize()
  const session = await page.context().newCDPSession(page)
  const see = type => session.send('Emulation.setEmulatedVisionDeficiency', { type })
  try {
    await page.setViewportSize({ width: 320, height: 800 })
    await see('achromatopsia')
    await page.evaluate(() => document.fonts.ready)
    const wide = await page.evaluate(() => [document.documentElement, ...document.querySelectorAll('.alarm-list, .alarm-list *')]
      .filter(element => element.getBoundingClientRect().right > innerWidth || (element.clientWidth && element.scrollWidth > element.clientWidth))
      .map(element => element.outerHTML.slice(0, 200)))
    assert.deepEqual(wide, [])
    await check?.(page)
  } finally {
    await see('none')
    await session.detach()
    await page.setViewportSize(viewport)
  }
}

async function checkGrayAlarms(page) {
  const rows = page.locator('.alarm-list > ol > li')
  const badges = []
  for (const row of await rows.all()) {
    badges.push(await row.locator('.alarm-badge').textContent())
    assert(await row.locator('.alarm-level').isVisible())
    const symbol = await row.locator('.alarm-level svg').boundingBox()
    assert(symbol.width > 0 && symbol.height > 0)
  }
  const states = ['Open', 'Acknowledged', 'Shelved', 'Ended']
  assert.deepEqual([...new Set(badges)].toSorted(), ['Now', 'Today'].flatMap(level => states.map(state => level + ' · ' + state)).toSorted())
  assert(badges.indexOf('Now · Shelved') < badges.indexOf('Today · Open'))
  const shelved = rows.filter({ hasText: 'Now · Shelved' })
  assert(await shelved.getByText('Shelved until').isVisible())
  assert.match(await shelved.locator('time').innerText(), /2026.*\d\d:\d\d/)
  const path = join(process.env.TEST_UNDECLARED_OUTPUTS_DIR, 'alarm-list-gray.png')
  await page.screenshot({ path, fullPage: true })
}
