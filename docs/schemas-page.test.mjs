// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The list of schemas and a page of each API. The names to look for come from the files.

import assert from "node:assert/strict"
import { globSync, readFileSync } from "node:fs"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")

// This test's folder is docs/, and the schemas are beside it.
const files = globSync(["../api/*/v*/*.json", "../api/*/*/v*/*.json"]).filter(file => !file.endsWith(".pkg.json")).map(file => file.replaceAll("\\", "/").slice("../api/".length))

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
  const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)

  const list = address("knowledge/engineering/schemas/")
  await page.goto(list)
  const rows = page.locator(".catalog li:visible")
  assert.equal(await rows.count(), files.length)
  for (const heading of ["Guest API", "Server API"]) assert.equal(await page.getByRole("heading", { level: 2, name: heading }).count(), 1)
  assert.equal(await page.locator("#starlight__sidebar a[aria-current=page]").textContent().then(text => text.trim()), "Schemas")
  await accessible()

  for (const api of ["guest", "server"]) {
    // The file with the most `$ref`s of this API.
    const source = file => readFileSync(`../api/${file}`, "utf8")
    const file = files.filter(file => file.startsWith(`${api}/`)).sort((a, b) => source(b).split('"$ref"').length - source(a).split('"$ref"').length)[0]
    const name = file.slice(file.lastIndexOf("/") + 1, -".json".length)
    const { title, $defs } = JSON.parse(source(file))
    const path = `knowledge/engineering/schemas/${file.replace(/\.json$/, "")}/`

    // A search finds a file by the name of a definition.
    await page.setViewportSize({ width: 1280, height: 900 })
    await page.goto(list)
    await page.getByRole("searchbox", { name: "Search schemas" }).fill(Object.keys($defs)[0])
    await page.locator(".catalog .best").waitFor()
    await rows.locator(`a[href="/${path}"]`).click()
    await page.waitForURL(address(path))

    assert.equal(await page.locator("h1").textContent(), name)
    assert.deepEqual(await page.locator(".breadcrumbs li").allTextContents().then(crumbs => crumbs.map(crumb => crumb.replace("›", "").trim())), ["Knowledge", "Engineering", "Schemas", name])
    assert.ok((await page.locator(".page-attributes").textContent()).includes(`${api === "guest" ? "Guest" : "Server"} API`), file)
    assert.ok((await page.locator(".page-lead").textContent()).startsWith(title), file)
    assert.equal(await page.locator(`a[href="https://raw.githubusercontent.com/tbhb-dev/afakt/main/api/${file}"]`).count(), 1)
    const code = page.locator(".schema-source code")
    assert.equal(await code.textContent(), source(file))
    for (const definition of Object.keys($defs)) assert.equal(await code.locator(`[id="${definition}"]`).count(), 1, `${file}: ${definition}`)
    const nav = await page.locator("starlight-toc a").evaluateAll(links => links.map(link => link.hash.slice(1)))
    assert.ok(nav.length > 1 && nav.slice(1).every(slug => Object.hasOwn($defs, slug)), `${file}: ${nav}`)
    await accessible()

    // Each `$ref` in the source leads to its definition.
    const links = await code.locator("a").evaluateAll(links => links.map(link => link.getAttribute("href")))
    assert.equal(links.length, source(file).split('"$ref"').length - 1, file)
    for (const href of new Set(links)) {
      await page.goto(address(path))
      await code.locator(`a[href="${href}"]`).first().click()
      await page.waitForURL(address(href))
      assert.ok(await page.locator(".schema-source span:target").isVisible(), `${file}: ${href}`)
    }

    // A phone doesn't scroll sideways.
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto(address(path))
    assert.ok(await fits(), `${path}: no sideways scroll`)
    await accessible()

    const plain = await browser.newPage({ javaScriptEnabled: false, viewport: { width: 390, height: 844 } })
    await plain.goto(address(path))
    assert.equal(await plain.locator(".schema-source code").textContent(), source(file))
    assert.equal(await plain.locator(".schema-source a:visible").count(), links.length)
    await plain.goto(list)
    assert.equal(await plain.locator(".catalog li:visible").count(), files.length)
    await plain.close()
  }
  await page.goto(list)
  assert.ok(await fits(), "the list: no sideways scroll")
  await accessible()
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
