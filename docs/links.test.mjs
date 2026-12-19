// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { existsSync, readdirSync, readFileSync } from "node:fs"
import { parse } from "parse5"

const root = "docs/dist"
const pages = new Map()
const links = []

function visit(node, page, ids) {
  for (const { name, value } of node.attrs ?? []) {
    if (name === "id") ids.add(value)
    if ((node.tagName === "a" && name === "href") || (node.tagName === "img" && name === "src")) {
      links.push([page, new URL(value, new URL(page, "https://docs.invalid"))])
    }
  }
  for (const child of node.childNodes ?? []) visit(child, page, ids)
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

for (const [page, url] of links) {
  if (url.origin !== "https://docs.invalid") continue
  const target = decodeURIComponent(url.pathname).replace(/\/$/, "/index.html")
  const fragment = decodeURIComponent(url.hash.slice(1))
  if (!existsSync(root + target) || (fragment && !pages.get(target)?.has(fragment))) {
    console.error(`${page}: broken link to ${url.pathname}${url.hash}`)
    process.exitCode = 1
  }
}
