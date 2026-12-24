// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each fault page repeats its frontmatter in a table, and the index lists every
// fault. docs/cue/fault.cue checks the frontmatter and the sections of each page.

import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import { dirname, resolve } from "node:path"
import { parse } from "yaml"

const root = "docs/src/content/docs/knowledge/engineering/faults"
const systemRoot = "docs/src/systems"
const systems = new Map()
for (const name of readdirSync(systemRoot).filter(name => name.endsWith(".yaml"))) {
  const file = resolve(systemRoot, name)
  const data = parse(readFileSync(file, "utf8"))
  if (data.type === "System") systems.set(file, data.title === "afakt" ? data.title : data.title[0].toUpperCase() + data.title.slice(1))
}
const word = value => (value[0].toUpperCase() + value.slice(1)).replaceAll("-", " ")

/** The cells of a fault's own table. The index has the system, response, criticality, and tests. */
function cells(data, system) {
  const get = name => data[`x-afakt-fault-${name}`]
  const shows = [...new Set(data["x-afakt-tests"].map(({ shows }) => word(shows)))].sort().join(", ")
  const critical = get("severity") === 4 || get("criticality") >= 6
  return [system, word(get("response")), get("severity"), get("probability"), `${get("criticality")}${critical ? ", critical" : ""}`, word(get("evidence")), shows || "No"]
}

function check(files) {
  const { "index.md": index, ...pages } = files
  const failures = []
  const ids = new Map()
  for (const [name, text] of Object.entries(pages)) {
    const data = parse(/^---\n([\s\S]*?)\n---/.exec(text)[1])
    const [link] = data["x-afakt-relations"]?.["handled-by"] ?? []
    const system = link && systems.get(resolve(dirname(resolve(root, name)), link))
    if (!system) {
      failures.push(link ? `${name}: handled-by names ${link}, which isn't a system` : `${name}: needs handled-by, with the system that handles the fault`)
      continue
    }
    const all = cells(data, system)
    const row = [`[${system}](${link})`, ...all.slice(1)].join(" | ")
    const short = [all[0], all[1], all[4], all[6]].join(" | ")
    if (!text.includes(`\n| ${row} |\n`)) failures.push(`${name}: the table needs the row | ${row} |`)
    const listed = index.split("\n").filter(line => line.includes(`](${name})`) && line.startsWith("|"))
    if (listed.length !== 1 || listed[0] !== `| [${data.title}](${name}) | ${short} |`) {
      failures.push(`index.md: needs one row | [${data.title}](${name}) | ${short} |`)
    }
    for (const [said, field, score] of text.matchAll(/\b(severity|probability) is (\d+)/gi)) {
      const want = data[`x-afakt-fault-${field.toLowerCase()}`]
      if (Number(score) !== want) failures.push(`${name}: the text says "${said}", but the score is ${want}`)
    }
    if (ids.has(data["x-afakt-id"])) failures.push(`${name}: ${ids.get(data["x-afakt-id"])} has the same x-afakt-id`)
    ids.set(data["x-afakt-id"], name)
    for (const target of data["x-afakt-relations"]?.["can-cause"] ?? []) {
      if (!pages[target] || target === name) failures.push(`${name}: can-cause names ${target}, which isn't another fault`)
    }
  }
  for (const [, target] of index.matchAll(/^\| \[[^\]]*\]\(([^)]+)\)/gm)) {
    if (!pages[target]) failures.push(`index.md: lists ${target}, which doesn't exist`)
  }
  return failures
}

const files = Object.fromEntries(readdirSync(root).filter(name => name.endsWith(".md")).map(name => [name, readFileSync(`${root}/${name}`, "utf8")]))
assert.deepEqual(check(files), [])

const server = "../../../../../systems/server.yaml"
const page = (id, more = "") => `---
title: Example
x-afakt-id: ${id}
x-afakt-relations: {handled-by: [${server}]${more}}
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests: [{test: a, shows: stand-in}]
---
| [Server](${server}) | Fail | 2 | 2 | 4 | Read in code | Stand in |
`
const row = name => `| [Example](${name}) | Server | Fail | 4 | Stand in |\n`
const good = { "a.md": page("1", ", can-cause: [b.md]"), "b.md": page("2"), "index.md": row("a.md") + row("b.md") }
assert.deepEqual(check(good), [])
for (const [severity, probability, cell] of [[3, 2, "6, critical"], [4, 1, "4, critical"], [2, 4, "8, critical"], [1, 4, "4"], [3, 1, "3"]]) {
  assert.equal(cells({ "x-afakt-fault-response": "fail", "x-afakt-fault-evidence": "assumed", "x-afakt-tests": [],
    "x-afakt-fault-severity": severity, "x-afakt-fault-probability": probability, "x-afakt-fault-criticality": severity * probability }, "Server")[4], cell)
}
for (const [change, want] of [
  [{ "b.md": page("2").replace("| 4 |", "| 4, critical |") }, /b\.md: the table needs the row/],
  [{ "b.md": page("2").replace("server.yaml", "missing.yaml") }, /b\.md: handled-by names .*missing\.yaml, which isn't a system/],
  [{ "b.md": page("2").replace(server, "../systems/server.yaml") }, /b\.md: handled-by names \.\.\/systems\/server\.yaml, which isn't a system/],
  [{ "b.md": page("2").replace(`[Server](${server})`, "[Worker](../../../../../systems/worker.yaml)") }, /b\.md: the table needs the row \| \[Server\]/],
  [{ "index.md": row("a.md") }, /index\.md: needs one row.*b\.md/],
  [{ "index.md": row("a.md") + row("b.md").replace("Fail", "Stop") }, /index\.md: needs one row.*b\.md/],
  [{ "index.md": good["index.md"] + row("c.md") }, /index\.md: lists c\.md/],
  [{ "b.md": page("2") + "It stops, so severity is 3.\n" }, /b\.md: the text says "severity is 3", but the score is 2/],
  [{ "b.md": page("2") + "Probability is 1, a guess.\n" }, /b\.md: the text says "Probability is 1", but the score is 2/],
  [{ "b.md": page("1") }, /b\.md: a\.md has the same x-afakt-id/],
  [{ "a.md": page("1", ", can-cause: [c.md]") }, /can-cause names c\.md/],
]) assert.match(check({ ...good, ...change }).join("\n"), want)
