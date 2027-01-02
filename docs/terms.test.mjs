// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { globSync, readdirSync, readFileSync } from "node:fs"
import { check, folder, newId, read, slug } from "./terms.mjs"
import { fold, matchingRows, rank } from "./src/records/filter.ts"

for (const entry of readdirSync(folder, { withFileTypes: true })) {
  assert.ok(entry.isFile() && (entry.name === "_sidebar.yaml" || /\.md$/.test(entry.name)), `Unexpected entry: ${entry.name}`)
}
const files = globSync(["docs/src/content/docs/**/*.{md,mdx}", "docs/src/{requirements,needs,constraints,systems}/**/*.yaml"])
const pages = files.map(file => read(file, readFileSync(file, "utf8")))
assert.deepEqual(check(pages), [])
console.log(`Checked ${pages.filter(page => page.file.startsWith(folder)).length} term pages against ${pages.length} documents and records`)

assert.match(newId(), /^[0-7][0-9a-hjkmnp-tv-z]{9}[ef][0-9a-hjkmnp-tv-z]{2}[89abrstv][0-9a-hjkmnp-tv-z]{12}$/)
assert.equal(slug("Café's Queue (merge)"), "cafes-queue-merge")
const term = (title, more = {}) => ({ file: folder + slug(title) + ".md", data: {
  type: "Term", title, description: `About ${title}.`, "x-afakt-id": newId(), "x-afakt-term-status": "approved", ...more,
}, links: [], text: "" })
const one = term("one"), two = term("two")
const alias = read(folder + "o.md", `---
type: Term Alias
title: O
description: O stands for one.
x-afakt-id: ${newId()}
x-afakt-term-alias-status: approved
x-afakt-alias-kind: initialism
x-afakt-relations:
  alias-of: [one.md]
---
O stands for [one][ref].

[ref]: one.md
`)
const related = (page, key, value) => ({ ...page, data: { ...page.data, "x-afakt-relations": { [key]: [value] } } })
const distinct = { ...related(two, "distinct-from", "one.md"), links: ["one.md"] }
const retired = { ...one, data: { ...one.data, "x-afakt-term-status": "retired" } }
for (const [given, want] of [
  [[one, two, alias], null],
  [[one, distinct], null],
  [[term("index")], /nonreserved slug/],
  [[term("drafts")], /nonreserved slug/],
  [[{ ...one, file: folder + "more/one.md" }], /matching filename/],
  [[{ ...one, file: "docs/src/content/docs/one.md" }], /only Term/],
  [[{ ...one, data: { ...one.data, "x-afakt-id": "" } }], /set x-afakt-id/],
  [[one, term("two", { "x-afakt-id": one.data["x-afakt-id"] })], /duplicates/],
  [[one, { ...alias, data: { ...alias.data, "x-afakt-id": one.data["x-afakt-id"] } }], /duplicates/],
  [[one, { file: "docs/src/needs/a.yaml", data: { type: "Need", "x-afakt-id": one.data["x-afakt-id"] } }], /duplicates/],
  [[one, term("two", { "x-afakt-synonyms": [{ label: "ONE" }] })], /already a name/],
  [[one, related(two, "distinct-from", "one.md")], /link one.md/],
  [[one, related(two, "distinct-from", "gone.md")], /missing/],
  [[related(one, "distinct-from", "one.md")], /itself/],
  [[{ ...related(one, "distinct-from", "two.md"), links: ["two.md"] }, distinct], /repeats the relation/],
  [[{ ...one, text: one.data.description }], /repeats the definition/],
  [[alias], /missing/],
  [[one, alias, { ...related(alias, "alias-of", "o.md"), file: folder + "p.md", data: {
    ...related(alias, "alias-of", "o.md").data, title: "P", "x-afakt-id": newId(),
  } }], /which is Term Alias/],
  [[one, alias, related(two, "distinct-from", "o.md")], /Term Alias/],
  [[one, { ...alias, links: [] }], /link only/],
  [[one, { ...alias, links: ["one.md", "two.md"] }], /link only/],
  [[one, { ...alias, text: "Other text." }], /same sentence/],
  [[retired, alias], /retirement must match/],
  [[retired, related(two, "superseded-by", "one.md")], /retired too/],
  [[related(one, "derived-from", "two.md"), two], /Name a RFC/],
]) {
  const failures = check(given)
  if (want) assert.ok(failures.some(failure => want.test(failure)), failures.join("\n"))
  else assert.deepEqual(failures, [])
}
const row = { names: ["Agent Client Protocol", "ACP"], text: "A protocol for coding agents." }
for (const [query, want] of [
  ["", 0], ["acp", 0], ["agent-client protocol", 0],
  ["agent", 1], ["protocol client", 2], ["protocol coding", 3],
  ["gateway", -1],
]) assert.equal(rank(row, query), want)
// A row that only leads to another one, such as “See …”, has its place in the list. No search and no filter finds it.
const listed = [
  { names: ["ACP"], text: "ACP See Agent Client Protocol", values: {}, pointer: true },
  { names: ["Agent Client Protocol", "ACP"], text: `${row.text} Also: ACP`, values: { area: ["sessions"] } },
]
for (const [q, chosen, want] of [
  ["", {}, listed], [" ", { area: [] }, listed],
  ["acp", {}, [listed[1]]], ["-", {}, [listed[1]]], ["see agent client protocol", {}, []], ["", { area: ["sessions"] }, [listed[1]]],
]) assert.deepEqual(matchingRows(listed, { q, chosen }), want, JSON.stringify([q, chosen]))
assert.equal(fold("  Café-Bar "), "cafe bar")
assert.equal(fold("Didn’t ‘start’ “now”"), `didn't 'start' "now"`)
