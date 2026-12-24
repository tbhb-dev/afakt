// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { canonical, compare, destination, relink, target } from "./convert-rules.mjs"

const folder = "docs/src/content/docs/knowledge/engineering/rules"
const page = (...rows) => `---
type: Standard
---

# Example

## Rules

| ID | Level | Rule | Reason | \`enforced_by\` |
| --- | --- | --- | --- | --- |
${rows.join("\n")}

**Retired IDs (never reused):** example-009.
`
const rules = (extra = "") => `type: Rules
x-afakt-rules:
  example-001:
    level: must
    rule: Follow [the \`go\` rules](go.yaml) in \`main\`.
    reason: It helps.
    verification:
      - {method: test, program: "//:format_test", shows: The files stay the same.}
      - {method: inspection, shows: The code follows them.}
  example-002:
    level: should
    rule: Name each file.
    reason: Names help.
    verification:
      - {method: inspection, shows: "Each file has a name, as in [the list](../../content/docs/knowledge/engineering/guides/example.md#the-list)."}
${extra}x-afakt-retired-rules: [example-009]
`
const before = new Map([[`${folder}/example.md`, page(
  "| `example-001` | `must` | Follow [the `go` rules](go/index.md) in `main`. | It helps. | `format_test` (the root one) and pull request review |",
  "| `example-002` | `should` | Name each file. | Names help. | [The list](#the-list) |")]])
const after = text => new Map([["docs/src/rules/engineering/example.yaml", text]])
const differences = text => compare(before, after(text)).found.map(([id, field, old]) => [id, field, old])

assert.deepEqual(compare(before, before).found, [])
const { found, topics, rules: count } = compare(before, after(rules()))
assert.deepEqual([found, topics, count], [[], 1, 3])

// What the comparison has to catch.
assert.deepEqual(compare(before, new Map()).found, [["docs/src/rules/engineering/example.yaml", "missing topic", "", ""]])
assert.deepEqual(compare(new Map(), after(rules())).found[0][1], "unexpected topic")
const third = "  example-003: {level: must, rule: Do more., reason: It helps., verification: [{method: inspection, shows: More is done.}]}\n"
for (const [from, to, want] of [
  [/ {2}example-002:[\s\S]*?(?=x-afakt)/, "", ["example-002", "missing", "Name each file."]],
  [/$/, "", ["example-003", "added", ""]],
  ["Name each file", "Name every file", ["example-002", "rule", "Name each file."]],
  ["Names help", "Names matter", ["example-002", "reason", "Names help."]],
  ["level: should", "level: must", ["example-002", "level", "should"]],
  ["//:format_test", "//:other_test", ["example-001", "check", "format_test"]],
  ["method: inspection, shows: The", 'method: test, program: "//:a_test", shows: The', ["example-001", "check", "review"]],
  ["#the-list", "#another", ["example-002", "check", "docs/src/content/docs/knowledge/engineering/guides/example.md#the-list"]],
  ["go.yaml", "python.yaml", ["example-001", "rule", "Follow [the `go` rules](docs/src/rules/engineering/go.yaml) in `main`."]],
  ["[the `go` rules]", "[the go rules]", ["example-001", "rule", "Follow [the `go` rules](docs/src/rules/engineering/go.yaml) in `main`."]],
  ["[example-009]", "[example-010]", ["example-009", "missing", ""]],
]) {
  const source = rules(want[0] === "example-003" ? third : "")
  assert.deepEqual(differences(source.replace(from, to))[0], want)
}
assert.throws(() => compare(new Map([[`${folder}/example.md`, page().replace("Level", "Weight")]]), new Map()), /expected one table of rules, not 0/)

// Links compare by where they lead after the conversion.
assert.equal(destination(`${folder}/go/index.md`), "docs/src/rules/engineering/go.yaml")
assert.equal(destination(`${folder}/index.md`), undefined)
const shell = "Follow the [`shell` rules]"
assert.equal(canonical(`${shell}(../../../../../rules/engineering/shell.yaml).`, `${folder}/language-choice.md`),
  canonical(`${shell}(shell.yaml).`, "docs/src/rules/engineering/language-choice.yaml"))
const guide = "docs/src/content/docs/knowledge/engineering/guides/configuration.md#linux-directories"
assert.equal(target("#linux-directories", `${folder}/configuration.md`), guide)
assert.equal(target(`../../../../${guide}`, "docs/src/rules/engineering/configuration.yaml"), guide)

// A moved page takes its links along, and an example in code stays as it is.
const gone = new Set([`${folder}/shell.md`])
const move = text => relink(text, `${folder}/shell.md`, "docs/src/rules/engineering/shell.yaml", gone)
assert.equal(move("[Time](time.md#rules), `[a](time.md)`"), "[Time](../../content/docs/knowledge/engineering/rules/time.md#rules), `[a](time.md)`")
assert.equal(relink("[Shell](shell.md) [Time](time.md)", `${folder}/web.md`, `${folder}/web.md`, gone),
  "[Shell](../../../../../rules/engineering/shell.yaml) [Time](time.md)")
