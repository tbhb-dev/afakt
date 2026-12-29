// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { syncBuiltinESMExports } from "node:module"
import path, { basename, resolve } from "node:path"
import { pathToFileURL } from "node:url"
import { copyLink, relativePath, resolveLink } from "@afakt/starlight-links"
import { parse } from "yaml"
import { filterStatus, listNote } from "./src/records/count.ts"
import { matches, matchingRows, read, wordPattern, write } from "./src/records/filter.ts"
import { inline, inlineMarkdown } from "./src/records/inline.ts"
import { target } from "./src/records/target.ts"
import { text } from "./src/records/text.ts"
import { how } from "./src/records/verification.ts"

const examples = parse(readFileSync("docs/src/records/sentences.yaml", "utf8"))
assert.ok(examples.length)
for (const { parts, sentence } of examples) assert.equal(text("Requirement", { "x-afakt-ears": parts }), sentence)

for (const [check, sentence] of [
  [{ method: "test", level: "part", platforms: ["macOS", "Linux"] }, "Test of this part alone, on macOS and Linux"],
  [{ method: "demonstration", level: "whole" }, "Demonstration of afakt as a whole"],
  [{ method: "model-checking" }, "Model checking of the design"],
  [{ method: "review-of-design" }, "Review of the design"],
  [{ method: "proof" }, "Proof about the design"],
] as const) assert.equal(how(check as Parameters<typeof how>[0]), sentence)

const row = { text: "When a café closes, the delete command shall re-create it.", values: { from: ["Need", "Threat"], status: ["draft"], empty: [] } }
for (const [q, chosen, want] of [
  ["", {}, true],
  ["", { from: [], status: [] }, true],
  ["  DELETE cafe ", {}, true],
  ["re create", {}, true],
  ["delete workload", {}, false],
  ["", { from: ["Threat"] }, true],
  ["", { from: ["Constraint", "Need"] }, true],
  ["", { from: ["Constraint"] }, false],
  ["", { status: ["approved"] }, false],
  ["", { empty: ["critical"] }, false],
  ["", { missing: ["critical"] }, false],
  ["delete", { from: ["Need"], status: ["approved"] }, false],
] as [string, Record<string, string[]>, boolean][]) assert.equal(matches(row, { q, chosen }), want, JSON.stringify([q, chosen]))

// A match in a name comes before one elsewhere. Rows that match alike keep their order.
const named = (name: string, text = "") => ({ names: [name], text: `${name} ${text}`, values: {} })
const listed = [named("A full disk", "the store"), named("The server stops", "disk"), named("Disk full"), named("The store is gone", "disk")]
const order = (q: string) => matchingRows(listed, { q, chosen: {} }).map(({ names }) => names[0])
assert.deepEqual(order("disk"), ["Disk full", "A full disk", "The server stops", "The store is gone"])
assert.deepEqual(order(""), listed.map(({ names }) => names[0]))
assert.deepEqual("Don’t stop (the) DISK".match(wordPattern("don't disk (the)")), ["Don’t", "(the)", "DISK"])
assert.equal("anything".match(wordPattern("-")), null)

// The page names its groups, and the address keeps only those.
const filter = { q: "a b", chosen: { "leads-to": ["cannot-start", "work-lost"], system: ["server"], tested: [] } }
assert.equal(write(filter.chosen), "?leads-to=cannot-start&leads-to=work-lost&system=server")
assert.deepEqual(read(`${write(filter.chosen)}&q=a+b&other=x`, ["leads-to", "system", "tested"]), filter)
assert.equal(write({ system: [] }), "")

for (const [counts, want] of [
  [[18, 2], "18 rules in 2 topics"],
  [[1, 1], "1 rule in 1 topic"],
  [[0, 0], "0 rules in 0 topics"],
] as const) assert.equal(listNote(...counts), want)
for (const [counts, want] of [
  [[18, 18], "18 rules in this list"],
  [[15, 18], "15 of the 18 rules in this list"],
  [[1, 18], "1 of the 18 rules in this list"],
  [[0, 18], "None of the 18 rules in this list match"],
  [[1, 1], "1 rule in this list"],
  [[0, 1], "The only rule in this list doesn't match"],
  [[0, 0], "0 rules in this list"],
] as const) assert.equal(filterStatus(...counts), want)

