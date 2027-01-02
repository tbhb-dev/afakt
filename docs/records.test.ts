// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Checks the YAML records under docs/src: each file against its type, then the links between them.
// Also checks what `af kb check` can't see in the pages: MDX syntax, and inline exceptions in guides.
import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import { existsSync, globSync, readdirSync, readFileSync, statSync } from "node:fs"
import { basename, dirname, join, normalize } from "node:path"
import { satteri } from "@astrojs/markdown-satteri"
import { parse } from "yaml"
import { malformedException } from "./src/records/exceptions.ts"
import { COMES_FROM } from "./src/records/target.ts"

const folders = {
  alarms: "Alarm", events: "Event", requirements: "Requirement", constraints: "Constraint", needs: "Need", systems: "System", rules: "Rules", objects: "Object", relationships: "Relationship",
  "calls-to-action": "Call to Action", attributes: "Attribute",
}
type Doc = Record<string, any>

const partTypes = ["Relationship", "Call to Action", "Attribute"]
const cue = join(process.env.RUNFILES_DIR!, process.env.CUE_BIN!)
const schemas = ["definitions", "common", "relations", "requirement", "rules", "alarm", "object", "event"].map(name => `docs/cue/${name}.cue`)

const exported = spawnSync(cue, ["export", ...schemas, "-e", "relations"], { encoding: "utf8" })
assert.equal(exported.status, 0, exported.stderr)
const relations: Record<string, { says: string; back: string; pairs: Record<string, string[]>; one: string[] }> = JSON.parse(exported.stdout)
const relationPage = readFileSync("docs/src/content/docs/knowledge/engineering/guides/relations.md", "utf8")
const table = [...relationPage.matchAll(/^\| `([a-z-]+)` \| ([^|]+) \| ([^|]+) \| ([^|]+) \| ([^|]+) \| (Yes|No) \|$/gm)]
  .map(row => row.slice(1))
const expected = Object.entries(relations).flatMap(([name, relation]) =>
  Object.entries(relation.pairs).map(([from, targets]) => [name, relation.says, relation.back, from === "*" ? "Any" : from,
    targets.map(target => target === "=" ? "Same type" : target).join(", "), relation.one.includes(from) ? "Yes" : "No"]))
assert.deepEqual(table.sort(), expected.sort())
assert.equal(COMES_FROM.toLowerCase(), relations["derived-from"]!.says)

const targetPath = (file: string, link: string) =>
  normalize(join(dirname(file), /^(\.|\.\.(\/\.\.)*)$/.test(link) ? join(link, "index.md") : link))

function vet(type: string, files: string[], input = "") {
  // The definition of "Call to Action" is #CallToAction.
  const definition = type.replace(/(^| )(\w)/g, (_, __, letter) => letter.toUpperCase())
  const result = spawnSync(cue, ["vet", "-c", ...schemas, ...files, "-d", `#${definition}`], { input, encoding: "utf8" })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(result.stderr)
}

// What's wrong between records. `page` gives the type of a Markdown page, or nothing when there's no such page.
function problems(records: Map<string, Doc>, page: (file: string) => string | undefined) {
  const found: string[] = []
  const ids = new Map<string, string>()
  const systems = [...records].filter(([, record]) => record.type === "System")
  const titles = systems.map(([, record]) => record.title)
  if (new Set(titles).size < titles.length) found.push("two systems have the same title")
  const wholes = systems.filter(([, record]) => !record["x-afakt-relations"]?.["part-of"])
  if (systems.length && wholes.length !== 1) found.push(`${wholes.length} systems aren't part of another, instead of one`)

  for (const [file, record] of records) {
    const id = record["x-afakt-id"]
    if (ids.has(id)) found.push(`${file}: has the ID of ${ids.get(id)}`)
    ids.set(id, file)
    const system = record["x-afakt-ears"]?.system
    if (system && !titles.includes(system)) found.push(`${file}: no system is called "${system}"`)
    found.push(...objectProblems(file, record, link => records.get(targetPath(file, link))?.type ?? page(targetPath(file, link))))
    for (const [relation, links] of Object.entries<string[]>(record["x-afakt-relations"] ?? {})) {
      const pairs = relations[relation]?.pairs
      const allowed = pairs?.[record.type] ?? pairs?.["*"] ?? []
      for (const link of links) {
        if (link.startsWith("https://") && allowed.includes("URL")) continue
        const target = targetPath(file, link)
        const type = records.get(target)?.type ?? page(target)
        if (!type) found.push(`${file}: ${relation} has no target at ${link}`)
        else if (!allowed.includes(type) && !(allowed.includes("=") && type === record.type)) found.push(`${file}: ${relation} can't point to a ${type}`)
        // This relation says the same in both directions, so one side has it.
        const back: string[] = relation === "see-also" ? records.get(target)?.["x-afakt-relations"]?.[relation] ?? [] : []
        if (file <= target && back.some(link => targetPath(target, link) === file)) found.push(`${file}: remove see-also here or in ${target}`)
      }
    }
  }
  function hasCycle(file: string, ancestors: Set<string>): boolean {
    if (ancestors.has(file)) return true
    const parents: string[] = records.get(file)?.["x-afakt-relations"]?.["part-of"] ?? []
    return parents.some(link => hasCycle(targetPath(file, link), new Set(ancestors).add(file)))
  }
  for (const [file] of records) {
    if (hasCycle(file, new Set())) found.push(`${file}: is part of itself`)
  }
  return [...found, ...partProblems(records), ...ruleProblems(records), ...(found.length ? [] : misplaced(records))]
}

