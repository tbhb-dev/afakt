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
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }

  await page.goto(list)
  const total = await rows.count()
  assert.ok(total > 1)
  await accessible()

  await rows.getByRole("link", { name: /remove every file of the workload/ }).click()
  await page.waitForURL(/\/delete-removes-files\/$/)
  assert.match(await page.locator("h1").textContent(), /^When a person deletes a workload, the delete command shall /)
  assert.match(await page.locator("main").textContent(), /Need: The operator needs to /)
  assert.ok(await page.getByRole("button", { name: /^Status: Draft\./ }).isVisible())
  // The sidebar has no link to this page, so it stays open at the list.
  const current = page.locator('.sidebar-content [aria-current="page"]:visible')
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Requirements"])
  await accessible()
  await page.getByRole("navigation", { name: "Breadcrumbs" }).getByRole("link", { name: "Requirements" }).click()
  await page.waitForURL(list)

  // A requirement leads to its need, and the need leads back.
  await page.goto(`${list}delete-removes-files/`)
  await page.getByRole("link", { name: /alongside whatever else runs there/ }).click()
  await page.waitForURL(/\/knowledge\/product\/needs\/#desktop-and-commodity-compute$/)
  await accessible()
  const needs = page.locator(".needs section")
  assert.ok(await needs.filter({ hasText: "No requirements come from this yet." }).count())
  await needs.filter({ has: page.locator("#desktop-and-commodity-compute") }).getByRole("link", { name: /remove every file of the workload/ }).click()
  await page.waitForURL(/\/delete-removes-files\/$/)

  // The Markdown copies have the same rows and the same parts of a page.
  const copy = path => readFileSync(`dist/knowledge/engineering/requirements/${path}index.md`, "utf8")
  assert.equal(copy("").match(/^- \[/gm).length, total)
  assert.match(copy(""), /\]\(https:\/\/docs\.afakt\.dev\/knowledge\/engineering\/requirements\/delete-removes-files\/\)/)
  assert.match(copy("delete-removes-files/"), /## Why[\s\S]+- Need: \[The operator needs to [\s\S]+## Verification\n\n- /)

  assert.match(readFileSync("dist/knowledge/product/needs/index.md", "utf8"), /## Easy to run\n\nThe operator needs to [\s\S]+\n- \[When `create` ends/)

  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
