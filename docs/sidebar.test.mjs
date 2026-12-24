// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Every section of the site has an index page labeled "Overview" in the
// sidebar. A section is a directory under src/content/docs that holds pages
// of its own; a directory that only groups other sections is exempt.
// Design components collapse into one sidebar link for all their tabs.
// Manual pages can start with a program or subcommand page.

import { existsSync, readdirSync, readFileSync } from "node:fs"
import { basename, join } from "node:path"
import { parse } from "yaml"
import { SECTIONS, TABS } from "./src/design-tabs.ts"

const root = "docs/src/content/docs"
const page = /\.mdx?$/
const failures = []
const design = SECTIONS.map(section => join(root, section))
const tabPages = new Set(TABS.map(([slug]) => `${slug || "index"}.mdx`))

function isComponent(dir, pages) {
  return design.some(section => dir.startsWith(section)) &&
    pages.some(e => e.name === "index.mdx") &&
    pages.every(e => tabPages.has(e.name))
}

function check(dir) {
  const entries = readdirSync(dir, { withFileTypes: true })
  const pages = entries.filter(e => e.isFile() && page.test(e.name))
  const manual = pages.some(e => e.name === `${basename(dir)}.1.md` ||
    (e.name.startsWith(`${basename(dir)}-`) && e.name.endsWith(".1.md")))
  const config = join(dir, "_sidebar.yaml")
  const custom = existsSync(config) && parse(readFileSync(config, "utf8"))?.link === true &&
    existsSync(join(dir.replace("/content/docs", "/pages"), "index.astro"))
  if (custom) return
  if (dir !== root && pages.length > 0 && !manual && !isComponent(dir, pages)) {
    const index = pages.find(e => /^index\.mdx?$/.test(e.name))
    if (!index) {
      // The two CLI rules form a group without a separate overview page.
      if (dir !== join(root, "knowledge/design/rules")) {
        failures.push(`${dir}: section has no index page`)
      }
    } else {
      const text = readFileSync(join(dir, index.name), "utf8")
      const head = /^---\n([\s\S]*?)\n---/.exec(text)
      const label = head ? parse(head[1])?.sidebar?.label : undefined
      if (label !== "Overview") {
        failures.push(`${join(dir, index.name)}: sidebar.label is ${JSON.stringify(label)}, want "Overview"`)
      }
    }
  }
  for (const e of entries) if (e.isDirectory()) check(join(dir, e.name))
}

check(root)
if (failures.length > 0) {
  console.error(failures.join("\n"))
  process.exit(1)
}