// The links of an object and of its parts have a target of the right type, and each command of a call to action exists.
// A manual page alone isn't enough, because the page of a command that isn't built says so.
function objectProblems(file: string, record: any, type: (link: string) => string | undefined, manual = manualPage) {
  const found: string[] = []
  const defined = [...record["x-afakt-object"]?.["defined-in"] ?? [], record["x-afakt-relationship"]?.to].filter(Boolean)
  for (const link of defined) if (!["Term", "System"].includes(type(link) ?? "")) found.push(`${file}: no term or system at ${link}`)
  const help = Object.values<any>(record["x-afakt-attribute"]?.values ?? {}).map(value => value.help).filter(Boolean)
  for (const link of help) if (!type(link.split("#")[0])) found.push(`${file}: no page at ${link}`)
  const command = record["x-afakt-call-to-action"]?.command
  if (command) {
    const text = manual(command)
    if (text === undefined) found.push(`${file}: no manual page for ${command}`)
    else if (text.includes("nobody has built")) found.push(`${file}: nobody has built ${command}`)
  }
  return found
}

// Each object has at least one part of each type, because a missing file looks the same as none. No two parts of one
// type have the same title on one object.
function partProblems(records: Map<string, Doc>) {
  const found: string[] = []
  const seen = new Map<string, string>()
  const has = new Set<string>()
  for (const [file, record] of records) {
    if (!partTypes.includes(record.type)) continue
    const object = targetPath(file, record["x-afakt-relations"]["part-of"][0])
    const key = `${object}: ${record.type} ${record.title}`
    if (seen.has(key)) found.push(`${file}: has the title of ${seen.get(key)}`)
    seen.set(key, file)
    has.add(`${object}: ${record.type}`)
  }
  for (const [file, record] of records) {
    if (record.type !== "Object") continue
    for (const type of partTypes) if (!has.has(`${file}: ${type}`)) found.push(`${file}: has no ${type.toLowerCase()}`)
  }
  return found
}

// The synopsis has to spell the command too: a file name can't tell "profile create" from "profile-create".
function manualPage(command: string) {
  const path = `docs/src/content/docs/manual/reference/commands/afakt/${command.replaceAll(" ", "-")}.1.md`
  const text = existsSync(path) ? readFileSync(path, "utf8") : ""
  return new RegExp(`^${command}( |$)`, "m").test(text) ? text : undefined
}

function ruleProblems(records: Map<string, Doc>) {
  const found: string[] = []
  const ids = new Map<string, string>()
  for (const [file, record] of records) {
    if (record.type !== "Rules") continue
    const [, topic] = /^docs\/src\/rules\/(?:engineering|design)\/(.+)\.yaml$/.exec(file) ?? []
    if (!topic) found.push(`${file}: expected an Engineering or Design topic`)
    const prefix = topic?.replaceAll("/", "-")
    for (const id of [...Object.keys(record["x-afakt-rules"] ?? {}), ...(record["x-afakt-retired-rules"] ?? [])]) {
      if (prefix && id.slice(0, -4) !== prefix) found.push(`${file}: ${id} needs prefix ${prefix}-`)
      if (ids.has(id)) found.push(`${file}: repeated rule ID ${id} (also in ${ids.get(id)})`)
      ids.set(id, file)
    }
  }
  return found
}

