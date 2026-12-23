// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const list = new URL("knowledge/engineering/requirements/", server.resolvedUrls.local[0]).href
  const rows = page.locator(".catalog li:visible")
  const result = page.locator(".catalog [role=status]")
  const search = page.getByRole("searchbox", { name: "Search requirements" })
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }

  await page.goto(list)
  const total = await rows.count()
  assert.ok(total > 1)
  assert.equal(await result.textContent(), `${total} requirements`)
  await accessible()

  // Text and a part narrow the list, and the address keeps both.
  await search.fill("delete remove")
  await page.waitForURL(/\?q=delete\+remove$/)
  const found = await rows.count()
  assert.ok(found > 0 && found < total)
  assert.equal(await result.textContent(), `${found} of ${total} requirements`)
  await page.getByRole("checkbox", { name: /^Supervisor/ }).check()
  assert.equal(await result.textContent(), "No requirements match")
  assert.equal(await page.locator(".catalog h2:visible").count(), 0)
  await page.getByRole("button", { name: "Clear filters" }).click()
  assert.equal(await rows.count(), total)
  assert.equal(page.url(), list)
  assert.ok(await search.evaluate(node => node === document.activeElement), "Clearing puts focus back in the field")

  // A part includes the parts inside it, and an address with a filter applies it.
  await page.goto(`${list}?part=afakt%2Fcommand-line+tool`)
  assert.ok(await page.getByRole("checkbox", { name: /^Command-line tool/ }).isChecked())
  assert.ok(await rows.filter({ hasText: "the delete command shall" }).count())

  await rows.getByRole("link", { name: /remove every file of the workload/ }).click()
  await page.waitForURL(/\/delete-removes-files\/$/)
  assert.match(await page.locator("h1").textContent(), /^When a person deletes a workload, the delete command shall /)
  assert.match(await page.locator("main").textContent(), /Need: The operator needs to /)
  assert.ok(await page.getByRole("button", { name: /^Status: Draft\./ }).isVisible())
  await accessible()
  await page.getByRole("navigation", { name: "Breadcrumbs" }).getByRole("link", { name: "Requirements" }).click()
  await page.waitForURL(list)

  // The Markdown copies have the same rows and the same parts of a page.
  const copy = path => readFileSync(`dist/knowledge/engineering/requirements/${path}index.md`, "utf8")
  assert.equal(copy("").match(/^- \[/gm).length, total)
  assert.match(copy(""), /\]\(https:\/\/docs\.afakt\.dev\/knowledge\/engineering\/requirements\/delete-removes-files\/\)/)
  assert.match(copy("delete-removes-files/"), /## Why[\s\S]+- Need: The operator needs to [\s\S]+## Verification\n\n- /)

  // Without scripts the whole list shows, and the filter doesn't.
  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(list)
  assert.equal(await plain.locator(".catalog li:visible").count(), total)
  assert.equal(await plain.locator(".catalog search:visible").count(), 0)
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
