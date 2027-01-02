// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The pages of records look the same. A type of record that moves onto the shared component gets a line in the list.

import assert from "node:assert/strict"
import { join } from "node:path"
import { pathToFileURL } from "node:url"
import axe from "axe-core"
import { preview } from "vite"

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import("playwright")

const records = [
  {
    path: "knowledge/engineering/requirements/command-line-tool/workload-commands/delete-command/delete-removes-files/",
    id: "delete-removes-files",
    labels: ["ID", "Part of afakt", "Comes from"],
    sections: ["why", "verification"],
  },
  {
    path: "knowledge/engineering/constraints/macos-unix-socket-path/",
    id: "macos-unix-socket-path",
    labels: ["ID", "Imposed by", "Applies to", "Source", "When to check it again"],
    sections: ["consequence", "requirements"],
  },
  {
    path: "knowledge/product/needs/desktop-and-commodity-compute/",
    id: "desktop-and-commodity-compute",
    labels: ["ID", "Who"],
    sections: ["need", "requirements"],
  },
  {
    path: "knowledge/product/objects/secret/",
    id: "secret",
    labels: ["ID", "Defined as"],
    sections: ["relationships", "calls-to-action", "attributes", "expiry-values", "state-values", "type-values", "never-shown"],
  },
  {
    path: "knowledge/engineering/systems/command-line-tool/",
    id: "command-line-tool",
    labels: ["ID", "Part of"],
    sections: ["contains", "requirements", "faults"],
  },
]

const server = await preview({ build: { outDir: "dist" }, preview: { port: 0, host: "127.0.0.1" } })
const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  const errors = []
  page.on("pageerror", error => errors.push(error.message))
  const accessible = async () => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => axe.run())
    assert.deepEqual(violations.map(({ id, nodes }) => [id, nodes[0].html]), [])
  }
  const facts = page.locator(".sl-markdown-content > dl.record-facts:first-child")
  const looks = () => facts.locator(":is(dt, dd)").evaluateAll(nodes => [...new Set(nodes.map(node => {
    const { fontSize, fontWeight, paddingInlineStart } = getComputedStyle(node)
    return `${node.tagName} ${fontSize} ${fontWeight} ${paddingInlineStart}`
  }))].sort())

  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 844 })
    const seen = []
    for (const { path, id, labels, sections } of records) {
      await page.goto(new URL(path, server.resolvedUrls.local[0]).href)
      const at = `${path} at ${width}px`
      assert.deepEqual(await facts.locator("dt").allTextContents(), labels, at)
      assert.equal(await facts.locator("dt:first-child + dd").textContent(), id, at)
      assert.equal(await facts.locator("dt + :not(dd)").count(), 0, at)
      // The facts stand above the record's sections, and the table of contents has each section.
      const headings = page.locator(".sl-markdown-content h2")
      assert.deepEqual(await headings.evaluateAll(nodes => nodes.map(node => node.id)), sections, at)
      const contents = page.locator(width < 1152 ? "mobile-starlight-toc a" : "starlight-toc a")
      assert.deepEqual(await contents.evaluateAll(links => links.map(link => link.hash.slice(1)).filter(slug => slug !== "_top")), sections, at)
      const block = await facts.boundingBox()
      assert.ok(block.y + block.height <= (await headings.first().boundingBox()).y, at)
      // A wide table scrolls by itself, and the page doesn't.
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${at}: no sideways scroll`)
      seen.push({ looks: await looks(), title: await page.locator("h1").evaluate(title => parseFloat(getComputedStyle(title).fontSize)) })
      await accessible()
    }
    const [requirement, constraint, need, object, system] = seen
    for (const other of seen.slice(1)) assert.deepEqual(other.looks, requirement.looks, `${width}px`)
    assert.equal(constraint.title, requirement.title, `Both sentence titles have the same size at ${width}px`)
    assert.equal(need.title, object.title, `Both name titles have the same size at ${width}px`)
    assert.equal(system.title, object.title, `A system's name has that size too at ${width}px`)
    assert.ok(requirement.title < object.title, `A sentence as the title has smaller text at ${width}px`)
  }
  await page.goto(new URL(records[3].path, server.resolvedUrls.local[0]).href)
  assert.ok(await page.locator(".sl-markdown-content table").evaluateAll(tables => tables.some(table => table.scrollWidth > table.clientWidth)),
    "A table of the object is wider than a phone")
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
  await server.close()
}