// Requirements that aren't in the folder of their system. Each system has a folder in its parent's, except the whole.
function misplaced(records: Map<string, Doc>) {
  const found: string[] = []
  const folder = (system: string): string => {
    const up = records.get(system)!["x-afakt-relations"]?.["part-of"]?.[0]
    return up ? join(folder(targetPath(system, up)), basename(system, ".yaml")) : "."
  }
  const files = [...records.keys()]
  for (const [file, record] of records) {
    if (record.type !== "Requirement") continue
    const system = files.find(other => records.get(other)!.type === "System" && records.get(other)!.title === record["x-afakt-ears"].system)!
    const want = join(dirname(dirname(system)), "requirements", folder(system))
    if (dirname(file) !== want) found.push(`${file}: belongs in ${want}`)
  }
  return found
}

const records = new Map<string, Doc>()
for (const [folder, type] of Object.entries(folders)) {
  const root = `docs/src/${folder}`
  if (!existsSync(root)) continue
  const files = readdirSync(root, { encoding: "utf8", recursive: true })
    .map(name => join(root, name))
    .filter(file => !statSync(file).isDirectory())
  for (const file of files) assert.match(file, /\.yaml$/, `${file}: a record is a .yaml file`)
  for (const file of files) {
    const source = readFileSync(file, "utf8")
    try {
      const record = parse(source)
      if (type === "Rules" && malformedException(record)) throw new Error("inline exception needs a rule ID and a reason")
      records.set(file, record)
    } catch (error) {
      throw new Error(`${file}: ${error instanceof Error ? error.message : error}`, { cause: error })
    }
  }
  vet(type, files)
}
assert.ok(records.size, "No records under docs/src")
const typeIn = (source: string) => parse(source.split(/^---$/m)[1] ?? "")?.type
const pageType = (file: string) =>
  /\.mdx?$/.test(file) && existsSync(file) ? typeIn(readFileSync(file, "utf8")) : undefined
assert.deepEqual(problems(records, pageType), [])

// Each fault has an alarm, or a place on the page that says why not.
const faultLinks = (source: string) => [...source.matchAll(/\/faults\/([a-z0-9-]+)\.md/g)].map(match => match[1]!)
const withAlarm = new Set([...records.values()].filter(record => record.type === "Alarm" && record["x-afakt-alarm-status"] !== "retired")
  .flatMap(record => faultLinks((record["x-afakt-relations"]?.detects ?? []).join("\n"))))
const withoutAlarm = faultLinks(readFileSync("docs/src/content/docs/knowledge/engineering/architecture/alarms/faults-without-alarm.md", "utf8"))
const faults = globSync("docs/src/content/docs/knowledge/engineering/faults/*.md")
  .filter(file => !/^x-afakt-fault-status: retired$/m.test(readFileSync(file, "utf8"))).map(file => basename(file, ".md"))
assert.deepEqual(faults.filter(name => withAlarm.has(name) === withoutAlarm.includes(name)), [], "faults that have neither an alarm nor a reason for none, or both")

// The parser of the site, with the features that astro.config.mjs turns on.
const mdx = await satteri({ features: { definitionList: true } }).createMdxRenderer({ syntaxHighlight: false }, {})
async function pageProblems(file: string, source: string) {
  // Guides show code too, so their inline exceptions have the same form.
  const found = typeIn(source) !== "Guide" ? [] : source.split("\n").flatMap((line, i) =>
    malformedException(line) ? [`${file}:${i + 1}: inline exception needs a rule ID and a reason`] : [])
  // The parser's message starts with the line and the column.
  if (file.endsWith(".mdx")) await mdx.process(source, file, {}).catch((error: Error) => found.push(`${file}:${error.message}`))
  return found
}
const site = globSync("docs/src/content/docs/**/*.{md,mdx}")
assert.ok(site.some(file => file.endsWith(".mdx")), "No .mdx pages under docs/src/content/docs")
assert.deepEqual((await Promise.all(site.map(file => pageProblems(file, readFileSync(file, "utf8"))))).flat(), [])
for (const [file, type, text, want] of [
  ["a.md", "Guide", "ast-grep-ignore: sample-001", /^a\.md:5: inline exception/],
  ["a.md", "Guide", "ast-grep-ignore: sample-001 -- why", /^$/],
  ["a.md", "Process", "ast-grep-ignore: sample-001 {", /^$/],
  ["a.mdx", "Process", "Text {1 + 1}", /^$/],
  ["a.mdx", "Process", "Text {1 + 1\n\nMore", /^a\.mdx:5:6: .*closing brace/],
] as const) assert.match((await pageProblems(file, `---\ntype: ${type}\n---\n\n${text}\n`)).join("\n"), want)

