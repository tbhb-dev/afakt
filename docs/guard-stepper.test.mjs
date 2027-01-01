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
const papers = {
  controlFlow: {
    key: "workflow-patterns", label: "Russell et al., 2006, pattern 4",
    url: "https://research.tue.nl/p/en/research-outputs/workflow-control-flow-patterns-a-revised-view",
  },
  abstractSyntax: {
    key: "rfc6901", label: "Bryan et al., 2013, sec. 6",
    url: "https://www.rfc-editor.org/rfc/rfc6901.html",
  },
}
try {
  const page = await browser.newPage({ viewport: { width: 375, height: 812 } })
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const address = path => new URL(path, server.resolvedUrls.local[0]).href
  const checkAccessible = async () => {
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), page.url())
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run({
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22a", "wcag22aa"] },
    }))
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [], page.url())
  }
  const activate = async link => {
    await link.focus()
    await page.keyboard.press("Shift+Tab")
    await page.keyboard.press("Tab")
    assert.ok(await link.evaluate(el => el === document.activeElement && el.matches(":focus-visible")))
    await page.keyboard.press("Enter")
  }
  const checkReference = async ({ key, url }) => {
    const id = "ref-" + key
    const source = page.locator("#" + id).getByRole("link", { name: url, exact: true })
    assert.equal(await source.getAttribute("href"), url)
    await page.waitForFunction(id => {
      const reference = document.getElementById(id).getBoundingClientRect()
      const header = document.querySelector("header.header").getBoundingClientRect()
      return reference.top >= header.bottom && reference.bottom <= innerHeight
    }, id)
  }
  const followCitation = async paper => {
    await activate(page.getByRole("main").getByRole("link", { name: paper.label, exact: true }))
    await page.waitForURL(`**/#ref-${paper.key}`)
    await checkReference(paper)
  }

  await page.goto(address("knowledge/engineering/architecture/workflow-engine/control-flow/"))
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
  await checkAccessible()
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
  await followCitation(papers.controlFlow)
  await page.getByRole("link", { name: "patch example in Abstract syntax" }).click()
  await page.waitForURL("**/abstract-syntax/#example-repair-cycle")
  await page.getByText("Example 1. A repair cycle", { exact: true }).waitFor()
  await checkAccessible()
  await followCitation(papers.abstractSyntax)
  await page.goto(address("knowledge/engineering/architecture/workflow-engine/dynamic-semantics/#example-lifecycle"))
  const life = page.getByRole("region", { name: "Call lifecycle" })
  await page.getByText("Example 1. Refresh a cached value", { exact: true }).click()
  const map = page.getByRole("region", { name: "Step lifecycle model" })
  await map.scrollIntoViewIfNeeded()
  await page.locator("astro-island:not([ssr])").filter({ has: map }).waitFor()
  const phase = name => map.getByRole("button", { name, exact: true })
  assert.equal(await phase("Before retry").getAttribute("aria-description"), "Lifecycle hook")
  assert.equal(await phase("Wait to retry").getAttribute("aria-description"), null)
  const successors = () => map.locator('[data-next="true"]').allTextContents()
  assert.deepEqual(await successors(), ["Before execution", "On skip"])
  const fields = region => region.locator(".phase-details details:first-child dd").allTextContents()
  assert.deepEqual((await fields(map)).slice(0, 4), [
    "Guard expression and visit input", "True to execute or false to skip", "None", "None in this model",
  ])
  assert.match((await fields(map))[4], /False is a valid decision/)
  await phase("Execute").click()
  assert.match((await fields(map))[4], /lost reply.*uncertain/)
  assert.match((await fields(map))[3], /external data/)
  await phase("After execution").press("Enter")
  assert.deepEqual(await successors(), ["Before retry", "Before output"])
  await phase("Before retry").click()
  assert.deepEqual(await successors(), ["Wait to retry"])
  await phase("Wait to retry").click()
  await map.getByText("Contract", { exact: true }).press("Enter")
  await map.getByRole("link", { name: "INV-009" }).waitFor()
  await map.getByText("Durability", { exact: true }).click()
  await map.getByText(/Retain the absolute wake time/).waitFor()
  await map.getByText("Simulation and verification", { exact: true }).click()
  await map.getByText(/Advance virtual time/).waitFor()
  assert.deepEqual(await successors(), ["Retry due"])
  assert.match((await fields(map))[3], /Temporal timer/)
  await phase("Retry due").click()
  await map.getByText(/Resume just before/).waitFor()
  assert.deepEqual(await successors(), ["Before execution"])
  await phase("On skip").click()
  assert.deepEqual(await successors(), ["Before output", "Before completion"])
  await phase("After output").click()
  assert.deepEqual(await successors(), ["Before completion"])
  await phase("After completion").click()
  assert.deepEqual(await successors(), ["Select route"])
  await phase("Limit route").click()
  assert.deepEqual(await successors(), [])
  assert.equal(await map.locator("xpath=ancestor::details").count(), 0)
  assert.ok(await map.evaluate(el => el.scrollWidth <= el.clientWidth))
  await page.getByText("Example 1. Refresh a cached value", { exact: true }).click()
  await life.scrollIntoViewIfNeeded()
  await page.locator("astro-island:not([ssr])").filter({ has: life }).waitFor()
  const choose = name => life.getByRole("button", { name }).click()
  const status = life.locator("[aria-live]")
  await choose(/Complete visit/)
  assert.match(await status.innerText(), /Succeeded/)
  await choose(/^Retry$/)
  assert.equal(await life.getByRole("button", { name: /Bind input/ }).count(), 1)
  await choose(/Before execution.*Attempt 2/)
  assert.match(await status.innerText(), /Visits added 1 · Attempts 2/)
  await choose(/Call.*Attempt 1/)
  assert.equal((await fields(life))[1], "Transient error")
  await choose(/Call.*Attempt 2/)
  assert.equal((await fields(life))[1], "Refresh result")
  await choose(/^Skip$/)
  await choose(/Complete visit/)
  assert.match(await status.innerText(), /Visits added 1 · Attempts 0/)
  assert.match(await status.innerText(), /Skipped/)
  assert.equal((await fields(life))[1], "Skipped with the cached value")
  await choose(/After output/)
  assert.match(await status.innerText(), /Attempts 0/)
  await choose(/^Skip without output$/)
  await choose(/On skip/)
  assert.equal((await fields(life))[4], "No skip binding runs.")
  assert.equal(await life.getByRole("button", { name: /Before output/ }).count(), 0)
  await choose(/Complete visit/)
  assert.match(await status.innerText(), /Skipped with no output/)
  assert.equal((await fields(life))[1], "Skipped without output")
  await choose(/^At limit$/)
  await choose(/Next →/)
  assert.match(await status.innerText(), /Visits added 0 · Attempts 0/)
  await choose(/^Retry$/)
  await checkAccessible()


  await page.goto(address("knowledge/bibliography/"))
  await page.getByRole("heading", { name: "Bibliography", exact: true }).waitFor()
  await checkAccessible()
  for (const paper of Object.values(papers)) {
    await page.goto(address(`knowledge/bibliography/#ref-${paper.key}`))
    await checkReference(paper)
  }
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
