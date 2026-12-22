// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import { readdirSync, readFileSync } from "node:fs"
import { join } from "node:path"
import { toString } from "mdast-util-to-string"
import gfm from "remark-gfm"
import mdx from "remark-mdx"
import markdown from "remark-parse"
import { unified } from "unified"
import { parse } from "yaml"

const markdownParser = unified().use(markdown).use(gfm)
const mdxParser = markdownParser().use(mdx)

function exportPage(file: string, source: string) {
  const header = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/.exec(source)
  if (!header) throw new Error(`${file}: missing frontmatter`)
  const parser = file.endsWith(".mdx") ? mdxParser : markdownParser
  const tree = parser.parse({ path: file, value: source.slice(header[0].length) })
  const preamble: string[] = []
  const headings: { level: number; title: string; blocks: string[] }[] = []
  let blocks = preamble
  for (const node of tree.children) {
    if (node.type === "heading") {
      blocks = []
      headings.push({ level: node.depth, title: toString(node), blocks })
    } else {
      blocks.push(node.type)
    }
  }
  return JSON.stringify({ frontmatter: parse(header[1]!), outline: { preamble, headings } })
}

const cue = join(process.env.RUNFILES_DIR!, process.env.CUE_BIN!)
const schemas = ["shared", "definitions", "page", "standard", "index", "security", "term"].map(name => `docs/cue/${name}.cue`)

function vet(file: string, source: string) {
  const result = spawnSync(cue, ["vet", "-c", ...schemas, "json:", "-"], {
    input: exportPage(file, source),
    encoding: "utf8",
  })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(`${file}: ${result.stderr}`)
}

const root = "docs/src/content/docs"
const pages = readdirSync(root, { recursive: true }).filter(name => /\.mdx?$/.test(name))
assert.ok(pages.length, `No pages under ${root}`)
for (const name of pages) {
  const file = join(root, name)
  vet(file, readFileSync(file, "utf8"))
}

console.log(`Validated ${pages.length} docs pages with CUE`)

// Run fixtures through the same parser and CUE dispatch as the site.
const standard = `---
type: Standard
title: Example
description: A sample standard.
id: example
practice: software-development
owner: tools
updated: "2026-12-17"
status: active
---
# Example

## Purpose

## Scope

## Rules

| ID | Rule |
| --- | --- |
| example-001 | Use a table. |

## How it's checked

### Example

\`\`\`md
## Ignored inside code
\`\`\`

## Exceptions

## Related
`
vet("standard.md", standard)
assert.throws(
  () => vet("missing.md", standard.replace("## Scope", "")),
  /missing\.md: outline\.sections/,
)
assert.throws(
  () => vet("order.md", standard.replace("## Purpose\n\n## Scope", "## Scope\n\n## Purpose")),
  /order\.md: outline\.sections\.0.*Purpose/,
)
assert.throws(
  () => vet("blocks.md", standard.replace("| --- | --- |", "")),
  /blocks\.md: outline\.rulesBlocks/,
)
assert.throws(
  () => vet("status.md", standard.replace("active", "stable")),
  /status\.md: frontmatter.status/,
)

const index = `---
type: Index
title: Example
description: Pages in this section.
sidebar:
  label: Overview
status: draft
---
## Pages

`
vet("index.mdx", index + "- [Example](example.md)")
assert.throws(() => vet("empty.mdx", index), /empty\.mdx: outline\.hasListOrTable/)
assert.throws(
  () => vet("label.mdx", index.replace("Overview", "Other") + "- Example"),
  /label\.mdx: frontmatter.sidebar.label/,
)