// The architecture model has each part that names one.
const model = readFileSync("docs/src/content/docs/knowledge/engineering/architecture/workspace.dsl", "utf8")
for (const [file, record] of records) {
  const name = record["x-afakt-model"]
  if (name) assert.match(model, new RegExp(`^\\s*${name} = (softwareSystem|container|component) `, "m"), file)
}
console.log(`Validated ${records.size} records`)

// Records that have to pass, and changes to them that have to fail.
const id = (last: string) => `x-afakt-id: 01mafx7s7xfwk9vqdaxgddse0${last}\n`
const requirement = `type: Requirement
${id("k")}x-afakt-requirement-status: approved
x-afakt-ears:
  when: a person deletes a workload
  system: delete command
  shall: remove every file of the workload
x-afakt-reason: Files that stay behind fill the disk.
x-afakt-relations:
  derived-from: [../needs/example.yaml]
x-afakt-verification:
  no-files:
    method: test
    level: whole
    platforms: [macOS, Linux]
    shows: None of the files are left.
`
const constraint = `type: Constraint
${id("m")}x-afakt-constraint-status: draft
x-afakt-constraint:
  imposed-by: macOS
  fact: allows 103 bytes for the path of a Unix socket
x-afakt-consequence: A longer path fails.
x-afakt-platforms: [macOS]
x-afakt-look-again: A new major version of macOS
sources:
  - resource: https://example.com/un.h
    title: The size of the path
`
const need = `type: Need
title: Example
${id("n")}x-afakt-need-status: draft
x-afakt-need:
  who: operator
  needs-to: stop anything at once
`
const system = `type: System
title: delete command
description: Ends a workload.
${id("p")}x-afakt-system-status: draft
`
const object = `type: Object
title: Example
${id("s")}x-afakt-object-status: draft
x-afakt-object:
  defined-in: [../content/docs/knowledge/terms/secret.md]
`
const partOf = "x-afakt-relations:\n  part-of: [../objects/secret.yaml]\n"
const relationship = `type: Relationship
title: Example
${id("t")}x-afakt-relationship-status: draft
${partOf}x-afakt-relationship: {to: ../content/docs/knowledge/terms/project.md, count: one}
`
const action = `type: Call to Action
title: Example
${id("v")}x-afakt-call-to-action-status: draft
${partOf}x-afakt-call-to-action: {who: operator}
`
const attribute = `type: Attribute
title: Name
${id("w")}x-afakt-attribute-status: draft
${partOf}x-afakt-attribute:
  kind: core
  from: {route: GET /api/v1/secrets, fields: [name]}
`
const rules = `type: Rules
title: Example
description: A rule set.
${id("q")}x-afakt-rules-status: approved
x-afakt-scope: This covers changes.
x-afakt-rules:
  example-001:
    level: must
    rule: Name a file.
    reason: Names identify files.
    verification:
      - method: inspection
        shows: Each file has a name.
`
const alarm = `type: Alarm
title: A disk is almost full
description: The disk has little space left.
${id("r")}x-afakt-alarm-status: approved
x-afakt-alarm-level: today
x-afakt-alarm-affects-users: false
x-afakt-alarm-raised-by: server
x-afakt-alarm-ends-when: the disk has enough space again
x-afakt-consequence: No workload starts.
x-afakt-relations:
  detects: [../faults/example.md]
  handled-by: [../alarms/example.md]
`
const event = `type: Event
title: A workload changed
description: Its record has another state.
${id("s")}x-afakt-event-status: approved
x-afakt-event-type: dev.afakt.workload.changed
x-afakt-event-stream: AFAKT_EVENTS
x-afakt-event-sent-when: a change to a workload commits
x-afakt-event-schema: api/events/v1/change.json
x-afakt-relations:
  sent-by: [../systems/server.yaml]
  read-by: [../systems/server.yaml]
`
for (const [source, from, to, want] of [
  [alarm, "", "", undefined],
  [alarm, "  handled-by: [../alarms/example.md]\n", "", /handled-by/],
  [alarm, /approved([\s\S]*) {2}handled-by.*\n/, "draft$1", undefined],
  [alarm, "  detects: [../faults/example.md]\n", "", /x-afakt-alarm-without-fault/],
  [alarm, "  detects: [../faults/example.md]\n", "  suppressed-by: [other.yaml]\n", /x-afakt-alarm-without-fault/],
  [alarm, "x-afakt-relations:\n  detects: [../faults/example.md]", "x-afakt-alarm-without-fault: Nobody has written the page.\nx-afakt-relations:", undefined],
  [alarm, "x-afakt-relations:", "x-afakt-alarm-without-fault: Nobody has written the page.\nx-afakt-relations:", /doesn't need this/],
  [alarm, "level: today", "level: summary", /alarm-level/],
  [alarm, "title: A disk is almost full", `title: ${"a".repeat(61)}`, /title/],
  [event, "", "", undefined],
  [event, "workload.changed", "workload.updated", /event-type/],
  [event, "AFAKT_EVENTS", "AFAKT_EXTERNAL_EVENTS", /event-type/],
  [event, "dev.afakt.workload.changed\nx-afakt-event-stream: AFAKT_EVENTS", "dev.afakt.external.pull.changed\nx-afakt-event-stream: AFAKT_EXTERNAL_EVENTS", undefined],
  [event, "dev.afakt.workload", "dev.afakt.external.pull", /event-type/],
  [event, "  sent-by: [../systems/server.yaml]\n", "", /sent-by/],
  [event, "sent-by: [", "sent-by: [../systems/worker.yaml, ", /sent-by/],
  [event, "  read-by: [../systems/server.yaml]\n", "", /read-by/],
  [event, /approved([\s\S]*)x-afakt-event-schema.*\n([\s\S]*) {2}read-by.*\n/, "draft$1$2", undefined],
  [event, /x-afakt-event-schema.*\n/, "", /event-schema/],
  [requirement, "", "", undefined],
  [requirement, "approved", "stable", /requirement-status/],
  [requirement, /x-afakt-verification:[\s\S]*/, "", /x-afakt-verification/],
  [requirement, "x-afakt-reason", "reason", /x-afakt-reason|reason.*not allowed/],
  [requirement, "x-afakt-reason", "x-afakt-note: a\nx-afakt-reason", /x-afakt-note.*not allowed/],
  [requirement, "    level: whole", "    level: whole\n    zzz: 1", /zzz.*not allowed/],
  [requirement, "  system:", "  if: a disk is full\n  system:", /_event/],
  [requirement, "system: delete", "system: the delete", /system/],
  [requirement, "remove every", "remove it and shall say", /shall/],
  [requirement, "method: test", "method: guess", /method/],
  [requirement, "    level: whole\n", "", /level/],
  ...["model-checking", "review-of-design", "proof"].flatMap(method => [
    [requirement, /$/, `  design:\n    method: ${method}\n    shows: The rules can't leave a file.\n`, undefined],
    [requirement, /    method: test\n.*\n.*\n/, `    method: ${method}\n`, /needs at least one check of the product/],
    [requirement, "method: test", `method: ${method}`, /a check of the design has no level/],
    [requirement, "method: test\n    level: whole", `method: ${method}`, /a check of the design has no platforms/],
  ] as const),
  [requirement, /approved([\s\S]*)    method: test\n.*\n.*\n/, "draft$1    method: model-checking\n", undefined],
  [requirement, "macOS, Linux", "Plan 9", /platforms/],
  [requirement, "../needs/example.yaml", "needs/example", /derived-from/],
  [requirement, "[../needs/example.yaml]", "[]", /derived-from/],
  [requirement, "derived-from", "derived_from", /derived_from.*not allowed/],
  [requirement, "[../needs/example.yaml]", "[a.yaml, a.yaml]", /derived-from/],
  [requirement, "  derived-from", "  part-of: [a.yaml, b.yaml]\n  derived-from", undefined],
  [requirement, "  derived-from", "  superseded-by: [a.yaml]\n  derived-from", /superseded-by/],
  [requirement, "[macOS, Linux]", "[macOS, macOS]", /platforms/],
  [requirement, /x-afakt-id.*\n/, "", /x-afakt-id/],
  [constraint, "", "", undefined],
  [constraint, "allows 103", "must have 103", /fact/],
  [constraint, "imposed-by: macOS", "imposed-by: afakt", /imposed-by/],
  [constraint, /sources:[\s\S]*/, "", /sources/],
  [constraint, /\n {4}title:.*/, "", /title/],
  [constraint, "sources", "x-afakt-relations: {part-of: [a.yaml]}\nsources", /part-of.*not allowed/],
  [constraint, "[macOS]", "[macOS, macOS]", /platforms/],
  [need, "", "", undefined],
  [need, "title: Example", 'title: ""', /title/],
  [need, "x-afakt-need:", "x-afakt-relations: {part-of: [a.yaml]}\nx-afakt-need:", /part-of.*not allowed/],
  [need, "who: operator", "who: director", /who/],
  [need, "stop anything", "be able to stop", /needs-to/],
  [object, "", "", undefined],
  [object, "../content/docs/knowledge/terms/secret.md", "https://example.com", /defined-in/],
  [object, "x-afakt-object:\n", "x-afakt-object:\n  attributes: {}\n", /attributes.*not allowed/],
  [relationship, "", "", undefined],
  [relationship, "count: one", "count: two", /count/],
  [relationship, partOf, "", /x-afakt-relations/],
  [relationship, "secret.yaml]", "secret.yaml, ../objects/server.yaml]", /part-of/],
  [action, "", "", undefined],
  [action, "who: operator", "who: nobody", /who/],
  [action, partOf, "", /x-afakt-relations/],
  [attribute, "", "", undefined],
  [attribute, "kind: core", "kind: other", /kind/],
  [attribute, /\n {2}from: .*/, "", /from/],
  [attribute, partOf, "", /x-afakt-relations/],
  [system, "", "", undefined],
  [system, "title: delete", "title: the delete", /title/],
  [system, "x-afakt-system-status", "x-afakt-relations: {part-of: [a.yaml], derived-from: [a.yaml]}\nx-afakt-system-status", /derived-from.*not allowed/],
  [rules, "", "", undefined],
  [rules, "      - method: inspection", "      - method: test\n        program: //:check\n        shows: The check exits with status zero.\n      - method: inspection", undefined],
  [rules, "level: must", "level: may", /level/],
  [rules, "    reason: Names identify files.\n", "", /reason/],
  [rules, /    verification:[\s\S]*/, "", /verification/],
  [rules, /    verification:[\s\S]*/, "    verification: []", /verification/],
  [rules, "method: inspection", "method: test", /program/],
  [rules, "shows: Each", "program: //:check\n        shows: Each", /program.*not allowed/],
  [rules, "method: inspection", "method: guess", /method/],
  [rules, "method: inspection", "method: test\n        program: bad", /program/],
  ...["Two words.", ".", "The file exists. Another follows.", "The file exists. `x` follows.",
    "The file passes review.", "The file is reviewed."].map(text =>
    [rules, "Each file has a name.", text, /shows/] as const),
  [rules, "example-001:", "Example-1:", /Example-1/],
  [rules, "rule: Name", "text: Name", /text.*not allowed/],
  [rules, /x-afakt-rules-status: approved[\s\S]*/, "x-afakt-rules-status: retired\nx-afakt-scope: Former scope.\nx-afakt-retired-rules: [example-001]\n", undefined],
  [rules, /x-afakt-rules-status: approved[\s\S]*/, "x-afakt-rules-status: retired\nx-afakt-scope: Former scope.\n", /x-afakt-retired-rules/],
  [rules, /x-afakt-rules-status: approved[\s\S]*/, "x-afakt-rules-status: retired\nx-afakt-scope: Former scope.\nx-afakt-retired-rules: []\n", /x-afakt-retired-rules/],
  [rules, "approved", "retired\nx-afakt-retired-rules: [example-002]", /a retired file has no rules in force/],
  [rules, /x-afakt-rules-status: approved[\s\S]*/, "x-afakt-rules-status: retired\nx-afakt-scope: Former scope.\nx-afakt-rules: {}\nx-afakt-retired-rules: [example-001]\n", /a retired file has no rules in force/],
  [rules, /x-afakt-rules-status: approved[\s\S]*/, "x-afakt-rules-status: retired\nx-afakt-scope: Former scope.\nx-afakt-retired-rules: [example-001]\nx-afakt-exceptions: [A former exception.]\n", /a retired file has no exceptions/],
  [rules, /x-afakt-rules-status: approved[\s\S]*/, "x-afakt-rules-status: draft\nx-afakt-scope: This covers changes.\n", /x-afakt-rules/],
  [rules, /x-afakt-rules:[\s\S]*/, "x-afakt-rules: {}\n", /struct\.MinFields\(1\)/],
  [rules, "x-afakt-scope: This covers changes.", "x-afakt-scope: This covers changes.\nx-afakt-retired-rules: [example-002]", undefined],
] as const) {
  const type = parse(source).type
  const changed = source.replace(from, to)
  if (from) assert.notEqual(changed, source)
  if (!want) vet(type, ["yaml:", "-"], changed)
  else assert.throws(() => vet(type, ["yaml:", "-"], changed), want, `${type}: ${from}`)
}

const recordNames = spawnSync(cue, ["export", ...schemas, "-e", "[for name, _ in records {name}]"], { encoding: "utf8" })
if (recordNames.error) throw recordNames.error
assert.equal(recordNames.status, 0, recordNames.stderr)
assert.deepEqual(JSON.parse(recordNames.stdout).sort(), Object.keys(folders).sort())
const samples = {
  alarms: alarm, events: event, requirements: requirement, constraints: constraint, needs: need, systems: system, rules, objects: object, relationships: relationship,
  "calls-to-action": action, attributes: attribute,
}
for (const [folder, source] of Object.entries(samples)) {
  const check = (input: string) => {
    const result = spawnSync(cue, ["vet", "-c", ...schemas, "yaml:", "-", "-d", `records."${folder}"`], { input, encoding: "utf8" })
    if (result.error) throw result.error
    if (result.status !== 0) throw new Error(result.stderr)
  }
  check(source)
  for (const [other, otherSource] of Object.entries(samples)) {
    if (other !== folder) assert.throws(() => check(otherSource), `${folder} accepted ${other}`)
  }
}

const whole = { type: "System", title: "afakt", "x-afakt-id": "1" }
const part = (up: string, title = "tool", key = "2") => ({ type: "System", title, "x-afakt-id": key, "x-afakt-relations": { "part-of": [up] } })
const about = (name: string, link: string, key = "3") => ({ type: "Requirement", "x-afakt-id": key, "x-afakt-ears": { system: name }, "x-afakt-relations": { "derived-from": [link] } })
const pages = (file: string) => ({ "content/threat.md": "Threat", "content/zone.md": "Trust Zone", "content/index.md": "RFC", "requirements/tool/index.md": "RFC" })[file]
const tree = { "systems/afakt.yaml": whole, "systems/tool.yaml": part("afakt.yaml") }
assert.ok(manualPage("afakt llm profile create"))
assert.equal(manualPage("afakt llm profile-create"), undefined)
const links = (file: string, record: object) => objectProblems(file, record, () => undefined)
assert.deepEqual([
  ...links("a.yaml", { "x-afakt-object": { "defined-in": ["gone.md"] } }),
  ...links("b.yaml", { "x-afakt-relationship": { to: "tool.md" } }),
  ...links("c.yaml", { "x-afakt-attribute": { values: { ready: { help: "gone.md#x" } } } }),
  ...links("d.yaml", { "x-afakt-call-to-action": { command: "afakt nothing" } }),
], [
  "a.yaml: no term or system at gone.md",
  "b.yaml: no term or system at tool.md",
  "c.yaml: no page at gone.md#x",
  "d.yaml: no manual page for afakt nothing",
])
const draft = { "x-afakt-call-to-action": { command: "afakt draft" } }
assert.deepEqual(objectProblems("d.yaml", draft, () => undefined, () => "a command that nobody has built"), ["d.yaml: nobody has built afakt draft"])
const piece = (type: string, title = "Name") => ({ type, title, "x-afakt-relations": { "part-of": ["../objects/secret.yaml"] } })
const catalog = new Map<string, Doc>([["objects/secret.yaml", { type: "Object" }], ["attributes/a.yaml", piece("Attribute")], ["attributes/b.yaml", piece("Attribute")]])
assert.deepEqual(partProblems(catalog), [
  "attributes/b.yaml: has the title of attributes/a.yaml",
  "objects/secret.yaml: has no relationship",
  "objects/secret.yaml: has no call to action",
])
for (const [more, want] of [
  [{ "requirements/tool/a.yaml": about("tool", "../../content/threat.md"), "requirements/b.yaml": about("afakt", "../content/threat.md", "4") }, []],
  [{ "systems/saw.yaml": part("tool.yaml", "saw", "4"), "requirements/tool/saw/a.yaml": about("saw", "../../../content/threat.md") }, []],
  [{ "requirements/a.yaml": about("tool", "../content/threat.md") }, [/belongs in requirements\/tool$/]],
  [{ "requirements/tool/a.yaml": about("afakt", "../../content/threat.md") }, [/belongs in requirements$/]],
  [{ "requirements/tool/a.yaml": about("tool", "../../content/index.md") }, []],
  [{ "requirements/tool/a.yaml": about("tool", ".") }, []],
  [{ "requirements/tool/a.yaml": about("tool", "..") }, [/derived-from has no target at \.\.$/]],
  [{ "requirements/tool/a.yaml": about("tool", "https://example.org/spec") }, []],
  [{ "requirements/a.yaml": { ...about("tool", "../content/threat.md"), "x-afakt-relations": { "part-of": ["b.yaml", "c.yaml"] } },
     "requirements/b.yaml": { type: "Requirement", "x-afakt-id": "4" },
     "requirements/c.yaml": { type: "Requirement", "x-afakt-id": "5", "x-afakt-relations": { "part-of": ["a.yaml"] } } },
   [/is part of itself/, /is part of itself/]],
  [{ "systems/afakt.yaml": { ...whole, "x-afakt-relations": { "superseded-by": ["tool.yaml"] } } }, []],
  [{ "systems/afakt.yaml": { ...whole, "x-afakt-relations": { "superseded-by": ["../content/threat.md"] } } }, [/can't point to a Threat/]],
  [{ "requirements/a.yaml": about("hammer", "../content/threat.md") }, [/no system is called "hammer"/]],
  [{ "requirements/a.yaml": about("tool", "../needs/gone.yaml") }, [/derived-from has no target/]],
  [{ "requirements/a.yaml": about("tool", "../content/zone.md") }, [/can't point to a Trust Zone/]],
  [{ "requirements/a.yaml": about("tool", "../content/threat.md", "2") }, [/has the ID of systems\/tool\.yaml/]],
  [{ "systems/afakt.yaml": part("tool.yaml", "afakt", "1") }, [/0 systems/, /is part of itself/, /is part of itself/]],
  [{ "systems/other.yaml": { ...whole, title: "other", "x-afakt-id": "4" } }, [/2 systems/]],
  [{ "systems/other.yaml": part("afakt.yaml", "tool", "4") }, [/same title/]],
] as const) {
  const found = problems(new Map<string, Doc>(Object.entries({ ...tree, ...more })), pages)
  assert.equal(found.length, want.length, found.join("\n"))
  want.forEach((pattern, i) => assert.match(found[i]!, pattern))
}

const sample = parse(rules)
const topic = (name: string, ...links: string[]): [string, Doc] => [`docs/src/rules/engineering/${name}.yaml`, {
  type: "Rules", "x-afakt-id": name, "x-afakt-rules": {}, "x-afakt-relations": { "see-also": links } }]
for (const [topics, want] of [
  [[topic("go", "https://example.org/spec"), topic("go/cli", "../go.yaml")], []],
  [[topic("go", "go/cli.yaml"), topic("go/cli", "../go.yaml")], [/go\.yaml: remove see-also here or in .*go\/cli\.yaml$/]],
  [[topic("go", "go.yaml")], [/go\.yaml: remove see-also/]],
] as const) {
  const found = problems(new Map<string, Doc>(topics), pages)
  assert.equal(found.length, want.length, found.join("\n"))
  want.forEach((pattern, i) => assert.match(found[i]!, pattern))
}
const engineering = "docs/src/rules/engineering/example.yaml"
const design = "docs/src/rules/design/example.yaml"
const retiredTopic: Doc = { type: "Rules", "x-afakt-rules-status": "retired", "x-afakt-retired-rules": ["example-001"] }
assert.deepEqual(ruleProblems(new Map([[engineering, sample]])), [])
assert.deepEqual(ruleProblems(new Map([[engineering, retiredTopic]])), [])
assert.match(ruleProblems(new Map([[engineering.replace("example", "other"), sample]]))[0]!, /needs prefix other-/)
assert.match(ruleProblems(new Map([[engineering.replace("example", "other"), retiredTopic]]))[0]!, /needs prefix other-/)
assert.match(ruleProblems(new Map([[engineering, sample], [design, sample]]))[0]!, /repeated rule ID/)
assert.match(ruleProblems(new Map([[engineering, sample], [design, retiredTopic]]))[0]!, /repeated rule ID/)
assert.match(ruleProblems(new Map([[engineering, { ...sample, "x-afakt-retired-rules": ["example-001"] }]]))[0]!, /repeated rule ID/)
assert.throws(() => parse(rules.replace("  example-001:", "  example-001: {}\n  example-001:")), /keys must be unique/)
for (const text of ["sample-001 -- legacy fixture", "<rule-id> -- <reason>"]) {
  assert.equal(malformedException(`ast-grep-ignore: ${text}`), false)
}
for (const text of ["<other> -- why", "<rule-id>", "<rule-id> --  ", "sample-001",
  "sample-001 --  ", "-- legacy fixture", ""]) {
  assert.equal(malformedException(text ? `// ast-grep-ignore: ${text}` : "// ast-grep-ignore"), true)
}
