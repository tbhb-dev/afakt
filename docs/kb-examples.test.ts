// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Runs `af kb check` on example pages, and compares its findings with the expected ones.
// //docs:kb_check_test checks the pages of the site.
import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import { globSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join, resolve } from "node:path"

const af = resolve(process.env.RUNFILES_DIR!, process.env.AF_BIN!)
const schemas = [...globSync("docs/cue/*.cue"), ...globSync("rules/docs/schemas/*")]
const batchSize = 50

// A pattern stands for a value that doesn't fit, and matches its key. Text names the rule too.
type Want = string | RegExp
type Example = { path: string; source: string; want: Want[] }
const examples: Example[] = []

// Each example has a folder of its own, so any number of them can use one file name.
function refuse(file: string, source: string, ...want: Want[]) {
  examples.push({ path: `docs/src/content/docs/example-${examples.length}/${file}`, source, want })
}
const vet = (file: string, source: string) => refuse(file, source)
const fits = (finding: string | undefined, want: Want) =>
  typeof want === "string" ? finding === want : want.test(/^page\.bad-value (.*)/.exec(finding ?? "")?.[1] ?? "")

// The examples share IDs, and name pages and code that don't exist, so these rules find mistakes in most of them.
const otherRules = ["id.duplicate", "link.broken", "path.missing", "relation.broken"]

// Returns the findings for each page: the rule with the key or, for a missing section, its title.
function check(batch: Example[]) {
  // `af --root` skips symbolic links, and a test's files are links. So this writes copies.
  const root = mkdtempSync(join(process.env.TEST_TMPDIR ?? tmpdir(), "examples-"))
  const files = [...schemas.map(file => [file, readFileSync(file, "utf8")] as const), ...batch.map(({ path, source }) => [path, source] as const)]
  for (const [file, content] of files) {
    mkdirSync(dirname(join(root, file)), { recursive: true })
    writeFileSync(join(root, file), content)
  }
  const { error, status, stdout, stderr } = spawnSync(af, ["kb", "check", "--json", "--all", "--root", root], { encoding: "utf8", maxBuffer: 2 ** 26 })
  if (error) throw error
  assert.ok((status === 0 || status === 1) && stdout, stderr)
  const report = JSON.parse(stdout)
  assert.equal(report.pages_checked, batch.length)
  const found = new Map<string, string[]>(batch.map(({ path }) => [path, []]))
  for (const { page, rule, level, key, message } of report.findings) {
    if (otherRules.includes(rule)) continue
    const place = rule === "section.missing" ? message.split('"')[1] : key
    found.get(page)!.push(`${level === "error" ? "" : `${level} `}${rule} ${place}`)
  }
  return found
}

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
refuse("empty.mdx", index, "page.bad-outline outline.hasListOrTable")
refuse("label.mdx", index.replace("Overview", "Other") + "- Example", "page.bad-value sidebar.label")
refuse("standard.md", index.replace("type: Index", "type: Standard") + "- Example", "page.unknown-type type")

const overview = index.replace("type: Index", "type: Overview")
vet("overview.md", overview)
refuse("overview.md", overview.replace("status: draft\n", ""), "page.missing-key status")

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
for (const [from, to, ...want] of [
  ["x-afakt-threat-risk: high", "x-afakt-threat-risk: low", "threat.wrong-risk x-afakt-threat-risk"],
  ["x-afakt-threat-risk: high\n", "", "page.incomplete x-afakt-threat-risk"],
  ["x-afakt-threat-risk", "x-afakt-threat-risk-level", "page.incomplete x-afakt-threat-risk", "page.unknown-key x-afakt-threat-risk-level"],
  ["order: 1", "order: 2", /sidebar\.order/],
  ['(R1)"', '(R2)"', "page.bad-value title"],
  ["# Example", "# Other", "page.bad-outline outline.headings[0]"],
  ["## Controls\n", "", "section.missing Controls"],
  ["../actors/example.md", "../assets/example.md", "page.bad-value x-afakt-relations.carried-out-by[0]"],
] as const) {
  assert.ok(threat.includes(from))
  refuse("bad-threat.md", threat.replace(from, to), ...want)
}

