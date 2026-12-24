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
import { malformedException } from "./src/records/exceptions.ts"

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
  return { frontmatter: parse(header[1]!), outline: { preamble, headings } }
}

const cue = join(process.env.RUNFILES_DIR!, process.env.CUE_BIN!)
const schemas = readdirSync("docs/cue").filter(name => name.endsWith(".cue")).sort().map(name => join("docs/cue", name))

const exported = spawnSync(cue, ["export", ...schemas, "-e", "[for name, _ in pages {name}]"], { encoding: "utf8" })
if (exported.error) throw exported.error
assert.equal(exported.status, 0, exported.stderr)
const specialized = new Set<string>(JSON.parse(exported.stdout))

function vet(file: string, source: string) {
  const page = exportPage(file, source)
  const type = page.frontmatter?.type
  if (type === "Guide" && malformedException(source)) throw new Error(`${file}: inline exception needs a rule ID and a reason`)
  const schema = specialized.has(type) ? `pages[${JSON.stringify(type)}]` : "generic"
  const result = spawnSync(cue, ["vet", "-c", ...schemas, "json:", "-", "-d", schema], {
    input: JSON.stringify(page),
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

// Every page schema must be readable without a page; types with expected sections expose a list.
const unreadable: string[] = []
for (const name of specialized) {
  const result = spawnSync(cue, ["export", ...schemas, "-e", `pages[${JSON.stringify(name)}].outline.sections`], {
    encoding: "utf8",
  })
  if (result.error) throw result.error
  if (result.status === 0) {
    const sections = JSON.parse(result.stdout)
    assert.ok(Array.isArray(sections) && sections.every(s => typeof s === "string"), `${name}: outline.sections`)
  } else if (!/^undefined field: sections:(?:\n    .*)*$/.test(result.stderr.trim())) {
    unreadable.push(`${name}: ${result.stderr.trim()}`)
  }
}
assert.deepEqual(unreadable, [])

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
vet("standard.md", standard.replace("status: active", "status: active\nsidebar: {order: 1, hidden: true}"))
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

const overview = index.replace("type: Index", "type: Overview")
vet("overview.md", overview)
assert.throws(() => vet("overview.md", overview.replace("status: draft\n", "")), /frontmatter\.status.*required/)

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
  carried-out-by: [../actors/example.md]
---
# Example (R1)

A summary.

## Attack

## Controls

## Residual
`
vet("threat.md", threat)
vet("threat.md", threat.replace("order: 1", "order: 1\n  label: Example\n  hidden: true"))
for (const [from, to, message] of [
  ["x-afakt-threat-risk: high", "x-afakt-threat-risk: low", /x-afakt-threat-risk/],
  ["x-afakt-threat-risk: high\n", "", /x-afakt-threat-risk.*required/],
  ["x-afakt-threat-risk", "x-afakt-threat-risk-level", /risk-level.*not allowed/],
  ["order: 1", "order: 2", /sidebar\.order/],
  ['(R1)"', '(R2)"', /frontmatter\.title/],
  ["# Example", "# Other", /headings\.0\.title/],
  ["## Controls\n", "", /outline\.sections/],
  ["../actors/example.md", "../assets/example.md", /relations"\."?carried-out-by/],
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
const cve = '"https://www.cve.org/CVERecord?id=CVE-2024-1234"'
vet("control.md", control.replace("example.md]", `example.md, ${cve}]`))
for (const [from, to, message] of [
  ["x-afakt-tested: automated", "x-afakt-tested: yes", /x-afakt-tested/],
  ["internal/example.go", "../example.go", /x-afakt-code/],
  ["example_test.go#TestCloses", "example_test.go", /x-afakt-requirements/],
  ["shows: stand-in", "shows: nothing", /x-afakt-requirements/],
  ["../threats/example.md", "../guarantees/example.md", /mitigates/],
  ["../threats/example.md", cve, /mitigates/],
  ["../threats/example.md", `../threats/example.md, ${cve.replace("https", "http")}`, /mitigates/],
  ["../threats/example.md", "../threats/example.md, ../threats/example.md", /mitigates/],
  ["## Requirements\n", "", /outline\.sections/],
] as const) {
  assert.ok(control.includes(from))
  assert.throws(() => vet("bad-control.md", control.replace(from, to)), message)
}

const assumption = (status: string, relations = "") => `---
type: Security Assumption
title: "Example (A1)"
description: A sample assumption.
tags: [security]
status: ${status}
updated: "2026-12-23"
sidebar:
  order: 1
x-afakt-id: 01maf7ecn2erj8sr8ez3xdmwkc
x-afakt-label: A1
${relations}---
# Example (A1)

A summary.

## If it's wrong
`
const reliedOn = "x-afakt-relations: {relied-on-by: [../boundaries/example.md]}\n"
const replacedAssumption = "x-afakt-relations: {superseded-by: [replacement.md]}\n"
for (const status of ["draft", "stable", "deprecated"]) {
  vet("assumption.md", assumption(status, reliedOn))
  vet("assumption.md", assumption(status))
  assert.throws(() => vet("assumption.md", assumption(status, "x-afakt-relations: {relied-on-by: []}\n")), /relied-on-by/)
  assert.throws(() => vet("assumption.md", assumption(status, reliedOn.replace("boundaries", "zones"))), /relied-on-by/)
}
vet("assumption.md", assumption("deprecated", replacedAssumption))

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
x-afakt-relations: {alias-of: [one.md]}
${more}---
O is short for [one](one.md).
`
vet("term.md", term())
vet("term.md", term("sidebar: {order: 1, label: Example, hidden: true}\n"))
const related = (links: string) => `x-afakt-relations: {${links}}\n`
vet("term.md", term(related("superseded-by: [two.md]"), "One thing.", "retired"))
vet("term.md", term(related(`distinct-from: [two.md, three.md], derived-from: [../rfcs/0001-example/index.md, ${cve}]`)))
vet("alias.md", alias("initialism", "x-afakt-term-alias-status: approved\n"))
vet("alias.md", alias("former-name", "x-afakt-term-alias-status: retired\n"))
const replacedAlias = alias("initialism", "x-afakt-term-alias-status: retired\n").replace("[one.md]}", "[one.md], superseded-by: [two.md]}")
vet("alias.md", replacedAlias)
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
  [term(related("superseded-by: [two.md]")), /superseded-by/],
  [term("superseded_by: two.md\n", "One thing.", "retired"), /superseded_by.*not allowed/],
  [term(related("distinct-from: []")), /distinct-from/],
  [term(related("distinct-from: [two.md, two.md]")), /distinct-from/],
  [term(related("distinct-from: [../two.md]")), /distinct-from/],
  [term(related("alias-of: [two.md]")), /alias-of.*not allowed/],
  [term("sources: [{resource: \"http://example.org\", title: A}]\n"), /resource/],
  [term("sources: [{resource: \"https://\", title: A}]\n"), /resource/],
  [term() + "# One\n", /headings/],
  [alias("initialism", "x-afakt-term-alias-status: approved\n").replace("[one.md]", "[one.md, two.md]"), /alias-of/],
  [alias("initialism", "x-afakt-term-alias-status: approved\n").replace(/x-afakt-relations.*\n/, ""), /x-afakt-relations.*required/],
  [term("status: draft\n"), /status/],
  [alias("initialism", "x-afakt-term-alias-status: approved\n").replace(/x-afakt-id.*\n/, ""), /x-afakt-id/],
  [alias("former-name", "x-afakt-term-alias-status: approved\n"), /x-afakt-term-alias-status/],
  [alias("former-name", ""), /x-afakt-term-alias-status.*required/],
  [replacedAlias.replace("status: retired", "status: approved"), /superseded-by/],
  [term("x-afakt-distinct-from: [two.md]\n"), /x-afakt-distinct-from.*not allowed/],
  [alias("initialism", "x-afakt-term-alias-status: approved\nx-afakt-alias-of: one.md\n"), /x-afakt-alias-of.*not allowed/],
  [alias("initialism", "x-afakt-term-alias-status: approved\n") + "\nMore.\n", /preamble/],
] as const) assert.throws(() => vet("term.md", source), want)

