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
  const source = readFileSync(file, "utf8")
  const data = parse(source.split(/^---$/m)[1])
  const get = name => data[`x-afakt-fault-${name}`]
  const detection = source.split("\n## Detection\n")[1].split("\n## ")[0].trim()
  return { path: `/knowledge/engineering/faults/${basename(file, ".md")}/`, detection, fenced: source.includes("``"), description: data.description, leadsTo: get("leads-to"), response: get("response"),
    critical: get("severity") === 4 || get("criticality") >= 6, tested: data["x-afakt-tests"].length > 0,
    retired: get("status") === "retired", system: basename(data["x-afakt-relations"]["handled-by"][0], ".yaml") }
})
const active = faults.filter(({ retired }) => !retired).length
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
  assert.ok(await page.locator(".page-title-band").getByText(`${active} faults`, { exact: true }).isVisible())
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
    // The result has the header's number, and counts the retired faults apart from it. The number beside the box leaves them out.
    const old = faults.filter(fault => fault.retired && test(fault)).length
    assert.equal(await box(group, name).locator("xpath=../span").textContent(), String(want.length - old), group)
    assert.equal(await result.textContent(), `${want.length - old} of ${active} faults${old ? ` and ${old} retired` : ""}`, group)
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
  assert.equal(await result.textContent(), `${both.length} of ${active} faults`)
  assert.deepEqual(await page.locator(".catalog h2:visible").allTextContents(), ["Server"])
  await accessible()
  await page.getByRole("button", { name: "Clear filters" }).press("Enter")
  assert.deepEqual(await shown(), paths(() => true))
  await page.waitForURL(url => url.href === list)

  // The browser's back button returns to the filtered list.
  await page.goto(address)
  await page.locator(`.catalog a[href="${both[0]}"]`).click()
  await page.waitForURL(new URL(both[0], list).href)
  await page.goBack()
  await page.waitForURL(address)
  await result.filter({ hasText: `${both.length} of ${active} faults` }).waitFor()
  assert.deepEqual(await shown(), both)
  assert.ok(await box("System", /^Server/).isChecked())
  await page.getByRole("button", { name: "Clear filters" }).click()

  // What people see finds a fault: words of its sections "Effect" and "Detection", an error's name, and a cell of a table.
  for (const [words, name] of [["disk full", "mac-disk-full"], ["mac-disk-full", "mac-disk-full"], ["the VM ended before its guest signed in", "guest-boot-fails"]]) {
    await search.fill(words)
    await page.waitForURL(url => url.searchParams.get("q") === words)
    assert.ok((await shown()).includes(`/knowledge/engineering/faults/${name}/`), words)
  }
  // So does the message that a page quotes under "Detection". The longest code there is a message, because commands and names are shorter.
  // A page without a message says "None".
  for (const { path, detection } of faults.filter(({ retired }) => !retired)) {
    const [message] = [...detection.matchAll(/(`+) ?(.+?) ?\1(?!`)/g)].map(([, , code]) => code).filter(code => /[ :-]/.test(code)).sort((a, b) => b.length - a.length)
    if (!message) {
      assert.match(detection, /^None\b/, `${path} quotes no message, so its Detection starts with "None"`)
      continue
    }
    await search.fill(message)
    await page.waitForURL(url => url.searchParams.get("q") === message)
    assert.ok((await shown()).includes(path), `${path}: ${message}`)
  }
  // A phone types a curly apostrophe.
  await search.fill("doesn't")
  await page.waitForURL(url => url.searchParams.get("q") === "doesn't")
  const straight = await shown()
  assert.ok(straight.length > 0 && straight.length < faults.length)
  await search.fill("doesn’t")
  await page.waitForURL(url => url.searchParams.get("q") === "doesn’t")
  assert.deepEqual(await shown(), straight)
  // The search has the text that a reader sees, without the marks and addresses of the Markdown. Only a message in a double fence has a backtick itself.
  const texts = await page.locator(".catalog li").evaluateAll(rows => rows.map(row => [row.querySelector("a").pathname, row.dataset.search]))
  assert.deepEqual(texts.filter(([, text]) => /\*\*|\]\(|\.md\b|\| -|<!--/.test(text)), [])
  assert.deepEqual(texts.filter(([path, text]) => text.includes("`") && !faults.find(fault => fault.path === path).fenced), [])

  // The words of a description find its fault, which leads back to the catalog.
  const { path, description } = faults.find(({ path }) => path.endsWith("/server-crash/"))
  await search.fill(description)
  await page.waitForURL(url => url.searchParams.get("q") === description)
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
  // The filters start closed, below the search, and one key opens them.
  const filters = page.locator(".catalog summary")
  assert.ok((await rows.first().boundingBox()).y < 2 * 844, "The first fault is on the first two screens")
  assert.ok(await search.isVisible())
  assert.equal(await filters.textContent(), "Filters")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  await accessible()
  await search.focus()
  await page.keyboard.press("Tab")
  await page.keyboard.press("Enter")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 5)
  await accessible()
  for (let i = 0; i < 2; i++) {
    await page.keyboard.press("Tab")
    await page.keyboard.press("Space")
  }
  assert.equal(await filters.textContent(), "Filters (2 in use)")
  await filters.press("Enter")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  // A shared address keeps them closed, and says that they're in use.
  await page.goto(address)
  assert.equal(await filters.textContent(), "Filters (2 in use)")
  assert.equal(await page.locator(".catalog fieldset:visible").count(), 0)
  assert.deepEqual(await shown(), both)
  // A wide screen has the groups open and no control for them.
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.locator(".catalog fieldset").last().waitFor()
  assert.equal(await filters.isVisible(), false)

  // Without scripts the whole list shows, and the filter doesn't.
  const plain = await browser.newPage({ javaScriptEnabled: false })
  await plain.goto(list)
  assert.equal(await plain.locator(".catalog li:visible").count(), faults.length)
  assert.equal(await plain.locator(".catalog search:visible").count(), 0)
  assert.ok(await plain.locator(".catalog").evaluate(catalog => catalog.lastElementChild.clientWidth === catalog.clientWidth), "The list has the full width")
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
