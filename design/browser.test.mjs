import assert from 'node:assert/strict'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { preview } from 'vite'
import { readFileSync, writeFileSync } from 'node:fs'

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
  // Bazel runs each shard as its own process. Without shards, one process loads every story.
  const { TEST_TOTAL_SHARDS = 1, TEST_SHARD_INDEX = 0, TEST_SHARD_STATUS_FILE } = process.env
  if (TEST_SHARD_STATUS_FILE) writeFileSync(TEST_SHARD_STATUS_FILE, '')
  const stories = entries
    .filter(entry => entry.type === 'story')
    .filter((_, index) => index % Number(TEST_TOTAL_SHARDS) === Number(TEST_SHARD_INDEX))
  assert(stories.length > 0)
  for (const { id } of stories) {
    await page.goto(new URL('iframe.html?viewMode=story&id=' + id, server.resolvedUrls.local[0]).href)
    await page.locator('#storybook-root > *').first().waitFor()
    if (id === 'components-data-table--stale') {
      const grid = page.getByRole('grid')
      await grid.waitFor()
      const description = await grid.evaluate(element =>
        element.ariaDescribedByElements.map(node => node.textContent).join(' '),
      )
      assert.match(description, /Stale · Last good/)
    }
    if (id === 'components-data-table--ten-thousand-runs') await checkLiveRows(page)
    if (id === 'components-alarm-list--levels-and-states') await checkAlarms(page, checkGrayAlarms)
    if (id === 'components-alarm-list--long-text') await checkAlarms(page)
    assert.deepEqual(errors, [], id)
  }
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

async function checkLiveRows(page) {
  const grid = page.getByRole('grid')
  const row = grid.locator('[role="row"][data-key="Run 42"]')
  const press = key => page.keyboard.press(key)
  const viewport = page.viewportSize()
  await page.setViewportSize({ width: 700, height: 800 })
  for (const density of ['compact', 'standard', 'relaxed']) {
    await page.reload()
    await page.getByRole('combobox').selectOption(density)
    await grid.waitFor()
    await checkVirtualRows(grid)
    await press('Tab') // Density
    await press('Tab') // Update run 42
    await press('Tab')
    await page.keyboard.type('Run 42')
    await page.getByRole('status').getByText('111 runs', { exact: true }).waitFor()
    await press('Tab')
    await press('ArrowUp')
    await press('Enter')
    assert.equal(await grid.getByRole('columnheader').first().getAttribute('aria-sort'), 'descending')
    await press('ArrowRight')
    await press('Enter')
    assert.equal(await grid.getByRole('columnheader').nth(1).getAttribute('aria-sort'), 'ascending')

    // The 22 runs with zero alarms precede Run 42, which has one.
    for (let i = 0; i < 23; i++) await press('ArrowDown')
    await press('Space')
    await row.and(page.locator('[aria-selected="true"]')).waitFor()
    await checkVirtualRows(grid)
    const count = row.getByRole('gridcell').first()
    const top = await grid.evaluate(element => element.scrollTop)
    assert(top > 0)
    const position = await count.boundingBox()
    // Dispatch without moving keyboard focus away from the sorted cell.
    await page.getByRole('button', { name: 'Update run 42' }).dispatchEvent('click')
    await count.filter({ hasText: /^2$/ }).waitFor()
    assert(await count.evaluate(element => document.activeElement === element))
    assert.equal(await row.getAttribute('aria-selected'), 'true')
    assert.equal(await grid.evaluate(element => element.scrollTop), top)
    assert.deepEqual(await count.boundingBox(), position)
    await checkPinning(grid, row)
    await press('Shift+Tab')
    // Run 422 becomes the first one-alarm row when Run 42 moves to two alarms.
    const next = grid.locator('[role="row"][data-key="Run 422"]')
    assert.equal((await next.boundingBox()).y, position.y)

    // React Aria can retain Run 42 for focus. Its unselected neighbor should unmount.
    await grid.evaluate(element => { element.scrollTop = element.scrollHeight })
    await next.waitFor({ state: 'detached' })
    await checkVirtualRows(grid)
  }
  await page.setViewportSize(viewport)
}

async function checkVirtualRows(grid) {
  const { mounted, visible } = await grid.evaluate(element => ({
    mounted: element.querySelectorAll('[role="row"][aria-selected]').length,
    visible: Math.ceil(element.clientHeight / element.querySelector('[role="rowheader"]').offsetHeight),
  }))
  // Allow a viewport of overscan on either side.
  assert(mounted > 0 && mounted <= visible * 3, `Mounted ${mounted} rows for ${visible} visible rows`)
}

async function checkPinning(grid, row) {
  const positions = () => row.locator('[role="rowheader"], [role="gridcell"]').evaluateAll(
    cells => cells.map(cell => cell.getBoundingClientRect().x),
  )
  const headings = () => grid.getByRole('columnheader').evaluateAll(
    cells => cells.slice(0, 2).map(cell => cell.getBoundingClientRect().x),
  )
  const before = await positions()
  assert.deepEqual(await headings(), before.slice(0, 2))
  await grid.evaluate(element => { element.scrollLeft = 100 })
  const after = await positions()
  assert.deepEqual(await headings(), before.slice(0, 2))
  assert(after[2] < before[2])
  assert.deepEqual(after.slice(0, 2), before.slice(0, 2))
}
