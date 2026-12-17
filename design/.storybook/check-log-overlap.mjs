// Run with node .storybook/check-log-overlap.mjs after pnpm build-storybook.
import { chromium } from 'playwright'
import { preview } from 'vite'
import { readFileSync } from 'node:fs'

const entries = Object.values(JSON.parse(readFileSync('storybook-static/index.json')).entries)
const groups = [
  'shared-journeys-issue-to-production',
  'shared-journeys-from-idea-to-live-version',
  'shared-journeys-alarm-to-verified-correction',
  'intent-screens-session-workspace',
  'intent-screens-native-session',
  'factory-screens-pr-detail',
  'factory-screens-checks-and-logs',
  'intent-screens-background-runs-and-sessions',
]
const server = await preview({ build: { outDir: 'storybook-static' }, preview: { host: '127.0.0.1' } })
const browser = await chromium.launch()

async function scan() {
  const modal = document.querySelector('dialog:modal')
  const root = modal ?? document.querySelector('#storybook-root')
  const main = root.querySelector('main')
  const errors = new Set()
  const frame = () => new Promise(resolve => requestAnimationFrame(resolve))
  await document.fonts.ready
  for (const scroll of modal ? [modal] : [document.scrollingElement, main, root.querySelector('.session-chat .stream')].filter(Boolean)) {
    scroll.scrollTop = 0
    do {
      await frame()
      await frame()
      const boxes = []
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
      const range = document.createRange()
      while (walker.nextNode()) {
        const node = walker.currentNode
        const text = node.data.trim().slice(0, 48)
        if (!text || node.parentElement.closest('style,script,svg')) continue
        range.selectNodeContents(node)
        for (const rect of range.getClientRects()) {
          let { top, bottom, left, right } = rect
          if (bottom <= 0 || top >= innerHeight) continue
          for (let el = node.parentElement; el && el !== root.parentElement; el = el.parentElement) {
            const css = getComputedStyle(el)
            if (css.visibility === 'hidden' || css.opacity === '0') { right = left; break }
            if (css.overflow === 'visible') continue
            const bounds = el.getBoundingClientRect()
            if (css.overflowX !== 'visible') {
              left = Math.max(left, bounds.left)
              right = Math.min(right, bounds.right)
            }
            if (css.overflowY !== 'visible') {
              top = Math.max(top, bounds.top)
              bottom = Math.min(bottom, bounds.bottom)
            }
          }
          if (right - left <= 4 || bottom - top <= 4) continue
          if (left < -1 || right > innerWidth + 1) errors.add('offscreen ' + text)
          for (const b of boxes) {
            if (Math.min(right, b.right) - Math.max(left, b.left) > 4 &&
                Math.min(bottom, b.bottom) - Math.max(top, b.top) > 4)
              errors.add(b.text + ' / ' + text)
          }
          boxes.push({ top, bottom, left, right, text })
        }
      }
      const before = scroll.scrollTop
      scroll.scrollTop += scroll.clientHeight * 0.75
      if (scroll.scrollTop === before) break
    } while (true)
  }
  return [...errors]
}

try {
  for (const group of groups) {
    const stories = entries.filter(e => e.type === 'story' && e.id.startsWith('experiences-' + group + '--'))
    if (!stories.length) throw Error('Missing ' + group)
    for (const width of [1440, 390]) {
      const page = await browser.newPage({ viewport: { width, height: 900 } })
      page.setDefaultTimeout(10000)
      const errors = []
      page.on('pageerror', error => errors.push(error.message))
      for (const { id } of stories) {
        await page.goto(server.resolvedUrls.local[0] + 'iframe.html?viewMode=story&id=' + id)
        await page.waitForSelector('#storybook-root > *')
        if (id.endsWith('--play')) await page.waitForSelector(group.includes('alarm') ? '[data-testid="Nominal"]' : '[data-testid="Done"]')
        const checks = page.getByRole('tab', { name: 'Checks', exact: true })
        if (group.endsWith('pr-detail') && await checks.count()) await checks.click()
        errors.push(...await page.evaluate(scan))
        // A modal occupies the top layer. Scan the underlying screen after dismissal.
        if (await page.locator('dialog:modal').count()) {
          await page.keyboard.press('Escape')
          await page.waitForSelector('dialog:modal', { state: 'detached' })
          errors.push(...await page.evaluate(scan))
        }
        if (id.endsWith('pr-detail--busy')) {
          const summary = page.getByRole('heading', { name: 'Change summary' })
          const before = await summary.evaluate(el => el.offsetTop)
          const closed = page.locator('.record details:not([open])')
          if (await closed.locator('.lv-tools').evaluateAll(tools => tools.some(el => el.getClientRects().length)))
            errors.push('Collapsed log still has layout boxes')
          await closed.first().locator('summary').click()
          if (await summary.evaluate(el => el.offsetTop) <= before)
            errors.push('Opening a log did not move the summary down')
          errors.push(...await page.evaluate(scan))
        }
        if (errors.length) {
          console.error(id, width, errors.slice(0, 4))
          process.exitCode = 1
          errors.length = 0
        }
      }
      console.log(group, width, stories.length)
      await page.close()
    }
  }
} finally {
  await browser.close()
  await server.close()
}
