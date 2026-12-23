// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Checks the YAML records under docs/src: each file against its type, then the links between them.
import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs"
import { basename, dirname, join, normalize } from "node:path"
import { parse } from "yaml"

const folders = { requirements: "Requirement", constraints: "Constraint", needs: "Need", systems: "System" }
type Doc = Record<string, any>

const cue = join(process.env.RUNFILES_DIR!, process.env.CUE_BIN!)
const schemas = ["definitions", "common", "requirement"].map(name => `docs/cue/${name}.cue`)

function vet(type: string, files: string[], input = "") {
  const result = spawnSync(cue, ["vet", "-c", ...schemas, ...files, "-d", `#${type}`], { input, encoding: "utf8" })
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
  const wholes = systems.filter(([, record]) => !record["x-afakt-relations"])
  if (systems.length && wholes.length !== 1) found.push(`${wholes.length} systems aren't part of another, instead of one`)

  const origins = ["Need", "Constraint", "Requirement", "Threat", "Host Guarantee"]
  const allowed: Record<string, string[]> = { "derived-from": origins, "part-of": ["System"] }
  for (const [file, record] of records) {
    const id = record["x-afakt-id"]
    if (ids.has(id)) found.push(`${file}: has the ID of ${ids.get(id)}`)
    ids.set(id, file)
    const system = record["x-afakt-ears"]?.system
    if (system && !titles.includes(system)) found.push(`${file}: no system is called "${system}"`)
    for (const [relation, links] of Object.entries<string[]>(record["x-afakt-relations"] ?? {})) {
      for (const link of links) {
        const target = normalize(join(dirname(file), link))
        const type = records.get(target)?.type ?? page(target)
        if (!type) found.push(`${file}: ${relation} has no target at ${link}`)
        else if (!allowed[relation]?.includes(type)) found.push(`${file}: ${relation} can't point to a ${type}`)
      }
    }
  }
  for (const [file] of systems) {
    const seen = new Set<string>()
    for (let at: string | undefined = file; at; ) {
      if (seen.has(at)) {
        found.push(`${file}: is part of itself`)
        break
      }
      seen.add(at)
      const up: string | undefined = records.get(at)?.["x-afakt-relations"]?.["part-of"]?.[0]
      at = up && normalize(join(dirname(at), up))
    }
  }
  return found.length ? found : misplaced(records)
}

// Requirements that aren't in the folder of their system, or share a name. Each system has a folder in its parent's, except the whole.
function misplaced(records: Map<string, Doc>) {
  const found: string[] = []
  const folder = (system: string): string => {
    const up = records.get(system)!["x-afakt-relations"]?.["part-of"][0]
    return up ? join(folder(normalize(join(dirname(system), up))), basename(system, ".yaml")) : "."
  }
  const files = [...records.keys()]
  const names = new Map<string, string>()
  for (const [file, record] of records) {
    if (record.type !== "Requirement") continue
    const system = files.find(other => records.get(other)!.type === "System" && records.get(other)!.title === record["x-afakt-ears"].system)!
    const want = join(dirname(dirname(system)), "requirements", folder(system))
    if (dirname(file) !== want) found.push(`${file}: belongs in ${want}`)
    const name = basename(file)
    if (names.has(name)) found.push(`${file}: has the name of ${names.get(name)}`)
    names.set(name, file)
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
  vet(type, files)
  for (const file of files) records.set(file, parse(readFileSync(file, "utf8")))
}
assert.ok(records.size, "No records under docs/src")
const pageType = (file: string) =>
  /\.mdx?$/.test(file) && existsSync(file) ? parse(readFileSync(file, "utf8").split(/^---$/m)[1]!).type : undefined
assert.deepEqual(problems(records, pageType), [])

// The architecture model has each part that names one.
const model = readFileSync("docs/src/content/docs/development/architecture/workspace.dsl", "utf8")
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
for (const [source, from, to, want] of [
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
  [requirement, "macOS, Linux", "Plan 9", /platforms/],
  [requirement, "../needs/example.yaml", "needs/example", /derived-from/],
  [requirement, "[../needs/example.yaml]", "[]", /derived-from/],
  [requirement, "derived-from", "derived_from", /derived_from.*not allowed/],
  [requirement, "[../needs/example.yaml]", "[a.yaml, a.yaml]", /derived-from/],
  [requirement, "  derived-from", "  part-of: [a.yaml]\n  derived-from", /part-of.*not allowed/],
  [requirement, "[macOS, Linux]", "[macOS, macOS]", /platforms/],
  [requirement, /x-afakt-id.*\n/, "", /x-afakt-id/],
  [constraint, "", "", undefined],
  [constraint, "allows 103", "must have 103", /fact/],
  [constraint, "imposed-by: macOS", "imposed-by: afakt", /imposed-by/],
  [constraint, /sources:[\s\S]*/, "", /sources/],
  [constraint, "sources", "x-afakt-relations: {part-of: [a.yaml]}\nsources", /x-afakt-relations.*not allowed/],
  [constraint, "[macOS]", "[macOS, macOS]", /platforms/],
  [need, "", "", undefined],
  [need, "title: Example", 'title: ""', /title/],
  [need, "x-afakt-need:", "x-afakt-relations: {part-of: [a.yaml]}\nx-afakt-need:", /x-afakt-relations.*not allowed/],
  [need, "who: operator", "who: director", /who/],
  [need, "stop anything", "be able to stop", /needs-to/],
  [system, "", "", undefined],
  [system, "title: delete", "title: the delete", /title/],
  [system, "x-afakt-system-status", "x-afakt-relations: {part-of: [a.yaml], derived-from: [a.yaml]}\nx-afakt-system-status", /derived-from.*not allowed/],
] as const) {
  const type = parse(source).type
  const changed = source.replace(from, to)
  if (!want) vet(type, ["yaml:", "-"], source)
  else {
    assert.notEqual(changed, source)
    assert.throws(() => vet(type, ["yaml:", "-"], changed), want, `${type}: ${from}`)
  }
}

const whole = { type: "System", title: "afakt", "x-afakt-id": "1" }
const part = (up: string, title = "tool", key = "2") => ({ type: "System", title, "x-afakt-id": key, "x-afakt-relations": { "part-of": [up] } })
const about = (name: string, link: string, key = "3") => ({ type: "Requirement", "x-afakt-id": key, "x-afakt-ears": { system: name }, "x-afakt-relations": { "derived-from": [link] } })
const pages = (file: string) => ({ "content/threat.md": "Threat", "content/zone.md": "Trust Zone" })[file]
const tree = { "systems/afakt.yaml": whole, "systems/tool.yaml": part("afakt.yaml") }
for (const [more, want] of [
  [{ "requirements/tool/a.yaml": about("tool", "../../content/threat.md"), "requirements/b.yaml": about("afakt", "../content/threat.md", "4") }, []],
  [{ "systems/saw.yaml": part("tool.yaml", "saw", "4"), "requirements/tool/saw/a.yaml": about("saw", "../../../content/threat.md") }, []],
  [{ "requirements/a.yaml": about("tool", "../content/threat.md") }, [/belongs in requirements\/tool$/]],
  [{ "requirements/tool/a.yaml": about("afakt", "../../content/threat.md") }, [/belongs in requirements$/]],
  [{ "requirements/tool/a.yaml": about("tool", "../../content/threat.md"), "requirements/a.yaml": about("afakt", "../content/threat.md", "4") }, [/has the name of requirements\/tool\/a\.yaml/]],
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
