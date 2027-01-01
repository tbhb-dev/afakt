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
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 375, height: 812 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  await page.goto(new URL("knowledge/engineering/architecture/workflow-engine/control-flow/", server.resolvedUrls.local[0]).href)
  const panel = page.getByRole("region", { name: "Compare guard placement" })
  await panel.scrollIntoViewIfNeeded()
  await page.locator("astro-island:not([ssr])").filter({ has: panel }).waitFor()
  const button = name => panel.getByRole("button", { name, exact: true })
  const route = panel.getByRole("group", { name: "Route guard" })
  const step = panel.getByRole("group", { name: "Step guard" })
  await button("Bypass publish").press("Enter")
  await panel.getByText("Go straight to archive.").waitFor()
  await button("Next →").click()
  await panel.getByText("Record a skip and go to archive.").waitFor()
  assert.match(await route.innerText(), /0 visits · 0 attempts/)
  assert.match(await step.innerText(), /1 visit · 0 attempts/)
  await button("Restart").click()
  assert.ok(await button("← Back").isDisabled())
  await button("Approved").click()
  await button("Next →").click()
  await button("Next →").click()
  await panel.getByText("Close the visit and go to notify.").waitFor()
  for (const path of [route, step]) assert.match(await path.innerText(), /1 visit · 1 attempt/)
  await button("← Back").click()
  await panel.getByText("Start the first attempt.").waitFor()
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth))
  await page.evaluate(axe.source)
  const violations = await panel.evaluate(async el => (await axe.run(el)).violations.map(v => v.id))
  assert.deepEqual(violations, [])
  // The second navigation targets the fragment already in the address bar.
  const summary = page.getByText("Example 1. Publish a patch", { exact: true })
  for (let i = 0; i < 2; i++) {
    await summary.press("Enter")
    assert.equal(await panel.isVisible(), false)
    await page.getByRole("link", { name: "publication example", exact: true }).click()
    await panel.waitFor()
    await panel.getByText("Start the first attempt.").waitFor()
  }
  await page.getByRole("link", { name: "patch example in Abstract syntax" }).click()
  await page.waitForURL("**/abstract-syntax/#example-repair-cycle")
  await page.getByText("Example 1. A repair cycle", { exact: true }).waitFor()
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
