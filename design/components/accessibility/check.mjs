// Run with Node against the running Storybook.
import { chromium } from 'playwright'
import assert from 'node:assert/strict'

const base = process.argv[2] || 'http://localhost:6006/'
const { entries } = await (await fetch(new URL('index.json', base))).json()
const stories = Object.values(entries).filter(e => e.title === 'Foundation/Accessibility' && e.type === 'story')
assert.equal(stories.length, 12)
const browser = await chromium.launch()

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
    await view.locator('main[data-walkthrough=passed]').waitFor({ timeout: 12000 })
    const main = view.getByRole('main')
    const tree = await main.ariaSnapshot()
    assert.match(tree, /status "Run updates".*Run 812 finished/)
    assert.match(tree, /alert "Urgent alarms".*P1 High/)
    assert.match(tree, /button "RESET UPDATES"/i)
    if (id.endsWith('issue-list')) {
      assert.match(tree, /table "Issues"/)
      assert.match(tree, /tab "Open · \d+" \[selected\]/i)
    } else if (id.endsWith('pr-detail')) {
      assert.match(tree, /link "Issue SG-192"/)
      assert.match(tree, /tab "Checks · 3" \[selected\]/i)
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
        if (!text.parentElement.checkVisibility() || text.parentElement.closest('details:not([open]) > :not(summary)')) continue
        const region = text.parentElement.closest('nav, main, header, .strip')
        const range = document.createRange()
        range.selectNodeContents(text)
        for (const rect of range.getClientRects()) {
          if (!rect.width || !rect.height) continue
          const hit = rects.find(r => r.region === region && Math.min(r.right, rect.right) - Math.max(r.left, rect.left) > 2 &&
            Math.min(r.bottom, rect.bottom) - Math.max(r.top, rect.top) > 2)
          if (hit) faults.push([hit.label, text.textContent])
          rects.push({ ...rect.toJSON(), region, label: text.textContent })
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
await browser.close()
if (!process.exitCode) console.log('All 24 accessibility checks passed.')