const control = `---
type: Security Control
title: "Example (C1)"
description: A sample control.
tags: [security]
status: draft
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
for (const [from, to, ...want] of [
  ["x-afakt-tested: automated", "x-afakt-tested: yes", /x-afakt-tested/],
  ["internal/example.go", "../example.go", /x-afakt-code/],
  ["example_test.go#TestCloses", "example_test.go", /x-afakt-requirements/],
  ["shows: stand-in", "shows: nothing", /x-afakt-requirements/],
  ["../threats/example.md", "../guarantees/example.md", /mitigates/],
  ["../threats/example.md", cve, /mitigates/],
  ["../threats/example.md", `../threats/example.md, ${cve.replace("https", "http")}`, /mitigates/],
  ["../threats/example.md", "../threats/example.md, ../threats/example.md", /mitigates/],
  ["## Requirements\n", "", "section.missing Requirements"],
] as const) {
  assert.ok(control.includes(from))
  refuse("bad-control.md", control.replace(from, to), ...want)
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
  refuse("assumption.md", assumption(status, "x-afakt-relations: {relied-on-by: []}\n"), /relied-on-by/)
  refuse("assumption.md", assumption(status, reliedOn.replace("boundaries", "zones")), /relied-on-by/)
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
for (const [source, ...want] of [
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
  [term("x-afakt-synonym: one\n"), "page.unknown-key x-afakt-synonym"],
  [term(related("superseded-by: [two.md]")), /superseded-by/],
  [term("superseded_by: two.md\n", "One thing.", "retired"), "page.unknown-key superseded_by"],
  [term(related("distinct-from: []")), /distinct-from/],
  [term(related("distinct-from: [two.md, two.md]")), /distinct-from/],
  [term(related("distinct-from: [../two.md]")), /distinct-from/],
  [term(related("alias-of: [two.md]")), "page.unknown-key x-afakt-relations.alias-of"],
  [term("sources: [{resource: \"http://example.org\", title: A}]\n"), /resource/],
  [term("sources: [{resource: \"https://\", title: A}]\n"), /resource/],
  [term() + "# One\n", "page.bad-outline outline.headings[0]"],
  [alias("initialism", "x-afakt-term-alias-status: approved\n").replace("[one.md]", "[one.md, two.md]"), /alias-of/],
  [alias("initialism", "x-afakt-term-alias-status: approved\n").replace(/x-afakt-relations.*\n/, ""), "page.incomplete x-afakt-relations"],
  [term("status: draft\n"), "page.unknown-key status"],
  [alias("initialism", "x-afakt-term-alias-status: approved\n").replace(/x-afakt-id.*\n/, ""), "page.missing-key x-afakt-id"],
  [alias("former-name", "x-afakt-term-alias-status: approved\n"), /x-afakt-term-alias-status/],
  [alias("former-name", ""), "page.missing-key x-afakt-term-alias-status"],
  [replacedAlias.replace("status: retired", "status: approved"), /superseded-by/],
  [term("x-afakt-distinct-from: [two.md]\n"), "page.unknown-key x-afakt-distinct-from"],
  [alias("initialism", "x-afakt-term-alias-status: approved\nx-afakt-alias-of: one.md\n"), "page.unknown-key x-afakt-alias-of"],
  [alias("initialism", "x-afakt-term-alias-status: approved\n") + "\nMore.\n", "page.bad-outline outline.preamble"],
] as const) refuse("term.md", source, ...want)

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
x-afakt-${type.toLowerCase().replaceAll(" ", "-")}-status: ${state}
generated: {by: claude-code/claude-opus-5-6, at: "2026-12-22T19:00:00Z"}
${more}---
# Example
`
for (const type of ["Process", "Procedure", "Guide"]) {
  for (const state of ["wip", "draft", "retired"]) vet("doc.md", doc(type, state))
  vet("doc.md", doc(type, "approved", (type === "Process" ? "" : partOf) + validation))
}
vet("doc.md", doc("Guide", "approved"))
refuse("doc.md", doc("Rules", "draft", "status: draft\n"), "page.unknown-type type")
for (const target of [".", "../.."]) vet("doc.md", doc("Procedure", "draft", partOf.replace("index.md", target)))
const replacement = "x-afakt-relations: {superseded-by: [replacement.md]}\n"
vet("doc.md", doc("Procedure", "retired", replacement))
const asset = `---
type: Asset
title: "Example (AF2)"
description: A sample asset.
tags: [security]
status: draft
updated: "2026-12-23"
sidebar:
  order: 2
x-afakt-id: 01mafc4gsxe0x8md5n4cw2jt5z
x-afakt-label: AF2
x-afakt-asset-class: confidential
x-afakt-relations:
  crosses: [../boundaries/example.md]
  protected-by: [../controls/example.md]
---
# Example (AF2)

A summary.

## Location

## When it's destroyed

## Controls
`
vet("asset.md", asset)
vet("asset.md", asset.replace("[../controls/example.md]", "[]"))
refuse("asset.md", asset.replace(/ {2}protected-by.*\n/, ""), "page.incomplete x-afakt-relations.protected-by")
refuse("asset.md", asset.replace("[../boundaries/example.md]", "[]"), /crosses/)
refuse("asset.md", asset.replace("protected-by", "protected_by"), "page.unknown-key x-afakt-relations.protected_by")
vet("doc.md", doc("Procedure", "draft", "x-other-key: 1\n"))
const agent = doc("Process", "approved", validation).replace("claude-code/claude-opus-5-6", "agent:agent_1")
vet("doc.md", agent)
for (const [source, ...want] of [
  [doc("Process", "draft", partOf), "page.unknown-key x-afakt-relations.part-of"],
  [doc("Procedure", "draft", partOf.replace("part-of", "invented")), "page.unknown-key x-afakt-relations.invented"],
  [doc("Procedure", "draft", partOf.replace("index.md", cve)), /part-of/],
  [doc("Procedure", "draft", partOf.replace("index.md", "index.md, ../index.md")), /part-of/],
  [doc("Procedure", "draft", replacement), /superseded-by/],
  [doc("Procedure", "approved", partOf), "validation.wrong x-afakt-validation"],
  [doc("Process", "approved"), "validation.wrong x-afakt-validation"],
  [doc("Guide", "approved", partOf), "validation.wrong x-afakt-validation"],
  [doc("Procedure", "draft", validation), "validation.wrong x-afakt-validation"],
  [doc("Procedure", "wip", validation), "validation.wrong x-afakt-validation"],
  [doc("Procedure", "validated"), /x-afakt-procedure-status/],
  [agent.replace("codex/gpt-6.3-astra", "agent:agent_1"), "validation.wrong x-afakt-validation.by"],
  [doc("Process", "approved", validation.replace("codex/gpt-6.3-astra", "human:tony")), /validation"?\.by/],
  [doc("Process", "approved", validation.replace("https://", "http://")), /evidence/],
  [doc("Process", "draft", "status: draft\n"), "page.unknown-key status"],
  [doc("Process", "draft", "stale_afer: 1\n"), "page.unknown-key stale_afer"],
  [doc("Process", "draft", "x-afakt-generated-from: {source: a, digest: \"sha256:" + "0".repeat(64) + "\"}\n"), /generated\.by/],
  [doc("Process", "draft").replace(/x-afakt-id.*\n/, ""), "page.missing-key x-afakt-id"],
  [doc("Process", "draft").replace(/generated.*\n/, ""), "page.missing-key generated"],
  [doc("Process", "draft").replace("T19:00:00Z", ""), /generated\.at/],
  [doc("Process", "draft", "tags: [a, a]\n"), /tags/],
] as const) refuse("doc.md", source, ...want)

const rfcSections = ["Problem", "Proposal", "Decisions to make"]
const headings = (sections: string[]) => sections.map(title => `\n## ${title}\n\nText.\n`).join("")
const rfc = (state: string, extra = "", number = "0033") =>
  doc("RFC", state, `x-afakt-label: RFC-${number}\n${extra}`) + headings(rfcSections)
const rfcPage = (relations: string) => doc("RFC Page", "draft").replace(/x-afakt-rfc-page-status.*\n/, relations)
for (const state of ["wip", "draft", "approved"]) vet("doc.md", rfc(state))
vet("doc.md", rfc("retired", "x-afakt-rfc-outcome: rejected\n"))
vet("doc.md", rfc("approved").replace(headings(rfcSections), ""))
vet("doc.md", rfc("draft", "x-afakt-relations: {depends-on: [../0002-other/index.md]}\n"))
for (const [number, state, extra] of [
  ["0033", "wip", ""],
  ["0033", "draft", ""],
  ["0034", "approved", ""],
  ["0035", "retired", "x-afakt-rfc-outcome: withdrawn\n"],
]) {
  const source = rfc(state, extra, number)
  vet("doc.md", source + headings(["Another section"]))
  for (const title of rfcSections) {
    refuse("doc.md", source.replace(`## ${title}\n`, `### ${title}\n`), `page.bad-outline outline.missing ${title}`)
  }
}
const screen = (...sections: string[]) => doc("Web UI RFC", "draft", "x-afakt-label: RFC-0001\n") + headings(sections)
const screenSections = ["Summary", "Problem", "Proposal", "Decisions to make", "Parts that the design system lacks"]
vet("doc.md", screen(...screenSections, "Not in the first version"))
refuse("doc.md", screen(...screenSections).replace("generated: {", "zzz: 1\ngenerated: {"), "page.unknown-key zzz")
refuse("doc.md", screen(...screenSections.filter(title => title !== "Problem")), "page.bad-outline outline.missing Problem")
refuse("doc.md", screen(...screenSections).replace("x-afakt-web-ui-rfc-status", "x-afakt-rfc-status"), "page.missing-key x-afakt-web-ui-rfc-status")
for (const target of ["index.md", "../index.md", ".", "..", "../.."]) vet("doc.md", rfcPage(`x-afakt-relations: {part-of: [${target}]}\n`))
for (const [source, ...want] of [
  [rfc("retired"), "page.incomplete x-afakt-rfc-outcome"],
  [rfc("draft", "x-afakt-rfc-outcome: completed\n"), "page.bad-value x-afakt-rfc-outcome"],
  [rfc("draft").replace("RFC-0033", "RFC-1"), /x-afakt-label/],
  [rfc("draft", "x-afakt-relations: {part_of: [index.md]}\n"), "page.unknown-key x-afakt-relations.part_of"],
  [rfcPage(""), "page.incomplete x-afakt-relations"],
  [rfcPage("x-afakt-relations: {part-of: [index.md, ../index.md]}\n"), /part-of/],
  ...["other.md", "...", "./", "../other"].map(target => [rfcPage(`x-afakt-relations: {part-of: [${target}]}\n`), /part-of/] as const),
  [rfcPage("x-afakt-rfc-status: draft\nx-afakt-relations: {part-of: [index.md]}\n"), "page.unknown-key x-afakt-rfc-status"],
] as const) refuse("doc.md", source, ...want)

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
for (const [source, ...want] of [
  [fault.replace("severity: 3", "severity: 5"), /x-afakt-fault-severity/],
  [fault.replace("probability: 2", "probability: 0"), /x-afakt-fault-probability/],
  [fault.replace("criticality: 6", "criticality: 5"), "fault.wrong-criticality x-afakt-fault-criticality"],
  [fault.replace("response: fail", "response: hope"), /x-afakt-fault-response/],
  [fault.replace(/x-afakt-fault-response.*\n/, ""), "page.incomplete x-afakt-fault-response"],
  [fault.replace("a_test.go#TestA", "a.go#TestA"), /x-afakt-tests/],
  [fault.replace("can-cause", "causes"), "page.unknown-key x-afakt-relations.causes"],
  [fault.replace("handled-by: [../systems/server.yaml], ", ""), "page.incomplete x-afakt-relations.handled-by"],
  [fault.replace("handled-by: [../systems/server.yaml]", "handled-by: [../systems/server.yaml, ../systems/worker.yaml]"), /handled-by/],
  [fault.replace("../systems/server.yaml", "../systems/server.md"), /handled-by/],
  [fault.replace("x-afakt-fault-step: run", "x-afakt-fault-step: run\nx-afakt-fault-area: server"), "page.unknown-key x-afakt-fault-area"],
  [fault.replace("## Prevention\n\n", ""), "section.missing Prevention"],
  [fault.replace("### What to do\n\n", ""), "section.missing What to do"],
  [fault.replace("# Example\n", "# Another title\n"), "page.bad-outline outline.headings[0]"],
  [fault.slice(0, fault.indexOf("# Example")), "page.bad-outline outline.headings", "section.missing Cause", "section.missing Detection", "section.missing Effect", "section.missing Handling", "section.missing Prevention"],
  [fault.replace("| System |\n| --- |\n| [Server](../systems/server.yaml) |\n\n", ""), "page.bad-outline outline.headings[0]"],
  [fault.replace("status: draft", "status: draft\nx-afakt-issues: [1]"), "page.unknown-key x-afakt-issues"],
] as const) refuse("fault.md", source, ...want)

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
    const mappings = [
      "generated", "generated.x-afakt-contributors[0]", "generated.x-afakt-contributors[1]", "sources[0]", "verified[0]", "sidebar",
      ...(by.startsWith("process:") ? ["x-afakt-generated-from"] : []), "x-afakt-validation",
    ]
    lines.forEach((line, i) => {
      // The first key of each list item and each nested mapping.
      const start = /^( +- )\w/.exec(line) ?? (/^ *[\w-]+:$/.test(lines[i - 1] ?? "") && /^( +)\w/.exec(line))
      if (!start) return
      const bad = lines.with(i, `${start[1]}zzz: 1\n${line.replace("- ", "  ")}`).join("\n")
      refuse("doc.md", bad, `page.unknown-key ${mappings.shift()}.zzz`)
    })
    assert.deepEqual(mappings, [])
  }
}

for (const state of ["wip", "draft", "approved", "retired"]) vet("doc.md", doc("Architecture", state))
for (const [source, ...want] of [
  [doc("Architecture", "stable"), /x-afakt-architecture-status/],
  [doc("Architecture", "draft", "status: draft\n"), "page.unknown-key status"],
] as const) refuse("doc.md", source, ...want)
const zzz = doc("Architecture", "draft").replace("generated: {", "generated: {zzz: 1, ")
refuse("doc.md", zzz, "page.unknown-key generated.zzz")

const wrong: object[] = []
for (let start = 0; start < examples.length; start += batchSize) {
  const batch = examples.slice(start, start + batchSize)
  const found = check(batch)
  for (const { path, source, want } of batch) {
    const got = found.get(path)!.sort()
    if (got.length !== want.length || !want.every((item, i) => fits(got[i], item))) wrong.push({ path, source, got, want })
  }
}
assert.deepEqual(wrong, [])
const refused = examples.filter(({ want }) => want.length).length
console.log(`Checked ${examples.length - refused} pages without mistakes and ${refused} with mistakes`)
