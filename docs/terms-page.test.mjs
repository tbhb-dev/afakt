// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const base = new URL("knowledge/terms/", server.resolvedUrls.local[0]).href
const browser = await chromium.launch()
try {
  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(base)
  const plainList = plain.locator("[data-term-list]")
  assert.equal(await plain.getByLabel("Filter terms").isVisible(), false)
  await plainList.getByRole("link", { name: "writer lease", exact: true }).click()
  assert.equal(await plain.locator("h1").textContent(), "writer lease")
  await plain.goBack()
  assert.ok(await plainList.getByRole("link", { name: "writer lease", exact: true }).isVisible())
  console.log("Without JavaScript: alphabetical list and writer lease link work.")
  await plain.close()

  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  await page.goto(base)
  const field = page.getByLabel("Filter terms")
  const status = page.locator("[data-term-filter]").getByRole("status")
  const names = () => page.locator("[data-term-results] dt a").allTextContents()
  await field.fill("lease")
  await status.filter({ hasText: /^2 of \d+ terms$/ }).waitFor()
  await page.getByLabel("Sessions").check()
  assert.deepEqual(await names(), ["owner lease", "writer lease"])
  await page.locator("[data-term-results]").getByRole("link", { name: "writer lease" }).click()
  await page.waitForURL(base + "writer-lease/")
  assert.ok(await page.getByRole("heading", { name: "Not the same as" }).isVisible())
  await page.goBack()
  await status.filter({ hasText: /^2 of \d+ terms$/ }).waitFor()
  assert.equal(await field.inputValue(), "lease")
  assert.equal(await page.getByLabel("Sessions").isChecked(), true)
  console.log("Lease filter + Sessions: owner lease, writer lease; Back restores both filters.")

  await page.getByRole("button", { name: "Clear filters" }).click()
  await status.filter({ hasText: /^\d+ terms$/ }).waitFor()
  assert.ok(await field.evaluate(node => node === document.activeElement))
  await field.fill("ACP")
  await status.filter({ hasText: /^\d+ of \d+ terms$/ }).waitFor()
  assert.equal((await names())[0], "Agent Client Protocol", "an exact alias ranks first")
  await field.fill("guest image")
  await page.locator("[data-term-results] dt a").filter({ hasText: "VM image" }).waitFor()
  assert.deepEqual(await names(), ["VM image"])
  await field.fill("zzz")
  await status.filter({ hasText: "No matches in this view" }).waitFor()
  await page.goto(base + "?q=lease&area=sessions")
  await status.filter({ hasText: /^2 of \d+ terms$/ }).waitFor()
  assert.deepEqual(await names(), ["owner lease", "writer lease"])

  for (const path of ["", "acp/", "link-generation/", "vm-image/", "container-image/"]) {
    await page.goto(base + path)
    await page.evaluate(axe.source)
    assert.deepEqual((await page.evaluate(() => axe.run())).violations.map(({ id, nodes }) => [id, nodes[0].html]), [], path)
  }
  assert.ok(await page.getByRole("heading", { name: "Not the same as" }).isVisible())
  const sidebar = page.locator(".sidebar-content")
  assert.deepEqual(await sidebar.locator("[aria-current=page]").allTextContents().then(all => all.map(text => text.trim())), ["container image"])
  await page.goto(new URL("knowledge/engineering/architecture/", server.resolvedUrls.local[0]).href)
  assert.equal(await sidebar.getByText("Agent Client Protocol").count(), 0)
  assert.equal(await sidebar.locator('a[href="/knowledge/terms/"]').count(), 1)
  await page.goto(base + "link-generation/")
  assert.ok(await page.locator(".page-status-badge", { hasText: "Draft" }).first().isVisible())

  await page.goto(base)
  const search = await page.evaluate(async () => {
    const { results } = await (await import("/pagefind/pagefind.js")).search("SVID")
    return Promise.all(results.map(async result => (await result.data()).url))
  })
  assert.equal(search[0], "/knowledge/terms/spiffe-verifiable-identity-document/")
  assert.ok(!search.includes("/knowledge/terms/") && !search.includes("/knowledge/terms/svid/"))
  // Starlight sets up Pagefind when the page goes idle. Opening search before then can leave the dialog empty.
  await page.locator("#starlight__search .pagefind-ui__search-input").waitFor({ state: "attached" })
  await page.keyboard.press("Control+k")
  await page.locator(".pagefind-ui__search-input").fill("SVID")
  const result = page.locator(".pagefind-ui__result").first().locator(".pagefind-ui__result-title a").first()
  await result.waitFor()
  assert.equal(await result.getAttribute("href"), search[0])
  await result.click()
  await page.waitForURL(base + "spiffe-verifiable-identity-document/")
  console.log("Site search SVID:", search[0])

  // One session with several searches. Starlight's own ranking numbers would put a requirement first for --rm.
  await page.goto(base)
  await page.locator("#starlight__search .pagefind-ui__search-input").waitFor({ state: "attached" })
  await page.keyboard.press("Control+k")
  const requirement = "/knowledge/engineering/requirements/command-line-tool/workload-commands/exec-command/exec-lost-output/"
  for (const [text, href, section] of [
    ["workload", "/knowledge/terms/workload/", "Knowledge › Terms"],
    ["exec", "/manual/reference/commands/afakt/afakt-workload-exec.1/", "Manual › Reference › Commands"],
    ["worker", "/knowledge/terms/worker/", "Knowledge › Terms"],
    ["--rm", "/manual/reference/commands/afakt/afakt-workload-run.1/", "Manual › Reference › Commands"],
    ["park", "/knowledge/terms/workspace-suspension/", "Knowledge › Terms"],
    ["exec-lost-output", requirement, "Knowledge › Engineering › Requirements"],
  ]) {
    await page.locator(".pagefind-ui__search-input").fill(text)
    await page.locator(".pagefind-ui__message").filter({ hasText: `for ${text}` }).waitFor()
    const first = page.locator(".pagefind-ui__result").first()
    await first.locator(".pagefind-ui__result-title a").first().waitFor()
    assert.equal(await first.locator(".pagefind-ui__result-title a").first().getAttribute("href"), href, text)
    const fields = (await first.locator(".pagefind-ui__result-tag:visible").allTextContents()).map(field => field.trim())
    assert.equal(fields.length, 1, `${text}: ${fields}`)
    assert.ok(fields[0].startsWith(`Section: ${section}`), `${text}: ${fields}`)
    if (text === "park") {
      const [title, excerpt] = await first.evaluate(node => [".pagefind-ui__result-title", ".pagefind-ui__result-inner > .pagefind-ui__result-excerpt"]
        .map(part => getComputedStyle(node.querySelector(part))).map(style => [style.backgroundColor, style.paddingInlineStart]))
      assert.deepEqual(excerpt, title, "An excerpt below the title is part of the card")
    }
    console.log(`Site search ${text}: ${href}, ${fields[0]}`)
  }
  await page.goto(base)
  for (const colorScheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme })
    await page.setViewportSize({ width: 320, height: 720 })
    await page.reload()
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    assert.ok(await page.locator("[data-term-list] nav a").evaluateAll(links => links.every(link => {
      const { width, height } = link.getBoundingClientRect()
      return width >= 24 && height >= 24
    })))
    await field.focus()
    await page.keyboard.press("Tab")
    assert.ok(await page.locator("[name=area]").first().evaluate(node => node === document.activeElement))
  }
  const copy = await (await page.request.get(base + "index.md")).text()
  assert.match(copy, /\[writer lease\]\(\/knowledge\/terms\/writer-lease\/index\.md\)/)
  assert.deepEqual(errors, [])
  console.log("Phone layout, keyboard, Markdown copy and accessibility checks passed.")
} finally {
  await browser.close()
  await server.close()
}
