// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"
import { parse } from "yaml"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")
const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const browser = await chromium.launch()
try {
  const folder = "src/rules/engineering"
  const total = readdirSync(folder, { recursive: true }).filter(file => file.endsWith(".yaml"))
    .reduce((count, file) => count + Object.keys(parse(readFileSync(join(folder, file), "utf8"))["x-afakt-rules"]).length, 0)
  const page = await browser.newPage({ viewport: { width: 375, height: 812 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const route = "knowledge/engineering/rules/"
  const list = new URL(route, server.resolvedUrls.local[0]).href
  const search = page.getByRole("search", { name: "Filter rules" })
  const topic = search.getByLabel("Topic")
  const level = search.getByLabel("Level")
  const verified = search.getByLabel("Verified by")
  const rows = page.locator("[data-rule]:visible")
  const ids = () => rows.evaluateAll(nodes => nodes.map(node => node.dataset.rule))
  const shell = (...numbers) => numbers.map(n => `shell-00${n}`)
  const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }

  await page.goto(list)
  assert.ok(await page.locator(".page-attributes").getByText(`${total} rules`, { exact: true }).isVisible())
  assert.equal(await rows.count(), total)
  assert.ok(await fits())
  await accessible()
  await topic.selectOption({ label: "Shell" })
  for (const [label, want] of [
    ["Review only", shell(1, 2, 6, 7, 8)],
    ["Program", shell(3, 4, 5)],
    ["Review", shell(1, 2, 3, 5, 6, 7, 8)],
    ["Any", shell(1, 2, 3, 4, 5, 6, 7, 8)],
  ]) {
    await verified.selectOption({ label })
    assert.deepEqual(await ids(), want)
    assert.equal(await search.getByRole("status").textContent(), `${want.length} rules`)
  }
  await level.selectOption("must")
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7))
  await level.selectOption("should")
  assert.deepEqual(await ids(), shell(1, 8))
  await verified.selectOption({ label: "Program" })
  assert.equal(await rows.count(), 0)
  assert.equal(await search.getByRole("status").textContent(), "No rules match")
  await search.getByRole("button", { name: "Clear filters" }).click()
  assert.equal(await rows.count(), total)

  await page.goto(`${list}?level=must&verification=unknown`)
  assert.equal(await level.inputValue(), "must")
  assert.equal(await verified.inputValue(), "")
  await topic.selectOption({ label: "Shell" })
  await page.reload()
  await search.waitFor()
  assert.equal(await topic.inputValue(), "shell")
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7))
  assert.equal(await page.locator('[data-rule="shell-005"] a').count(), 2)
  await rows.getByRole("link", { name: "shell-005" }).click()
  await page.waitForURL(`${list}shell/#shell-005`)
  assert.ok(await page.getByRole("heading", { name: "shell-005", exact: true }).isVisible())
  assert.ok(await fits())
  await accessible()
  await page.getByRole("link", { name: "temporary file standard" }).click()
  await page.waitForURL(`${list}temporary-files/`)
  await page.goBack()
  await page.goBack()
  await search.waitFor()
  assert.deepEqual(await ids(), shell(2, 3, 4, 5, 6, 7))
  // Same-document history changes also restore controls.
  await page.evaluate(() => history.pushState(null, "", "?level=should"))
  await page.evaluate(() => history.pushState(null, "", "?level=must"))
  await page.goBack()
  assert.deepEqual(await ids(), shell(1, 8))

  const noScript = await browser.newPage({ javaScriptEnabled: false })
  await noScript.goto(`${list}?topic=shell&level=should&verification=program`)
  assert.equal(await noScript.locator("[data-rule]:visible").count(), total)
  assert.ok(await noScript.locator("search[aria-label='Filter rules']").isHidden())

  const source = `https://docs.afakt.dev/${route}`
  const copy = path => readFileSync(`dist/${route}${path}index.md`, "utf8")
  const temporary = `[temporary file standard](${source}temporary-files/)`
  assert.ok(copy("").includes(`- [shell-005](${source}shell/#shell-005) (must) Follow the ${temporary}`))
  assert.match(copy("shell/"), /^## shell-005$/m)
  for (const text of [copy(""), copy("shell/")]) {
    assert.ok(text.includes(temporary))
    assert.match(text, /Program `@afakt_rules\/\/repo\/tests:mktemp_test` — The shell scripts/)
  }
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
