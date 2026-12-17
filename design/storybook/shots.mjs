import { chromium } from 'playwright'
import { preview } from 'vite'
import fs from 'node:fs'

const server = await preview({
  build: { outDir: 'storybook-static' },
  preview: { host: '127.0.0.1' },
})
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const entries = JSON.parse(
    fs.readFileSync('storybook-static/index.json'),
  ).entries
  fs.mkdirSync('storybook-shots', { recursive: true })
  for (const { id, type } of Object.values(entries)) {
    if (type !== 'story') continue
    await page.goto(
      server.resolvedUrls.local[0] + 'iframe.html?viewMode=story&id=' + id,
    )
    await page.waitForSelector('#storybook-root > *', { timeout: 10000 })
    await page.evaluate(() => document.fonts.ready)
    await page.evaluate(
      () =>
        new Promise((done) =>
          requestAnimationFrame(() => requestAnimationFrame(done)),
        ),
    )
    await page.screenshot({
      path: 'storybook-shots/' + id + '.png',
      fullPage: true,
    })
    console.log(id)
  }
} finally {
  await browser.close()
  await server.close()
}
