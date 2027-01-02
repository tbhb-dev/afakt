// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The card of a term on the built site: with a mouse, with the keyboard, with a finger, and without JavaScript.

import assert from "node:assert/strict"
import { globSync, readFileSync } from "node:fs"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { parse } from "parse5"
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")

const read = path => readFileSync(join("dist", path, "index.html"), "utf8")
const all = (node, found) => [...(found(node) ? [node] : []), ...(node.childNodes ?? []).flatMap(child => all(child, found))]
const attr = (node, name) => node.attrs?.find(attr => attr.name === name)?.value

// No page has a mark in a diagram, in code, in hidden HTML, or in the words of a heading.
let diagrams = 0
for (const file of globSync("**/index.html", { cwd: "dist" })) {
  const html = readFileSync(join("dist", file), "utf8")
  if (!html.includes("data-term=")) continue
  const tree = parse(html)
  if (html.includes("data-d2")) diagrams++
  for (const node of all(tree, node => ["svg", "picture", "pre", "code"].includes(node.tagName) ||
    attr(node, "data-d2-links") !== undefined || attr(node, "hidden") !== undefined)) {
    assert.equal(all(node, child => attr(child, "data-term") !== undefined).length, 0, `${file}: ${node.tagName}`)
  }
  for (const node of all(tree, node => /^h[1-6]$/.test(node.tagName))) {
    assert.equal(all(node, child => child.tagName === "span" && attr(child, "data-term") !== undefined).length, 0, file)
  }
}
assert.ok(diagrams, "A page with marks has a D2 diagram")

const fromMarkdown = "knowledge/engineering/architecture/agents/execution"
// A topic of the rules comes from a YAML record.
const fromRecord = globSync("knowledge/engineering/rules/**/index.html", { cwd: "dist" }).sort()
  .find(file => read(file.slice(0, -11)).split(' data-term-first=""').length > 3 && file.split("/").length > 4).slice(0, -11)
console.log(fromRecord)
const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const base = server.resolvedUrls.local[0]
const browser = await chromium.launch()
const uses = "span[data-term-first]:not([data-term-rest])"

async function violations(page) {
  await page.addScriptTag({ content: axe.source })
  return page.evaluate(async () => (await window.axe.run({ include: [".sl-markdown-content", ".term-card"] }))
    .violations.map(({ id, nodes }) => `${id}: ${nodes.map(node => node.target).join(" ")}`))
}

