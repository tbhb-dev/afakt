// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { globSync, readFileSync } from "node:fs"
import { basename, join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"
import { parse } from "yaml"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")

const above = new Map(globSync("src/systems/*.yaml").map(file => [
  basename(file, ".yaml"), parse(readFileSync(file, "utf8"))["x-afakt-relations"]?.["part-of"]?.[0]?.replace(/\.yaml$/, "")]))
const within = (system, whole) => system === whole || (above.has(system) && within(above.get(system), whole))
const faults = globSync("src/content/docs/knowledge/engineering/faults/*.md").map(file => {
  const data = parse(readFileSync(file, "utf8").split(/^---$/m)[1])
  const get = name => data[`x-afakt-fault-${name}`]
  return { path: `/knowledge/engineering/faults/${basename(file, ".md")}/`, description: data.description, leadsTo: get("leads-to"), response: get("response"),
    critical: get("severity") === 4 || get("criticality") >= 6, tested: data["x-afakt-tests"].length > 0,
    retired: get("status") === "retired", system: basename(data["x-afakt-relations"]["handled-by"][0], ".yaml") }
})
const paths = test => faults.filter(test).map(({ path }) => path).sort()

const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const list = new URL("knowledge/engineering/faults/", server.resolvedUrls.local[0]).href
  const rows = page.locator(".catalog li:visible")
  const result = page.locator(".catalog [role=status]")
  const search = page.getByRole("searchbox", { name: "Search faults" })
  const box = (group, name) => page.getByRole("group", { name: group }).getByRole("checkbox", { name })
  const shown = () => rows.locator("a").evaluateAll(links => links.map(link => link.pathname).sort())
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }

  await page.goto(list)
  assert.deepEqual(await shown(), paths(() => true))
  assert.ok(await page.locator(".page-title-band").getByText(`${faults.filter(({ retired }) => !retired).length} faults`, { exact: true }).isVisible())
  assert.deepEqual(await page.locator(".catalog legend").allTextContents(), ["Leads to", "System", "Response", "Criticality", "Tested"])
  assert.equal(await page.getByRole("group", { name: "Criticality" }).getByRole("checkbox").count(), 1)
  await accessible()

  // Each group finds what the pages say. A system has the faults of the systems inside it.
  for (const [group, name, test] of [
    ["Leads to", /^A workload doesn't start/, ({ leadsTo }) => leadsTo === "cannot-start"],
    ["System", /^Command-line tool/, ({ system }) => within(system, "command-line-tool")],
    ["Response", /^Panic/, ({ response }) => response === "panic"],
    ["Criticality", /^Critical/, ({ critical }) => critical],
    ["Tested", /^Yes/, ({ tested }) => tested],
  ]) {
    await box(group, name).check()
    const want = paths(test)
    assert.ok(want.length > 0 && want.length < faults.length, group)
    assert.deepEqual(await shown(), want, group)
    assert.equal(await box(group, name).locator("xpath=../span").textContent(), String(want.length), group)
    await box(group, name).uncheck()
  }

  // The address keeps an effect and a system, by the keyboard alone, and "Clear filters" brings every fault back.
  await search.focus()
  for (const [group, name] of [["Leads to", /^A workload doesn't start/], ["System", /^Server/]]) {
    const wanted = await box(group, name).elementHandle()
    for (let i = 0; i < 40 && !await wanted.evaluate(node => node === document.activeElement); i++) await page.keyboard.press("Tab")
    await page.keyboard.press("Space")
  }
  const address = `${list}?leads-to=cannot-start&system=server`
  await page.waitForURL(url => url.href === address)
  const both = paths(({ leadsTo, system }) => leadsTo === "cannot-start" && within(system, "server"))
  assert.ok(both.length > 0)
  await page.reload()
  assert.equal(page.url(), address)
  assert.deepEqual(await shown(), both)
  assert.equal(await result.textContent(), `${both.length} of ${faults.length} faults`)
  assert.deepEqual(await page.locator(".catalog h2:visible").allTextContents(), ["Server"])
  await accessible()
  await page.getByRole("button", { name: "Clear filters" }).press("Enter")
  assert.deepEqual(await shown(), paths(() => true))
  await page.waitForURL(url => url.href === list)

  // The words of a description find its fault, which leads back to the catalog.
  const { path, description } = faults.find(({ path }) => path.endsWith("/server-crash/"))
  await search.fill(description)
  await page.waitForURL(/\?q=/)
  assert.ok((await shown()).includes(path))
  await page.locator(`.catalog a[href="${path}"]`).press("Enter")
  await page.waitForURL(new URL(path, list).href)
  await page.getByRole("navigation", { name: "Breadcrumbs" }).getByRole("link", { name: "Faults", exact: true }).click()
  await page.waitForURL(list)

  await search.fill("zzz")
  await result.filter({ hasText: "No faults match" }).waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(list)
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "No sideways scroll on a phone")
  await accessible()

  // Without scripts the whole list shows, and the filter doesn't.
  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(list)
  assert.equal(await plain.locator(".catalog li:visible").count(), faults.length)
  assert.equal(await plain.locator(".catalog search:visible").count(), 0)
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
