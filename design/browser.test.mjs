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

async function checkAccessibility(base) {
  const stories = entries.filter(e => e.title === 'Foundation/Accessibility' && e.type === 'story')
  assert.equal(stories.length, 12)
  async function check({ id }, width) {
    const zoom = id.includes('--zoom')
    const page = await browser.newPage({
      viewport: { width, height: width === 390 ? 844 : 900 },
      forcedColors: id.includes('forced-colors') ? 'active' : 'none',
      reducedMotion: id.includes('reduced-motion') ? 'reduce' : 'no-preference',
    })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    page.on('console', msg => { if (msg.type() === 'error') errors.push(msg.text().slice(0, 160)) })
    try {
      await page.goto(new URL('iframe.html?viewMode=story&id=' + id, base).href)
      const view = zoom ? page.frameLocator('.access-reflow') : page
      await view.locator('main[data-walkthrough=passed]').waitFor({ timeout: 30000 })
      const main = view.getByRole('main')
      const tree = await main.ariaSnapshot()
      assert.match(tree, /status "Run updates".*Run 812 finished/)
      assert.match(tree, /alert "Urgent alarms".*P1 High/)
      assert.match(tree, /button "RESET UPDATES"/i)
      if (id.endsWith('issue-list')) {
        assert.match(tree, /table "Issues"/)
        for (const label of ["Status", "Readiness", "Blocked"]) assert.match(tree, new RegExp('combobox "' + label + '"'))
      } else if (id.endsWith('pr-detail')) {
        assert.match(tree, /link "Issue SG-192"/)
        assert.match(tree, /tab "Changes" \[selected\]/i)
      } else assert.match(tree, /heading "Active alarms"/)
      const session = await page.context().newCDPSession(page)
      const { frameTree } = await session.send('Page.getFrameTree')
      const frameId = zoom ? frameTree.childFrames[0].frame.id : frameTree.frame.id
      const { nodes } = await session.send('Accessibility.getFullAXTree', { frameId })
      for (const [role, name, live] of [['status', 'Run updates', 'polite'], ['alert', 'Urgent alarms', 'assertive']]) {
        const node = nodes.find(n => n.role.value === role && n.name.value === name)
        assert.equal(node?.properties.find(p => p.name === 'live')?.value.value, live, name)
      }
      const faults = await main.evaluate(async main => {
        await document.fonts.ready
        const faults = []
        const rects = []
        const walker = document.createTreeWalker(document.querySelector('.shell'), NodeFilter.SHOW_TEXT)
        while (walker.nextNode()) {
          const text = walker.currentNode
          if (!text.textContent.trim()) continue
          // Visually clipped diff labels are spoken but occupy no visible space.
          if (getComputedStyle(text.parentElement).clipPath === "inset(50%)") continue
          if (!text.parentElement.checkVisibility() || text.parentElement.closest('details:not([open]) > :not(summary)')) continue
          const region = text.parentElement.closest('nav, main, header, .strip')
          const range = document.createRange()
          range.selectNodeContents(text)
          for (const rect of range.getClientRects()) {
            let { top, bottom, left, right } = rect
            for (let el = text.parentElement; el; el = el.parentElement) {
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
            if (right <= left || bottom <= top) continue
            const hit = rects.find(r => r.region === region && Math.min(r.right, right) - Math.max(r.left, left) > 2 &&
              Math.min(r.bottom, bottom) - Math.max(r.top, top) > 2)
            if (hit) faults.push([hit.label, text.textContent])
            rects.push({ top, bottom, left, right, region, label: text.textContent })
          }
        }
        for (const el of document.querySelectorAll('.shell, .shell *')) {
          if (!el.matches('.reticle:has(> :focus-visible)') && el.clientWidth && el.scrollWidth > el.clientWidth + 1) faults.push([el.tagName, el.className, el.scrollWidth - el.clientWidth])
        }
        if (main.closest('.access-zoom') && innerWidth !== 320) faults.push(innerWidth)
        return faults
      })
      assert.deepEqual(faults, [])
      assert.deepEqual(errors, [])
    } catch (error) {
      console.error(id, width, errors.slice(0, 2), error.message.slice(0, 350))
      process.exitCode = 1
    } finally {
      await page.close()
    }
  }

  for (const width of [1440, 390]) {
    for (let i = 0; i < stories.length; i += 3) {
      await Promise.all(stories.slice(i, i + 3).map(story => check(story, width)))
    }
  }
}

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
  await checkAccessibility(server.resolvedUrls.local[0])
  const page = await browser.newPage()
  for (const section of new Set(entries.map(entry => entry.title.split('/')[0]))) {
    const group = entries.filter(entry => entry.title.split('/')[0] === section)
    const { type, id } = group.find(entry => entry.type === 'story') ?? group[0]
    await page.goto(server.resolvedUrls.local[0] + 'iframe.html?viewMode=' + type + '&id=' + id)
    await page.waitForSelector(type === 'docs' ? '#storybook-docs > *' : '#storybook-root > *', { timeout: 30000 })
    console.log(section, id)
  }
  await page.close()
  for (const group of groups) {
    const stories = entries.filter(e => e.type === 'story' && e.id.startsWith('experiences-' + group + '--'))
    if (!stories.length) throw Error('Missing ' + group)
    for (const width of [1440, 390]) {
      const page = await browser.newPage({ viewport: { width, height: 900 } })
      page.setDefaultTimeout(30000)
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
