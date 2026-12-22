// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each fault page repeats its frontmatter in a table, and the index lists every
// fault. docs/cue/fault.cue checks the frontmatter and the sections of each page.

import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import { parse } from "yaml"

const root = "docs/src/content/docs/knowledge/engineering/faults"
const word = value => (value[0].toUpperCase() + value.slice(1)).replaceAll("-", " ")

/** The cells of a fault's own table. The index has the first three and the last. */
function cells(data) {
  const get = name => data[`x-afakt-fault-${name}`]
  const shows = [...new Set(data["x-afakt-tests"].map(({ shows }) => word(shows)))].sort().join(", ")
  return [word(get("area")), word(get("disposition")), word(get("priority")), get("severity"), get("occurrence"), get("detection"), word(get("evidence")), shows || "No"]
}

function check(files) {
  const { "index.md": index, ...pages } = files
  const failures = []
  const ids = new Map()
  for (const [name, text] of Object.entries(pages)) {
    const data = parse(/^---\n([\s\S]*?)\n---/.exec(text)[1])
    const all = cells(data)
    const row = all.join(" | ")
    const short = [...all.slice(0, 3), all.at(-1)].join(" | ")
    if (!text.includes(`\n| ${row} |\n`)) failures.push(`${name}: the table needs the row | ${row} |`)
    const listed = index.split("\n").filter(line => line.includes(`](${name})`) && line.startsWith("|"))
    if (listed.length !== 1 || listed[0] !== `| [${data.title}](${name}) | ${short} |`) {
      failures.push(`index.md: needs one row | [${data.title}](${name}) | ${short} |`)
    }
    if (ids.has(data["x-afakt-id"])) failures.push(`${name}: ${ids.get(data["x-afakt-id"])} has the same x-afakt-id`)
    ids.set(data["x-afakt-id"], name)
    for (const target of data["x-afakt-relations"]?.["can-cause"] ?? []) {
      if (!pages[target] || target === name) failures.push(`${name}: can-cause names ${target}, which isn't another fault`)
    }
  }
  return failures
}

const files = Object.fromEntries(readdirSync(root).filter(name => name.endsWith(".md")).map(name => [name, readFileSync(`${root}/${name}`, "utf8")]))
assert.deepEqual(check(files), [])

const page = (id, more = "") => `---
title: Example
x-afakt-id: ${id}
x-afakt-fault-area: server
x-afakt-fault-disposition: fail
x-afakt-fault-priority: low
x-afakt-fault-severity: 2
x-afakt-fault-occurrence: 3
x-afakt-fault-detection: 1
x-afakt-fault-evidence: read-in-code
x-afakt-tests: [{test: a, shows: stand-in}]
${more}---
| Server | Fail | Low | 2 | 3 | 1 | Read in code | Stand in |
`
const row = name => `| [Example](${name}) | Server | Fail | Low | Stand in |\n`
const good = { "a.md": page("1", "x-afakt-relations: {can-cause: [b.md]}\n"), "b.md": page("2"), "index.md": row("a.md") + row("b.md") }
assert.deepEqual(check(good), [])
for (const [change, want] of [
  [{ "b.md": page("2").replace("| Low |", "| High |") }, /b\.md: the table needs the row/],
  [{ "index.md": row("a.md") }, /index\.md: needs one row.*b\.md/],
  [{ "index.md": row("a.md") + row("b.md").replace("Fail", "Stop") }, /index\.md: needs one row.*b\.md/],
  [{ "b.md": page("1") }, /b\.md: a\.md has the same x-afakt-id/],
  [{ "a.md": page("1", "x-afakt-relations: {can-cause: [c.md]}\n") }, /can-cause names c\.md/],
]) assert.match(check({ ...good, ...change }).join("\n"), want)
