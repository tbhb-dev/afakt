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

  const titleSize = () => page.locator("h1").evaluate(title => parseFloat(getComputedStyle(title).fontSize))
  await page.goto(list)
  const listSize = await titleSize()
  const total = await rows.count()
  assert.ok(total > 1)
  // The header has the number of requirements and the description of the system.
  const band = page.locator(".page-title-band")
  assert.ok(await band.getByText(`${total} requirements`, { exact: true }).isVisible())
  assert.match(await band.locator(".page-lead").textContent(), /^A software factory\. /)
  await accessible()

  await rows.getByRole("link", { name: /remove every file of the workload/ }).click()
  await page.waitForURL(`${list}command-line-tool/workload-commands/delete-command/delete-removes-files/`)
  assert.match(await page.locator("h1").textContent(), /^When a person deletes a workload, the delete command shall /)
  assert.ok(await titleSize() < listSize, "A sentence as the title has smaller text")
  assert.match(await page.locator("main").textContent(), /Need: The operator needs to /)
  assert.ok(await page.getByRole("button", { name: /^Status: Draft\./ }).isVisible())
  // The sidebar has no link to this page, so it stays open at the list.
  const current = page.locator('.sidebar-content [aria-current="page"]:visible')
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Requirements"])
  await accessible()
  // The index of a system has the requirements of the systems below it too, under smaller headings.
  const breadcrumbs = page.getByRole("navigation", { name: "Breadcrumbs" })
  await breadcrumbs.getByRole("link", { name: "command-line-tool" }).click()
  await page.waitForURL(`${list}command-line-tool/`)
  assert.equal(await page.locator("h1").textContent(), "Requirements for the command-line tool")
  assert.equal(await page.locator(".catalog").getByRole("heading", { level: 2, name: "Workload commands" }).count(), 1)
  assert.equal(await page.locator(".catalog").getByRole("heading", { level: 3, name: "Delete command" }).count(), 1)
  assert.ok(await rows.count() < total)
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Requirements"])
  await accessible()
  await breadcrumbs.getByRole("link", { name: "Requirements" }).click()
  await page.waitForURL(list)

  // A requirement leads to its need, and the need leads back.
  await page.goto(`${list}command-line-tool/workload-commands/delete-command/delete-removes-files/`)
  await page.getByRole("link", { name: /alongside whatever else runs there/ }).click()
  await page.waitForURL(/\/knowledge\/product\/needs\/#desktop-and-commodity-compute$/)
  await accessible()
  assert.match(await band.locator(".page-attributes").textContent(), /\d+ needs/)
  const needs = page.locator(".needs section")
  assert.ok(await needs.filter({ hasText: "No requirements come from this yet." }).count())
  await needs.filter({ has: page.locator("#desktop-and-commodity-compute") }).getByRole("link", { name: /remove every file of the workload/ }).click()
  await page.waitForURL(/\/delete-removes-files\/$/)

  // A constraint works the same way.
  await page.goto(`${list}supervisor/control-socket-path/`)
  await page.getByRole("link", { name: /^macOS allows 103 bytes/ }).click()
  await page.waitForURL(/\/knowledge\/engineering\/constraints\/#macos-unix-socket-path$/)
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Constraints"])
  await accessible()
  const limits = await page.locator(".constraints section").count()
  assert.ok(await band.getByText(`${limits} constraint${limits === 1 ? "" : "s"}`, { exact: true }).isVisible())
  const limit = page.locator(".constraints section").filter({ has: page.locator("#macos-unix-socket-path") })
  assert.ok(await limit.getByRole("link", { name: /^XNU, / }).isVisible())
  await limit.locator("ul").getByRole("link").first().click()
  await page.waitForURL(/\/control-socket-path\/$/)

  // A requirement leads to the page of its system, which has the systems around it and a link to its requirements.
  await page.goto(`${list}command-line-tool/workload-commands/delete-command/delete-removes-files/`)
  await page.locator("main dd").getByRole("link", { name: "command-line tool", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/systems\/command-line-tool\/$/)
  assert.equal(await page.locator("h1").textContent(), "Command-line tool")
  assert.ok(await page.getByRole("button", { name: /^Status: Draft\./ }).isVisible())
  assert.deepEqual(await current.allTextContents().then(all => all.map(text => text.trim())), ["Systems"])
  assert.equal(await page.locator("main li li").getByRole("link", { name: "Delete command", exact: true }).count(), 1)
  await accessible()
  await page.locator("main").getByRole("link", { name: "afakt", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/systems\/$/)
  assert.equal(await page.locator("main li li li").getByRole("link", { name: "Delete command", exact: true }).count(), 1)
  await accessible()
  await page.locator("main").getByRole("link", { name: `${total} requirements`, exact: true }).click()
  await page.waitForURL(list)
  await page.getByRole("link", { name: "About afakt", exact: true }).click()
  await page.waitForURL(/\/knowledge\/engineering\/systems\/$/)

  // The Markdown copies have the same rows and the same parts of a page.
  const copy = path => readFileSync(`dist/knowledge/engineering/requirements/${path}index.md`, "utf8")
  assert.equal(copy("").match(/^- \[/gm).length, total)
  assert.match(copy("command-line-tool/"), /^## Workload commands\n\n[\s\S]*^### Delete command\n\n- \[/m)
  assert.match(copy(""), /\]\(https:\/\/docs\.afakt\.dev\/knowledge\/engineering\/requirements\/command-line-tool\/workload-commands\/delete-command\/delete-removes-files\/\)/)
  assert.match(copy("command-line-tool/workload-commands/delete-command/delete-removes-files/"), /## Why[\s\S]+- Need: \[The operator needs to [\s\S]+## Verification\n\n- /)

  assert.match(readFileSync("dist/knowledge/engineering/constraints/index.md", "utf8"), /## macOS allows 103 bytes for the path of a Unix socket\n\nA longer path fails [\s\S]+\*\*Source:\*\* \[XNU, [\s\S]+\n- \[/)
  assert.match(readFileSync("dist/knowledge/engineering/systems/index.md", "utf8"), /\n- \[Command-line tool\]\(\S+\): [\s\S]+\n  - \[Workload commands\]\(\S+\): [\s\S]+\n    - \[Delete command\]\(/)
  assert.match(readFileSync("dist/knowledge/product/needs/index.md", "utf8"), /## Easy to run\n\nThe operator needs to [\s\S]+\n- \[When `create` ends/)

  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
