// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { join } from "node:path"
import gfm from "remark-gfm"
import mdx from "remark-mdx"
import parse from "remark-parse"
import { unified } from "unified"
import { citationError, visitCitations } from "./src/bibliography/citations.mjs"

const markdown = unified().use(parse).use(gfm)
const jsx = markdown().use(mdx)

function check(source, file, keys) {
  // Mask the YAML without shifting the positions that are reported for the body.
  const body = source.replace(/^---\r?\n[\s\S]*?\n---(?=\r?\n|$)/, header => header.replace(/[^\r\n]/g, " "))
  if (!body.includes("@")) return []
  const tree = (file.endsWith(".mdx") ? jsx : markdown).parse(body)
  const errors = []
  visitCitations(tree, body, (_, citations) => {
    for (const { items } of citations) {
      for (const item of items) if (!keys.has(item.key)) errors.push(citationError(source, file, item))
    }
  })
  return errors
}

const keys = new Set(JSON.parse(readFileSync("docs/src/bibliography.json", "utf8")).map(({ id }) => id))
const source = [
  "---",
  'title: "Ignore @frontmatter"',
  "bibliography: false",
  "---",
  "",
  "🪶 [@rfc6901, sec. 6; @unknown] and @narrative.",
  "",
  String.raw`\[@escaped] [\@at] \@mention &#64;entity. @tbhb. \`@inline\`.`,
  "",
  "```txt",
  "[@code] @code",
  "```",
  "",
  "Contact name@example.org or [@link](https://example.org/@profile).",
  "",
  "[@reference][profile]",
  "",
  "[profile]: https://example.org/",
  "",
  "> [@quoted]",
].join("\n").replaceAll("\\`", "`")
for (const file of ["fixture.md", "fixture.mdx"]) {
  const extension = file.endsWith(".mdx") ? '<a href="/">**@html**</a> {"@expression"}'
    : 'See <a href="/">**@html**</a>, <code>@literal</code>, or <other@example.org>.'
  assert.deepEqual(check(source + "\n\n" + extension, file, keys), [
    `${file}:6:23: unknown citation @unknown`,
    `${file}:6:37: unknown citation @narrative`,
    `${file}:20:4: unknown citation @quoted`,
  ])
}
assert.deepEqual(check("[@tbhb]\r\n", "handle.md", keys), ["handle.md:1:2: unknown citation @tbhb"])

const root = "docs/src/content/docs"
const errors = []
for (const name of readdirSync(root, { recursive: true }).sort()) {
  if (!/\.mdx?$/.test(name)) continue
  const file = join(root, name)
  errors.push(...check(readFileSync(file, "utf8"), file, keys))
}
if (errors.length) {
  console.error(errors.join("\n"))
  process.exitCode = 1
}
