// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The sidebar marks each architecture page that its frontmatter calls unfinished,
// and no other page, with the word that the page itself shows.

import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import { join } from "node:path"
import { parse as parseHTML } from "parse5"
import { parse } from "yaml"

const content = "docs/src/content/docs"
const words = {
  Architecture: { field: "x-afakt-architecture-status", wip: "In progress", draft: "Draft" },
  "Architecture Overview": { field: "status", draft: "Draft" },
}
let count = 0
const expected = []
for (const file of readdirSync(content, { recursive: true })) {
  if (!/\.mdx?$/.test(file)) continue
  const data = parse(readFileSync(join(content, file), "utf8").split(/^---\s*$/m)[1])
  const type = words[data.type]
  if (!type) continue
  count++
  const word = type[data[type.field]]
  if (word && !data.sidebar?.hidden) expected.push([`/${file.replace(/(^|\/)index\.mdx?$|\.mdx?$/, "")}/`, word])
}
assert.ok(count > 0, "The docs have architecture pages")

const attr = (node, name) => node.attrs?.find(attr => attr.name === name)?.value
const hasClass = (node, name) => attr(node, "class")?.split(/\s+/).includes(name)
const all = (node, found) => [...(found(node) ? [node] : []), ...(node.childNodes ?? []).flatMap(child => all(child, found))]
const text = node => node.value ?? (node.childNodes ?? []).map(text).join("")
const page = path => parseHTML(readFileSync(`docs/dist${path}index.html`, "utf8"))

const [sidebar] = all(page("/knowledge/engineering/architecture/"), node => attr(node, "id") === "starlight__sidebar")
const badges = all(sidebar, node => hasClass(node, "sl-badge"))
assert.deepEqual(badges.filter(badge => !hasClass(badge, "page-mark")).map(text), [], "The theme draws each badge as a ring")
const actual = badges.map(badge => [attr(badge.parentNode, "href"), text(badge).trim()])
assert.deepEqual(actual.sort(), expected.sort(), "Marks in the sidebar")
for (const [path, word] of expected) {
  assert.deepEqual(all(page(path), node => hasClass(node, "page-status-badge")).map(text), [word], path)
}
