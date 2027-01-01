// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The catalogs look and work the same. A catalog that moves onto the shared component gets a line in the list.

import assert from "node:assert/strict"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")

const catalogs = [
  { path: "knowledge/engineering/faults/", things: "faults", word: "disk", filter: ["tested", "yes"] },
  { path: "knowledge/engineering/requirements/", things: "requirements", word: "delete", filter: ["from", "Need"] },
  { path: "knowledge/engineering/rules/", things: "rules", word: "secret", filter: ["level", "should"] },
  { path: "knowledge/design/rules/", things: "rules", word: "flag", filter: ["verification", "program"] },
  { path: "knowledge/engineering/schemas/", things: "schemas", word: "exec", filter: ["api", "guest"] },
  // A best match of a term names no part.
  { path: "knowledge/terms/", things: "terms", word: "lease", filter: ["status", "draft"], parts: false },
]

const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const address = path => new URL(path, server.resolvedUrls.local[0]).href
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }
  const rows = page.locator(".catalog li:visible")
  const result = page.locator(".catalog [role=status]")
  const clear = page.getByRole("button", { name: "Clear", exact: true })
  const headings = page.locator(".catalog :is(h2, h3, h4, h5, h6):visible")
  const listed = () => rows.locator("a").evaluateAll(links => links.map(link => link.getAttribute("href")))
  const marked = () => page.evaluate(() => [...CSS.highlights.get("catalog-match")].map(range => range.toString().toLowerCase()))

  for (const { path, things, word, filter: [name, value], parts = true } of catalogs) {
    await page.setViewportSize({ width: 1280, height: 900 })
    const list = address(path)
    await page.goto(list)
    const search = page.getByRole("searchbox", { name: `Search ${things}` })
    const total = await rows.count()
    const all = await listed()
    const whole = await headings.allTextContents()

    // The count shows before anyone filters, each heading has one, and each value of a filter has one.
    assert.match(await result.textContent(), new RegExp(`^All \\d+ ${things}( and \\d+ retired)?$`), path)
    assert.equal(await clear.count(), 0, path)
    assert.ok(whole.length && whole.every(heading => / \d+$/.test(heading)), `${path}: ${whole}`)
    assert.ok((await page.locator(".catalog fieldset label:visible span").allTextContents()).every(count => /^\d+$/.test(count)), path)
    const side = await page.locator(".catalog search").boundingBox()
    assert.ok(side.x + side.width < (await rows.first().boundingBox()).x, `${path}: the filters stand at the side`)
    assert.ok(!(await rows.locator(".page-status-badge").allTextContents()).includes("Approved"), path)
    assert.equal(await page.locator(".catalog [data-best]:visible").count(), 0, path)
    await accessible()

    // A group with more than seven values shows seven and the checked ones.
    for (const group of await page.locator(".catalog fieldset").all()) {
      const count = await group.locator("label").count()
      assert.ok(count > 0, path)
      assert.equal(await group.locator("label:visible").count(), Math.min(count, 7), path)
      // With eight, the checked one is the last, so there's no button to press.
      if (count <= 8) continue
      const last = await group.locator("input").last().getAttribute("value")
      const name = await group.getAttribute("name")
      await page.goto(`${list}?${new URLSearchParams({ [name]: last })}`)
      assert.equal(await group.locator("label:visible").count(), 8, `${path}: a checked value stays visible`)
      await group.getByRole("button", { name: `Show ${count - 8} more` }).press("Enter")
      assert.equal(await group.locator("label:visible").count(), count, path)
      assert.ok(await group.locator("input").nth(7).evaluate(node => node === document.activeElement), path)
      await clear.click()
      assert.equal(page.url(), list)
      await page.goto(list)
    }

    // A filter keeps the headings, and their numbers follow it. The address keeps the filter.
    const box = page.locator(`.catalog input[name="${name}"][value="${value}"]`)
    await box.check()
    const chosen = page.url()
    assert.notEqual(chosen, list)
    const some = await rows.count()
    assert.ok(some > 0 && some < total, path)
    assert.match(await result.textContent(), new RegExp(`^\\d+ of \\d+ ${things}`), path)
    for (const section of await page.locator(".catalog section[data-path]:visible").all()) {
      if (!await section.locator(":scope > :is(h2, h3, h4, h5, h6)").count()) continue
      const prefix = await section.getAttribute("data-path")
      const below = await page.locator(`.catalog li[data-path^="${prefix}"]:visible`).count()
      assert.equal(await section.locator(".number").textContent(), String(below), `${path}: ${prefix}`)
    }

    // A search shows one list, names the part of each row, and marks the words. The address keeps only the filter.
    await search.fill(word)
    await page.locator(".catalog .best").waitFor()
    assert.deepEqual(await headings.allTextContents(), ["Best matches"], path)
    assert.equal(page.url(), chosen)
    assert.equal(await clear.count(), 1)
    const clearBox = await clear.boundingBox()
    const resultBox = await result.boundingBox()
    assert.ok(clearBox.x > resultBox.x + resultBox.width - 1 && clearBox.y < resultBox.y + resultBox.height, `${path}: "Clear" is right of the count`)
    await search.fill("")
    await page.locator(".catalog .best").waitFor({ state: "hidden" })
    assert.equal(page.url(), chosen, `${path}: an empty field keeps the filters`)
    await clear.click()
    assert.deepEqual(await listed(), all, path)
    assert.deepEqual(await headings.allTextContents(), whole, path)

    await search.fill(word)
    await page.locator(".catalog .best").waitFor()
    const found = await listed()
    assert.ok(found.length > 1 && found.length < total, path)
    assert.ok((await rows.first().locator("a").textContent()).toLowerCase().includes(word), `${path}: the best match comes first`)
    assert.equal(await page.locator(".catalog li:visible .part:visible").count(), parts ? found.length : 0, path)
    assert.ok((await marked()).length && (await marked()).every(text => text === word), `${path}: ${await marked()}`)
    await accessible()

    // Going back brings the search back, and so does loading the page again.
    await rows.first().locator("a").click()
    await page.waitForURL(address(found[0]))
    for (const again of [() => page.goBack(), () => page.reload()]) {
      await again()
      await page.locator(".catalog .best").waitFor()
      assert.equal(await search.inputValue(), word, path)
      assert.deepEqual(await listed(), found, path)
    }

    // "Clear" removes the search and the filters.
    await box.check()
    await clear.click()
    assert.equal(await search.inputValue(), "")
    assert.equal(await page.locator(".catalog input:checked").count(), 0)
    assert.deepEqual(await listed(), all, path)
    assert.equal(page.url(), list)
    assert.deepEqual(await marked(), [])

    // A link with a search still works, and the search leaves the address.
    await page.goto(`${list}?q=${word}`)
    await page.waitForURL(list)
    assert.equal(await search.inputValue(), word)
    assert.deepEqual(await listed(), found, path)

    // On a phone, the filters start closed, and nothing scrolls sideways.
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto(`${list}?q=${word}`)
    await page.locator(".catalog .best").waitFor()
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${path}: no sideways scroll`)
    assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
    await accessible()
    await page.locator(".catalog summary").press("Enter")
    assert.ok(await page.locator(".catalog fieldset:visible").count() > 0, path)
    await accessible()

    // Without scripts the whole list and its count show, and the controls don't.
    const plain = await browser.newPage({ javaScriptEnabled: false })
    await plain.goto(list)
    assert.equal(await plain.locator(".catalog li:visible").count(), total, path)
    assert.match(await plain.locator(".catalog [role=status]").textContent(), /^All \d+ /)
    assert.equal(await plain.locator(".catalog :is(search, button, .best, [data-best]):visible").count(), 0, path)
    await plain.close()
  }

  // A line from a terminal finds the fault that quotes it, and the line stays out of the address.
  const list = address(catalogs[0].path)
  await page.goto(list)
  await page.getByRole("searchbox").first().fill("error: failure: server: listen on /tmp/example/s.sock: server-already-running: a program answers on this socket")
  await page.locator(".catalog .best").waitFor()
  assert.deepEqual(await listed(), ["/knowledge/engineering/faults/socket-left-behind/"])
  assert.equal(page.url(), list)
  const language = "knowledge/engineering/architecture/workflow-engine/language/"
  await page.setViewportSize({ width: 375, height: 812 })
  for (const slug of ["", "call/", "return/"]) {
    await page.goto(address(language + slug))
    const sidebar = page.locator(`.sidebar-content a[href^="/${language}"]`)
    assert.equal(await sidebar.count(), 1)
    assert.equal(await sidebar.getAttribute("aria-current"), "page")
    assert.equal(await sidebar.getAttribute("href"), "/" + language)
    if (!slug) {
      assert.equal(await page.locator(".catalog summary:visible").count(), 0)
      await accessible()
      await page.getByRole("searchbox", { name: "Search step kinds" }).fill("maxAttempts")
      await page.locator(".catalog .best").waitFor()
      assert.deepEqual(await listed(), ["/" + language + "call/"])
      continue
    }
    await accessible()
    for (const view of ["example", "semantics", "invariants", "source", "links"]) {
      await page.locator(`a[href="#view-${view}"]`).click()
      await page.locator("#view-" + view).waitFor()
      await accessible()
      if (view === "example") {
        await page.locator("#note-kind a").press("Enter")
        await page.locator("#field-kind:focus").waitFor()
      }
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      if (view === "semantics") {
        await page.locator(".trace button").last().click()
        await page.locator(".trace code:visible", { hasText: "(fix 1 2)" }).waitFor()
      }
    }
  }
  await page.goto(address(language + "call/#retry.maxAttempts"))
  await page.locator('[id="retry.maxAttempts"]').waitFor()
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