// The real docs folder, because the address of a system's page comes from its file.
const content = resolve("docs/src/content/docs")
const link = (url: string) => resolveLink(url, pathToFileURL(`${content}/a/b.md`), content, "/", parse)
assert.equal(link("../../../requirements/own-machine.yaml"), "/knowledge/engineering/requirements/own-machine/")
assert.equal(link("../../../requirements/supervisor/own-machine.yaml"), "/knowledge/engineering/requirements/supervisor/own-machine/")
assert.equal(link("../../../needs/easy-to-run.yaml"), "/knowledge/product/needs/#easy-to-run")
assert.equal(link("../../../constraints/macos-unix-socket-path.yaml"), "/knowledge/engineering/constraints/#macos-unix-socket-path")
assert.equal(link("../../../systems/afakt.yaml"), "/knowledge/engineering/systems/")
assert.equal(link("../../../systems/run-command.yaml"), "/knowledge/engineering/systems/command-line-tool/workload-commands/run-command/")
assert.match(link("../../../records/sentences.yaml")!, /^https:\/\/github\.com\//)
// A part of an object is on the object's page, so its address comes from its file, not from its name.
assert.equal(link("../../../objects/llm-profile.yaml"), "/knowledge/product/objects/llm-profile/")
assert.equal(link("../../../attributes/llm-profile-name.yaml"), "/knowledge/product/objects/llm-profile/#attributes-llm-profile-name")

// Windows separates folders with a backslash, and an address needs slashes.
assert.equal(relativePath("C:\\docs", "C:\\docs\\a\\b.md", path.win32), "a/b.md")
assert.equal(relativePath("C:\\docs", "C:\\rules\\go.yaml", path.win32), "../rules/go.yaml")
const { relative, sep } = path
try {
  Object.assign(path, { relative: path.win32.relative, sep: path.win32.sep })
  syncBuiltinESMExports()
  assert.equal(link("../../../rules/engineering/go/layout.yaml"), "/knowledge/engineering/rules/go/layout/")
  // The site builds in a folder of the repository. The test runs at the top, so the address has that folder's name, too.
  assert.equal(link("../../../records/sentences.yaml"),
    `https://github.com/tbhb-dev/afakt/blob/main/${basename(process.cwd())}/docs/src/records/sentences.yaml`)
} finally {
  Object.assign(path, { relative, sep })
  syncBuiltinESMExports()
}

for (const [href, want] of [
  ["/", "/index.md"],
  ["/?q=a#b", "/index.md?q=a#b"],
  ["/a/b/", "/a/b/index.md"],
  ["/a/b/?q=c/#d/", "/a/b/index.md?q=c/#d/"],
]) assert.equal(copyLink(href!), want)
for (const href of ["/_astro/a.svg", "/a/index.md#b", "#a", "//example.org/a/", "https://example.org/a/", "mailto:a@example.org"]) assert.equal(copyLink(href), href)

// Every kind of link that a requirement can come from.
const file = "src/requirements/supervisor/own-machine.yaml"
const docs = "../../content/docs/knowledge"
for (const [from, want] of [
  ["../../needs/easy-to-run.yaml", { collection: "needs", id: "easy-to-run" }],
  ["../../constraints/macos-unix-socket-path.yaml", { collection: "constraints", id: "macos-unix-socket-path" }],
  ["shutdown-writes.yaml", { collection: "requirements", id: "supervisor/shutdown-writes" }],
  [`${docs}/rfcs/0001-workload-storage/index.md`, { collection: "docs", id: "knowledge/rfcs/0001-workload-storage" }],
  [`${docs}/threats/example.md`, { collection: "docs", id: "knowledge/threats/example" }],
  ["https://www.rfc-editor.org/rfc/rfc8446/", { url: "https://www.rfc-editor.org/rfc/rfc8446/", name: "www.rfc-editor.org/rfc/rfc8446" }],
  ["../../../BUILD.bazel", undefined],
] as const) assert.deepEqual(target(file, from), want, from)

assert.equal(link("../../../rules/engineering/shell.yaml#shell-005"), "/knowledge/engineering/rules/shell/#shell-005")
assert.equal(link("../../../rules/engineering/go/layout.yaml?from=rules#go-layout-003"), "/knowledge/engineering/rules/go/layout/?from=rules#go-layout-003")
const shell = "/knowledge/engineering/rules/shell/"
const parts = inline("Follow [the `shell` rule](#shell-005).", "src/rules/engineering/shell.yaml", shell)
assert.deepEqual(parts[1], {
  kind: "link", href: shell + "#shell-005", label: [{ kind: "text", value: "the " }, { kind: "code", value: "shell" }, { kind: "text", value: " rule" }],
})
assert.equal(inlineMarkdown(parts), "Follow [the `shell` rule](/knowledge/engineering/rules/shell/index.md#shell-005).")
const [, asked] = inline("See [one](?level=must#shell-005).", "src/rules/engineering/shell.yaml", shell)
assert.equal(asked.kind === "link" && asked.href, shell + "?level=must#shell-005")
for (const markup of ["**bold**", "*italic*", "![image](https://example.org)", "Some <i>HTML</i>"]) {
  assert.throws(() => inline(markup, "shell.yaml", shell), /shell\.yaml: unsupported inline markup/)
}
