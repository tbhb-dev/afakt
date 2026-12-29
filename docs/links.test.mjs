// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync, readdirSync, readFileSync } from "node:fs"
import { parse } from "parse5"

const root = "docs/dist"
const pages = new Map()
const links = []

// Links inside an example frame belong to the rendered component, which
// links to app routes and record anchors that the docs site doesn't have.
const example = (node) => node.attrs?.some(({ name, value }) => name === "class" && value.split(/\s+/).includes("afakt-example"))

function visit(node, page, ids, inExample = false) {
  inExample ||= example(node)
  for (const { name, value } of node.attrs ?? []) {
    if (name === "id") ids.add(value)
    if (inExample) continue
    if ((node.tagName === "a" && name === "href") || (node.tagName === "img" && name === "src")) {
      links.push([page, new URL(value, new URL(page, "https://docs.invalid"))])
    }
  }
  for (const child of node.childNodes ?? []) visit(child, page, ids, inExample)
}

for (const file of readdirSync(root, { recursive: true })) {
  if (!file.endsWith(".html")) continue
  // A page path keeps no source extension, from .md or .mdx alike.
  if (/\.mdx?\//.test(file)) throw new Error(file + ": page path keeps its source extension")
  const page = "/" + file
  const ids = new Set()
  visit(parse(readFileSync(root + page, "utf8")), page, ids)
  pages.set(page, ids)
}

// Every page has the whole sidebar, so this asks for each file once and not once for each link.
const found = new Map()
const exists = file => found.get(file) ?? found.set(file, existsSync(file)).get(file)

for (const [page, url] of links) {
  if (url.origin !== "https://docs.invalid") continue
  const target = decodeURIComponent(url.pathname).replace(/\/$/, "/index.html")
  const fragment = decodeURIComponent(url.hash.slice(1))
  if (!exists(root + target) || (fragment && !pages.get(target)?.has(fragment))) {
    console.error(`${page}: broken link to ${url.pathname}${url.hash}`)
    process.exitCode = 1
  }
}