const validation = `x-afakt-validation:
  by: codex/gpt-6.3-astra
  at: "2026-12-30T15:00:00Z"
  evidence: https://github.com/tbhb-dev/afakt/pull/700
`
const partOf = "x-afakt-relations: {part-of: [index.md]}\n"
const doc = (type: string, state: string, more = "") => `---
type: ${type}
title: Example
description: A sample page.
x-afakt-id: 01maf7ecn2erj8sr8ez3xdmwka
x-afakt-${type.toLowerCase()}-status: ${state}
generated: {by: claude-code/claude-opus-5-6, at: "2026-12-22T19:00:00Z"}
${more}---
# Example
`
for (const type of ["Process", "Procedure", "Guide"]) {
  for (const state of ["wip", "draft", "retired"]) vet("doc.md", doc(type, state))
  vet("doc.md", doc(type, "approved", (type === "Process" ? "" : partOf) + validation))
}
vet("doc.md", doc("Guide", "approved"))
assert.throws(() => vet("doc.md", doc("Rules", "draft", "status: draft\n")), /type/)
assert.throws(() => vet("doc.md", doc("Guide", "draft") + "\n`ast-grep-ignore: sample-001`"), /inline exception/)
for (const target of [".", "../.."]) vet("doc.md", doc("Procedure", "draft", partOf.replace("index.md", target)))
const replacement = "x-afakt-relations: {superseded-by: [replacement.md]}\n"
vet("doc.md", doc("Procedure", "retired", replacement))
const asset = readFileSync(join(root, "knowledge/engineering/security/assets/control-key.md"), "utf8")
assert.throws(() => vet("asset.md", asset.replace("protected-by", "protected_by")), /protected.by/)
vet("doc.md", doc("Procedure", "draft", "x-other-key: 1\n"))
const agent = doc("Process", "approved", validation).replace("claude-code/claude-opus-5-6", "agent:agent_1")
vet("doc.md", agent)
for (const [source, want] of [
  [doc("Process", "draft", partOf), /part-of/],
  [doc("Procedure", "draft", partOf.replace("part-of", "invented")), /invented/],
  [doc("Procedure", "draft", partOf.replace("index.md", cve)), /part-of/],
  [doc("Procedure", "draft", partOf.replace("index.md", "index.md, ../index.md")), /part-of/],
  [doc("Procedure", "draft", replacement), /superseded-by/],
  [doc("Procedure", "approved", partOf), /x-afakt-validation.*required/],
  [doc("Process", "approved"), /x-afakt-validation.*required/],
  [doc("Guide", "approved", partOf), /x-afakt-validation.*required/],
  [doc("Procedure", "draft", validation), /x-afakt-validation/],
  [doc("Procedure", "wip", validation), /x-afakt-validation/],
  [doc("Procedure", "validated"), /x-afakt-procedure-status/],
  [agent.replace("codex/gpt-6.3-astra", "agent:agent_1"), /validation"?\.by/],
  [doc("Process", "approved", validation.replace("codex/gpt-6.3-astra", "human:tony")), /validation"?\.by/],
  [doc("Process", "approved", validation.replace("https://", "http://")), /evidence/],
  [doc("Process", "draft", "status: draft\n"), /status.*not allowed/],
  [doc("Process", "draft", "stale_afer: 1\n"), /stale_afer.*not allowed/],
  [doc("Process", "draft", "x-afakt-generated-from: {source: a, digest: \"sha256:" + "0".repeat(64) + "\"}\n"), /generated\.by/],
  [doc("Process", "draft").replace(/x-afakt-id.*\n/, ""), /required.*x-afakt-id|x-afakt-id.*required/],
  [doc("Process", "draft").replace(/generated.*\n/, ""), /required.*generated|generated.*required/],
  [doc("Process", "draft").replace("T19:00:00Z", ""), /generated\.at/],
  [doc("Process", "draft", "tags: [a, a]\n"), /tags/],
] as const) assert.throws(() => vet("doc.md", source), want)

const rfc = (state: string, extra = "") => doc("RFC", state, `x-afakt-label: RFC-0001\n${extra}`)
const rfcPage = (relations: string) => doc("RFC Page", "draft").replace(/x-afakt-rfc page-status.*\n/, relations)
for (const state of ["wip", "draft", "approved"]) vet("doc.md", rfc(state))
vet("doc.md", rfc("retired", "x-afakt-rfc-outcome: rejected\n"))
vet("doc.md", rfc("draft", "x-afakt-relations: {depends-on: [../0002-other/index.md]}\n"))
for (const target of ["index.md", "../index.md", ".", "..", "../.."]) vet("doc.md", rfcPage(`x-afakt-relations: {part-of: [${target}]}\n`))
for (const [source, want] of [
  [rfc("retired"), /x-afakt-rfc-outcome.*required/],
  [rfc("draft", "x-afakt-rfc-outcome: completed\n"), /only a retired RFC has an outcome/],
  [rfc("draft").replace("RFC-0001", "RFC-1"), /x-afakt-label/],
  [rfc("draft", "x-afakt-relations: {part_of: [index.md]}\n"), /part_of.*not allowed/],
  [rfcPage(""), /x-afakt-relations.*required/],
  [rfcPage("x-afakt-relations: {part-of: [index.md, ../index.md]}\n"), /part-of/],
  ...["other.md", "...", "./", "../other"].map(target => [rfcPage(`x-afakt-relations: {part-of: [${target}]}\n`), /part-of/] as const),
  [rfcPage("x-afakt-rfc-status: draft\nx-afakt-relations: {part-of: [index.md]}\n"), /x-afakt-rfc-status.*not allowed/],
] as const) assert.throws(() => vet("doc.md", source), want)

const fault = `---
type: Fault
title: Example
description: A sample fault.
x-afakt-id: 01maf7ecn2erj8sr8ez3xdmwka
x-afakt-fault-status: draft
generated: {by: claude-code/claude-opus-5-6, at: "2026-12-22T19:00:00Z"}
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: assumed
x-afakt-tests: [{test: internal/a_test.go#TestA, shows: stand-in}]
x-afakt-code: [{file: internal/a.go, names: [Run]}]
x-afakt-relations: {handled-by: [../systems/server.yaml], can-cause: [other.md]}
---
# Example

| System |
| --- |
| [Server](../systems/server.yaml) |

A condition.

## Effect

## Cause

## Prevention

## Detection

## Handling

### What afakt does

### What to do

### Not built yet
`
vet("fault.md", fault)
for (const [source, want] of [
  [fault.replace("severity: 3", "severity: 5"), /x-afakt-fault-severity/],
  [fault.replace("probability: 2", "probability: 0"), /x-afakt-fault-probability/],
  [fault.replace("criticality: 6", "criticality: 5"), /x-afakt-fault-criticality/],
  [fault.replace("response: fail", "response: hope"), /x-afakt-fault-response/],
  [fault.replace(/x-afakt-fault-response.*\n/, ""), /x-afakt-fault-response.*required/],
  [fault.replace("a_test.go#TestA", "a.go#TestA"), /x-afakt-tests/],
  [fault.replace("can-cause", "causes"), /causes.*not allowed/],
  [fault.replace("handled-by: [../systems/server.yaml], ", ""), /handled-by.*required/],
  [fault.replace("handled-by: [../systems/server.yaml]", "handled-by: [../systems/server.yaml, ../systems/worker.yaml]"), /handled-by/],
  [fault.replace("../systems/server.yaml", "../systems/server.md"), /handled-by/],
  [fault.replace("x-afakt-fault-step: run", "x-afakt-fault-step: run\nx-afakt-fault-area: server"), /x-afakt-fault-area.*not allowed/],
  [fault.replace("## Prevention\n\n", ""), /outline\.sections/],
  [fault.replace("### What to do\n\n", ""), /outline\.handling/],
  [fault.replace("# Example\n", "# Another title\n"), /outline\.headings/],
  [fault.slice(0, fault.indexOf("# Example")), /outline\.headings/],
  [fault.replace("| System |\n| --- |\n| [Server](../systems/server.yaml) |\n\n", ""), /outline\.headings/],
  [fault.replace("status: draft", "status: draft\nx-afakt-issues: [1]"), /x-afakt-issues.*not allowed/],
] as const) assert.throws(() => vet("fault.md", source), want)

// Every nested field refuses an unknown key, whether the author has an agent ID or only a name.
const full = (type: string, by: string) => `---
type: ${type}
title: Example
description: A sample page.
x-afakt-id: 01maf7ecn2erj8sr8ez3xdmwka
x-afakt-${type.toLowerCase()}-status: approved
generated:
  by: ${by}
  at: "2026-12-22T19:00:00Z"
  x-afakt-contributors:
    - role: generated
      harness: codex
      model: openai:gpt-6.3-astra
      at: "2026-12-22T19:00:00Z"
    - role: assisted
      agent: agent_01maf7ecn2erj8sr8ez3xdmwka
      launch: agent_launch_01maf7ecn2erj8sr8ez3xdmwka
      for: Example
      harness: codex
      model: openai:gpt-6.3-astra
      at: "2026-12-22T19:00:00Z"
sources:
  - resource: index.md
verified:
  - by: human:tony
    at: "2026-12-30T15:00:00Z"
sidebar:
  label: Example
  order: 1.5
x-afakt-generated-from:
  source: Example
  digest: sha256:${"0".repeat(64)}
${validation}---
# Example
`
for (const type of ["Process", "Procedure", "Guide"]) {
  for (const by of ["claude-code/claude-opus-5-6", "agent:agent_1", "process:sync"]) {
    const page = by.startsWith("process:") ? full(type, by) : full(type, by).replace(/x-afakt-generated-from:\n.*\n.*\n/, "")
    vet("doc.md", page)
    const lines = page.split("\n")
    lines.forEach((line, i) => {
      // The first key of each list item and each nested mapping.
      const start = /^( +- )\w/.exec(line) ?? (/^ *[\w-]+:$/.test(lines[i - 1] ?? "") && /^( +)\w/.exec(line))
      if (!start) return
      const bad = lines.with(i, `${start[1]}zzz: 1\n${line.replace("- ", "  ")}`).join("\n")
      assert.throws(() => vet("doc.md", bad), /zzz.*not allowed/, `${type} by ${by}: ${line.trim()}`)
    })
  }
}

for (const state of ["wip", "draft", "approved", "retired"]) vet("doc.md", doc("Architecture", state))
for (const [source, want] of [
  [doc("Architecture", "stable"), /x-afakt-architecture-status/],
  [doc("Architecture", "draft", "status: draft\n"), /status.*not allowed/],
] as const) assert.throws(() => vet("doc.md", source), want)
const zzz = doc("Architecture", "draft").replace("generated: {", "generated: {zzz: 1, ")
assert.throws(() => vet("doc.md", zzz), /generated\.zzz.*not allowed/)