try {
  for (const path of [fromMarkdown, fromRecord]) for (const colorScheme of ["light", "dark"]) {
    const page = await browser.newPage({ reducedMotion: "reduce" })
    await page.addInitScript(mode => localStorage.setItem("starlight-theme", mode), colorScheme)
    await page.clock.install()
    await page.goto(base + path + "/")
    const card = page.locator(".term-card"), words = page.locator(uses), word = words.first()
    const pause = async () => {
      const open = await card.isVisible()
      await page.clock.pauseAt(await page.evaluate(() => Date.now()) + 5000)
      assert.equal(await card.isVisible(), open, "Pausing the clock doesn't open or close the card")
    }
    const definition = await word.evaluate(node => document.getElementById(node.getAttribute("aria-describedby")).textContent)
    assert.ok(definition.endsWith("."), "A screen reader gets the definition as the word's description")
    assert.equal(await page.locator("[data-term]").count() > await page.locator("[data-term][tabindex]").count(),
      await page.locator("span[data-term]:not([data-term-first])").count() > 0, "Later uses take no focus")
    const at = async () => word.evaluate(node => getComputedStyle(node).textDecorationStyle)
    assert.equal(await at(), "dotted")
    assert.equal(await word.evaluate(node => getComputedStyle(node).cursor), "help")

    // Focus and the keyboard, before the mouse has done anything.
    await word.focus()
    await card.waitFor()
    assert.ok((await card.textContent()).includes(definition))
    await page.keyboard.press("Tab")
    assert.ok(await card.evaluate(node => node.contains(document.activeElement)), "Tab goes to the card's links")
    // Leaving with the mouse doesn't close a card that holds keyboard focus.
    await pause()
    await card.hover()
    await page.mouse.move(0, 0)
    await page.clock.runFor(300)
    assert.ok(await card.isVisible(), "Mouse leave keeps a keyboard-focused card open")
    await page.clock.resume()
    await page.keyboard.press("Shift+Tab")
    assert.ok(await word.evaluate(node => node === document.activeElement))
    await page.keyboard.press("Escape")
    await card.waitFor({ state: "hidden" })
    assert.ok(await word.evaluate(node => node === document.activeElement))
    await page.keyboard.press("Enter")
    await card.waitFor()
    assert.deepEqual(await violations(page), [], `${path} ${colorScheme}`)
    await page.keyboard.press("Escape")
    await word.blur()

    // The mouse: after a short delay, until it has left the word and the card.
    await pause()
    await word.hover()
    await page.clock.runFor(200)
    await page.mouse.move(0, 0)
    await page.clock.runFor(200)
    assert.ok(await card.isHidden(), "A mouse that passes over opens nothing")
    await word.hover()
    await page.clock.runFor(299)
    assert.ok(await card.isHidden())
    await page.clock.runFor(1)
    assert.ok(await card.isVisible())
    await card.locator("a").last().hover()
    await page.clock.runFor(400)
    assert.ok(await card.isVisible())
    await page.mouse.move(0, 0)
    await page.clock.runFor(199)
    assert.ok(await card.isVisible())
    await page.clock.runFor(1)
    assert.ok(await card.isHidden())
    await page.clock.resume()

    // One card at a time.
    await word.click()
    await words.nth(1).evaluate(node => node.click())
    assert.equal(await page.locator(".term-card:popover-open").count(), 1)
    assert.equal(await page.locator("[data-term-open]:not([data-term-rest])").count(), 1)
    await page.mouse.click(2, 300)
    await card.waitFor({ state: "hidden" })
    await page.locator("[data-term-open]").first().waitFor({ state: "detached" })

    await page.emulateMedia({ media: "print" })
    assert.equal(await word.evaluate(node => getComputedStyle(node).textDecorationLine), "none")
    await page.close()
  }

  // A finger, in a narrow window.
  for (const path of [fromMarkdown, fromRecord]) {
    const page = await browser.newPage({ viewport: { width: 360, height: 740 }, hasTouch: true, isMobile: true })
    await page.goto(base + path + "/")
    const card = page.locator(".term-card")
    assert.equal(await page.locator("span[data-term]:not([data-term-first])").first()
      .evaluate(node => getComputedStyle(node).cursor), "pointer")
    for (const index of [0, 1, 2]) {
      await page.locator(uses).nth(index).tap()
      await card.waitFor()
      const { x, width } = await card.boundingBox()
      assert.ok(x >= 0 && x + width <= 360, `${path}: the card from ${x} to ${x + width} is in the window`)
      await page.touchscreen.tap(2, 2)
      await card.waitFor({ state: "hidden" })
    }
    await page.locator(uses).first().tap()
    const open = card.getByRole("link", { name: "Open the term" })
    const href = await open.getAttribute("href")
    await open.tap()
    await page.waitForURL(url => url.pathname === href)
    await page.close()
  }

  // Tab on an author-written link goes on to the page's next focusable element, not into the card.
  const authored = await browser.newPage()
  await authored.goto(base + fromMarkdown + "/")
  const authorLink = authored.locator(".sl-markdown-content a[data-term]:visible").first()
  const authorCard = authored.locator(".term-card")
  await authorLink.focus()
  await authorCard.waitFor()
  await authored.keyboard.press("Tab")
  assert.ok(await authorCard.evaluate(node => !node.contains(document.activeElement)), "Tab skips the card on an authored link")
  assert.equal(await authorLink.getAttribute("data-term-open"), null)
  await authorLink.focus()
  await authorCard.waitFor()
  await authored.keyboard.press("Shift+Tab")
  await authorCard.waitFor({ state: "hidden" })
  // Shift+Tab from a card opened on a non-first (unfocusable) mark doesn't trap focus.
  const later = authored.locator("span[data-term]:not([data-term-first])").first()
  await later.click()
  await authorCard.waitFor()
  await authorCard.locator("a").first().focus()
  await authored.keyboard.press("Shift+Tab")
  assert.ok(await authorCard.evaluate(node => !node.contains(document.activeElement)), "Shift+Tab leaves a card from a later use")
  assert.equal(await later.getAttribute("data-term-open"), null)
  await authored.close()

  // The term lists get neither marks nor cards; a single term's page keeps them.
  const listPage = await browser.newPage()
  for (const path of ["knowledge/terms", "knowledge/terms/drafts"]) {
    await listPage.goto(base + path + "/")
    assert.equal(await listPage.locator("[data-term], script[data-term-cards], .term-card").count(), 0, path)
  }
  await listPage.goto(base + "knowledge/terms/agent/")
  assert.ok(await listPage.locator(uses).count() > 0, "A single term page keeps marks")
  await listPage.locator(uses).first().click()
  await listPage.locator(".term-card").waitFor()
  await listPage.close()

  // A link that an author wrote goes to its page with one tap.
  const page = await browser.newPage({ hasTouch: true, isMobile: true })
  await page.goto(base + fromMarkdown + "/")
  const link = page.locator(".sl-markdown-content a[data-term]:visible").first()
  const href = await link.evaluate(node => node.href)
  await link.tap()
  await page.waitForURL(href)

  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(base + fromMarkdown + "/")
  const word = plain.locator(uses).first()
  assert.equal(await word.evaluate(node => getComputedStyle(node).textDecorationLine), "none")
  assert.equal(await plain.locator("span[data-term][tabindex]").count(), 0)
} finally {
  await browser.close()
  await server.close()
}