const threat = `---
type: Threat
title: "Example (R1)"
description: A sample threat.
tags: [security]
status: draft
updated: "2026-12-22"
sidebar:
  order: 1
x-afakt-id: 01maf7ecn2erj8sr8ez3xdmwka
x-afakt-label: R1
x-afakt-threat-severity: critical
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: high
x-afakt-layers: [L4]
x-afakt-asi: [T11]
x-afakt-relations:
  actors: [../actors/example.md]
---
# Example (R1)

A summary.

## Attack

## Controls

## Residual
`
vet("threat.md", threat)
for (const [from, to, message] of [
  ["x-afakt-threat-risk: high", "x-afakt-threat-risk: low", /x-afakt-threat-risk/],
  ["x-afakt-threat-risk: high\n", "", /x-afakt-threat-risk.*required/],
  ["x-afakt-threat-risk", "x-afakt-threat-risk-level", /risk-level.*not allowed/],
  ["order: 1", "order: 2", /sidebar\.order/],
  ['(R1)"', '(R2)"', /frontmatter\.title/],
  ["# Example", "# Other", /headings\.0\.title/],
  ["## Controls\n", "", /outline\.sections/],
  ["../actors/example.md", "../assets/example.md", /relations"\.actors/],
] as const) {
  assert.ok(threat.includes(from))
  assert.throws(() => vet("bad-threat.md", threat.replace(from, to)), message)
}

const control = `---
type: Security Control
title: "Example (C1)"
description: A sample control.
tags: [security]
status: draft
updated: "2026-12-22"
sidebar:
  order: 1
x-afakt-id: 01maf7ecn2erj8sr8ez3xdmwkb
x-afakt-label: C1
x-afakt-tested: automated
x-afakt-code:
  - file: internal/example.go
    names: [limit]
x-afakt-requirements:
  - id: closes
    text: It closes.
    evidence:
      - test: internal/example_test.go#TestCloses
        shows: stand-in
x-afakt-relations:
  mitigates: [../threats/example.md]
---
# Example (C1)

A summary.

## How it works

## Requirements

## Limits

## Source files
`
vet("control.md", control)
for (const [from, to, message] of [
  ["x-afakt-tested: automated", "x-afakt-tested: yes", /x-afakt-tested/],
  ["internal/example.go", "../example.go", /x-afakt-code/],
  ["example_test.go#TestCloses", "example_test.go", /x-afakt-requirements/],
  ["shows: stand-in", "shows: nothing", /x-afakt-requirements/],
  ["../threats/example.md", "../guarantees/example.md", /relations"\.mitigates/],
  ["## Requirements\n", "", /outline\.sections/],
] as const) {
  assert.ok(control.includes(from))
  assert.throws(() => vet("bad-control.md", control.replace(from, to)), message)
}

const term = (more = "", description = "One thing.", state = "approved") => `---
type: Term
title: one
x-afakt-id: 01kd3wqvh8e7j9m2n4p6r8t0va
description: ${description}
x-afakt-term-status: ${state}
tags: [agents]
updated: "2026-12-22"
${more}---
`
const alias = (kind: string, more: string) => `---
type: Term Alias
title: O
x-afakt-id: 01kd3wqvh8e7j9m2n4p6r8t0vb
description: O is short for one.
updated: "2026-12-22"
x-afakt-alias-kind: ${kind}
x-afakt-alias-of: one.md
${more}---
O is short for [one](one.md).
`
vet("term.md", term())
vet("term.md", term("superseded_by: two.md\n", "One thing.", "retired"))
vet("alias.md", alias("initialism", "x-afakt-term-alias-status: approved\n"))
vet("alias.md", alias("former-name", "x-afakt-term-alias-status: retired\nsuperseded_by: one.md\n"))
vet("alias.md", alias("initialism", "x-afakt-term-alias-status: retired\n"))
vet("term.md", term("", "The stream AFAKT_EVENTS and its dry_run flag."))
for (const [source, want] of [
  [term("", "One thing. It runs."), /description/],
  [term("", "One thing. afakt runs it."), /description/],
  [term("", "One thing"), /description/],
  [term("", "One `thing`."), /description/],
  [term().replace("[agents]", "[unknown]"), /tags/],
  [term().replace("01kd3", "term_01kd3"), /x-afakt-id/],
  [term().replace("h8e7j9", "h847j9"), /x-afakt-id/],
  [term("", "One *thing*."), /description/],
  [term("", "One _thing_."), /description/],
  [term("", "\"One thing.\\tIt runs.\""), /description/],
  [term("", "One [thing][1]."), /description/],
  [term("generated: {by: Claude, at: \"2026-12-22T00:00:00Z\"}\n"), /generated/],
  [term("x-afakt-synonyms: [{label: uno, status: admitted, note: \"A **note**.\"}]\n"), /note/],
  [term("x-afakt-synonym: one\n"), /x-afakt-synonym/],
  [term("superseded_by: two.md\n"), /only to a retired term/],
  [term("sources: [{resource: \"http://example.org\", title: A}]\n"), /resource/],
  [term("sources: [{resource: \"https://\", title: A}]\n"), /resource/],
  [term() + "# One\n", /headings/],
  [alias("initialism", "x-afakt-term-alias-status: approved\nsuperseded_by: one.md\n"), /only a former-name alias/],
  [term("status: draft\n"), /status/],
  [alias("initialism", "x-afakt-term-alias-status: approved\n").replace(/x-afakt-id.*\n/, ""), /x-afakt-id/],
  [alias("former-name", "x-afakt-term-alias-status: retired\nsuperseded_by: two.md\n"), /superseded_by/],
  [alias("former-name", "x-afakt-term-alias-status: retired\n"), /superseded_by/],
  [alias("initialism", "x-afakt-term-alias-status: approved\n") + "\nMore.\n", /preamble/],
] as const) assert.throws(() => vet("term.md", source), want)
