// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Checks what CUE can't see in one page: how the security pages fit together.

import assert from "node:assert/strict"
import { existsSync, readdirSync, readFileSync } from "node:fs"
import { join, posix } from "node:path"
import { parse } from "yaml"

const folder = "knowledge/engineering/security"
const prefixes = {
  "Security Control": "C", "Threat": "R", "Host Guarantee": "G", "Trust Zone": "Z",
  "Trust Boundary": "TB", "Threat Actor": "TA", "Security Assumption": "A", "Asset": "AF",
}
// A page of the first type also links the pages of the second type that name it.
const listsBack = { R: ["C"], G: ["C"], Z: ["TB"], TA: ["R"] }
const kindOf = short => short.replace(/\d+$/, "")

// The frontmatter fields that a page's table and its overview show, by column.
const word = value => value[0].toUpperCase() + value.slice(1)
const columns = {
  "Tested": ["x-afakt-tested", value => ({ none: "No", partial: "In part", automated: "Yes", "real-guest": "Yes, real guest" })[value]],
  "Severity": ["x-afakt-threat-severity", word],
  "Likelihood": ["x-afakt-threat-likelihood", value => `\`${word(value)}\``],
  "Risk": ["x-afakt-threat-risk", word],
  "Priority": ["x-afakt-threat-actor-priority", word],
  "Class": ["x-afakt-asset-class", word],
  "Layers": ["x-afakt-layers", value => value.join(", ")],
  "Taxonomy": ["x-afakt-asi", value => value.join(", ")],
}
const cells = line => line.split("|").slice(1, -1).map(cell => cell.trim())
// The columns of a row that don't show the page's own values.
function wrongCells(header, row, data) {
  const names = cells(header)
  return cells(row).flatMap((cell, i) => {
    const [field, show] = columns[names[i]] ?? []
    return field && data[field] && show(data[field]) !== cell ? [`${names[i]} is ${cell}, and ${field} is ${data[field]}`] : []
  })
}

export function check(files) {
  const problems = []
  const items = new Map()
  const bodies = new Map()
  for (const [path, source] of files) {
    const [, head, body] = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/.exec(source)
    const data = parse(head)
    if (path.startsWith(folder + "/")) bodies.set(path, body)
    if (!Object.hasOwn(prefixes, data.type)) continue
    if (!path.startsWith(folder + "/")) problems.push(`${path}: only pages in ${folder} have the type ${data.type}`)
    items.set(path, { data, short: data["x-afakt-label"], id: data["x-afakt-id"], type: data.type, relations: data["x-afakt-relations"] ?? {} })
  }

  const ids = new Map()
  const numbers = {}
  for (const [path, { short, id }] of items) {
    if (ids.has(id)) problems.push(`${path}: ${ids.get(id)} has the same x-afakt-id`)
    ids.set(id, path)
    ;(numbers[kindOf(short)] ??= []).push(Number(/\d+$/.exec(short)))
  }
  for (const [prefix, list] of Object.entries(numbers)) {
    list.sort((a, b) => a - b).forEach((n, i) => {
      if (n !== i + 1) problems.push(`${prefix}${n}: number the ${prefix} pages from 1, without gaps or repeats`)
    })
  }

  // Pairs of labels, from each page that declares a relation to its target.
  const own = new Map([...items.values()].map(item => [item.short, new Set()]))
  const back = new Map([...own.keys()].map(short => [short, new Set()]))
  for (const [path, { short, type, relations }] of items) {
    for (const [relation, targets] of Object.entries(relations)) for (const target of targets) {
      if (target.startsWith("https://")) continue
      const item = items.get(posix.join(posix.dirname(path), target))
      if (!item) { problems.push(`${path}: ${target} isn't a security page`); continue }
      if (relation === "superseded-by" && item.type !== type) problems.push(`${path}: superseded-by points to a ${item.type}`)
      own.get(short).add(item.short)
      back.get(item.short).add(short)
    }
  }

  for (const [path, body] of bodies) {
    const linksIn = text => [...text.matchAll(/\[([A-Z]+\d+)\]\(([^)]+)\)/g)].flatMap(([, short, target]) => {
      const item = items.get(posix.join(posix.dirname(path), target))
      if (item?.short === short) return [short]
      problems.push(`${path}: ${short} links to ${target}, which is ${item?.short ?? "another kind of page"}`)
      return []
    })
    const linked = new Set(linksIn(body))
    const self = items.get(path)?.short
    const prose = body.replace(/^#.*$/gm, "").replace(/```[\s\S]*?```|`[^`]*`|\[[^\]]*\]\([^)]*\)/g, "")
    for (const [mention] of prose.matchAll(/\b[A-Z]+\d+\b/g)) {
      if (own.has(mention) && mention !== self) problems.push(`${path}: link ${mention} to its page`)
    }
    if (self) {
      const wanted = [...own.get(self), ...[...back.get(self)].filter(s => listsBack[kindOf(self)]?.includes(kindOf(s)))]
      for (const short of wanted) if (!linked.has(short)) problems.push(`${path}: link ${short}, which it's related to`)
    }

    // The table at the top of a page shows its frontmatter.
    const top = /^(\|.*\|)\n\| ---.*\n(\|.*\|)$/m.exec(body)
    if (self && top) for (const wrong of wrongCells(top[1], top[2], items.get(path).data)) problems.push(`${path}: ${wrong}`)

    // An overview has one row for each page in its folder, and each row matches the frontmatter.
    if (!path.endsWith("/index.md")) continue
    const here = [...items].filter(([p]) => posix.dirname(p) === posix.dirname(path)).map(([, item]) => item.short)
    const rows = new Map([...body.matchAll(/^\| \[([A-Z]+\d+)\]\([^)]*\) \|(.*)$/gm)].map(([, short, rest]) => [short, new Set(linksIn(rest))]))
    for (const short of here) if (!rows.has(short)) problems.push(`${path}: add a row for ${short}`)
    for (const [table] of body.matchAll(/^\|.*\|$(?:\n\|.*\|$)*/gm)) {
      const [header, , ...lines] = table.split("\n")
      for (const line of lines) {
        const [, short, target] = /^\| \[([A-Z]+\d+)\]\(([^)]*)\)/.exec(line) ?? []
        const item = target && items.get(posix.join(posix.dirname(path), target))
        if (item) for (const wrong of wrongCells(header, line, item.data)) problems.push(`${path}: in the row for ${short}, ${wrong}`)
      }
    }
    const shown = new Set([...rows.values()].flatMap(row => [...row].map(kindOf)))
    for (const [short, row] of rows) {
      if (!own.has(short)) continue
      const related = new Set([...own.get(short), ...back.get(short)])
      for (const other of row) if (!related.has(other)) problems.push(`${path}: the row for ${short} names ${other}, and their pages don't`)
      for (const other of related) {
        if (shown.has(kindOf(other)) && !row.has(other)) problems.push(`${path}: the row for ${short} leaves out ${other}`)
      }
    }
  }
  return problems
}

// The supervisor runs a package by default (`except`) or selects named tests
// (`only`). The driver names its evidence. Disabled workflow steps and comments
// supply no evidence.
const guestWorkflow = ".github/workflows/vz.yml"
const supervisor = "images/vm-base/supervisor-test.sh"
const driver = "images/vm-base/driver-test.sh"
const enabled = ({ if: condition }) => !/^(?:\$\{\{)?\s*false\s*(?:\}\})?$/.test(condition)
const uncommented = shell => shell.replace(/(^|\s)#.*$/gm, "$1")
function guestTests(read) {
  const { jobs = {} } = parse(read(guestWorkflow) ?? "") ?? {}
  const steps = Object.values(jobs).filter(enabled).flatMap(job => job.steps ?? []).filter(enabled)
    .map(step => uncommented(step.run ?? "")).join("\n")
  const runs = [supervisor, driver].filter(script => new RegExp(`^\\s*bash ${literal(script)} `, "m").test(steps))
    .flatMap(script => [...uncommented(read(script) ?? "").matchAll(/^run (\S+) \S+((?:.*\\\n)*.*)$/gm)]
      .map(([, dir, rest]) => {
        if (script === driver) return { dir, mode: "only", names: rest.match(/\bTest\w+/g) ?? [] }
        const [mode, ...names] = rest.replace(/\\\n/g, " ").trim().split(/\s+/)
        return { dir, mode, names }
      }))
  return (dir, name) => runs.some(run => run.dir === dir && (
    run.mode === "except" && !run.names.includes(name) || run.mode === "only" && run.names.includes(name)))
}
// The requirements of one control: the code and tests exist, the page shows them, and `x-afakt-tested` follows from them.
export function checkControl(path, source, read) {
  const [, head, body] = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/.exec(source)
  const data = parse(head)
  const problems = []
  const missing = file => problems.push(`${path}: ${file} doesn't exist, or docs/BUILD.bazel doesn't give it to this test`)
  const declared = (file, name) => {
    const code = read(file)
    if (code === undefined) return missing(file)
    const top = new RegExp(`^(?:func (?:\\([^)]*\\) )?|type |var |const |\\t)${name}\\b(?!\\.)`, "m")
    if (!top.test(code)) problems.push(`${path}: ${file} doesn't declare ${name}`)
  }
  for (const { file, names } of data["x-afakt-code"]) {
    if (read(file) === undefined) missing(file)
    else for (const name of names ?? []) declared(file, name)
  }

  const requirements = data["x-afakt-requirements"]
  // A test with a real guest counts only if CI runs it.
  const inCI = guestTests(read)
  for (const { evidence } of requirements) {
    for (const { test, shows } of evidence) {
      const [file, name] = test.split("#")
      if (shows === "real-guest" && !inCI(posix.dirname(file), name)) problems.push(`${path}: ${guestWorkflow} doesn't run ${name} of ${file} with a real guest`)
    }
  }
  if (new Set(requirements.map(({ id }) => id)).size < requirements.length) problems.push(`${path}: two requirements have the same id`)
  const rows = requirements.map(({ text, evidence }) => {
    const tests = evidence.map(({ test }) => test.split("#"))
    for (const [file, name] of tests) declared(file, name)
    return `| ${text} | ${tests.map(([, name]) => `\`${name}\``).join(", ") || "None"} |`
  })
  for (const row of rows) if (!body.includes(`${row}\n`)) problems.push(`${path}: add the row "${row}"`)

  const met = requirements.filter(({ evidence }) => evidence.length)
  const real = met.filter(({ evidence }) => evidence.some(({ shows }) => shows === "real-guest"))
  const tested = !met.length ? "none" : met.length < requirements.length ? "partial" : real.length < met.length ? "automated" : "real-guest"
  if (data["x-afakt-tested"] !== tested) problems.push(`${path}: x-afakt-tested is ${data["x-afakt-tested"]}, and the evidence says ${tested}`)
  return problems
}

const value = /\b(?:\d[\d,.]*[ -](?:random )?(?:[KMGT]i?B|ms|(?:byte|second|minute|hour|day|processor|request|event|connection)s?)|(?:an?|one|two|three|four|five|six|ten)[ -](?:second|minute|hour|day)s?)\b/gi
const literal = text => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(/\s+/g, "\\s+")
// The values of one page: the code sets each of them, and the page shows no other.
export function checkValues(path, source, read) {
  const [, head, body] = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/.exec(source)
  const { description = "", "x-afakt-values": listed = [] } = parse(head)
  const problems = []
  const texts = new Set()
  for (const { text, file, code } of listed) {
    const lines = read(file)
    if (lines === undefined) problems.push(`${path}: ${file} doesn't exist, or docs/BUILD.bazel doesn't give it to this test`)
    else if (!new RegExp(`(?<![\\w.])${literal(code)}(?![\\w.]| *[-+*/<])`).test(lines.replace(/\/\/.*$/gm, ""))) problems.push(`${path}: ${file} no longer has "${code}", so check the value "${text}"`)
    if (!body.toLowerCase().includes(text.toLowerCase())) problems.push(`${path}: the page doesn't show the value "${text}"`)
    texts.add(text.toLowerCase())
  }
  for (const [shown] of `${description}\n${body}`.matchAll(value)) {
    if (!texts.has(shown.toLowerCase().replace("-", " "))) problems.push(`${path}: add "${shown}" to x-afakt-values with the code that sets it, or take it off the page`)
  }
  return problems
}

const root = "docs/src/content/docs"
const files = new Map(readdirSync(root, { recursive: true })
  .filter(name => /\.mdx?$/.test(name))
  .map(name => [name, readFileSync(join(root, name), "utf8")]))
assert.deepEqual(check(files), [])
const readCode = file => existsSync(file) ? readFileSync(file, "utf8") : undefined
assert.deepEqual([...files].filter(([path]) => path.startsWith(`${folder}/controls/`) && !path.endsWith("/index.md")).flatMap(([path, source]) => checkControl(path, source, readCode)), [])
assert.deepEqual([...files].filter(([path]) => path.startsWith(`${folder}/`)).flatMap(([path, source]) => checkValues(path, source, readCode)), [])

// Each broken copy of two related pages and their overviews gives its own message.
const item = (type, short, id, relations, body) => `---\ntype: ${type}\nx-afakt-id: ${id}\nx-afakt-label: ${short}\n${relations}---\n${body}\n`
const control = `${folder}/controls/limit.md`
const threat = `${folder}/threats/takeover.md`
const overview = `${folder}/threats/index.md`
const good = new Map([
  [control, item("Security Control", "C1", "a", "x-afakt-relations:\n  mitigates: [../threats/takeover.md]\n", "Mitigates [R1](../threats/takeover.md).")],
  [threat, item("Threat", "R1", "b", "x-afakt-threat-risk: high\nx-afakt-asi: [T4, T3]\n", "| Risk | Taxonomy |\n| --- | --- |\n| High | T4, T3 |\n\nSee [C1](../controls/limit.md).")],
  [overview, "---\ntype: Threat Model\n---\n| ID | Threat | Risk | Controls |\n| --- | --- | --- | --- |\n| [R1](takeover.md) | Takeover | High | [C1](../controls/limit.md) |\n"],
])
assert.deepEqual(check(good), [])
assert.deepEqual(check(new Map(good).set(control, good.get(control).replace("takeover.md]", "takeover.md, https://www.cve.org/CVERecord?id=CVE-2024-1234]"))), [])
const broken = (path, from, to) => {
  const source = good.get(path)
  assert.ok(source.includes(from))
  return check(new Map(good).set(path, source.replace(from, to))).join("\n")
}
assert.match(broken(threat, "x-afakt-id: b", "x-afakt-id: a"), /has the same x-afakt-id/)
assert.match(broken(threat, "label: R1", "label: R2"), /R2: number the R pages from 1/)
assert.match(broken(control, "mitigates: [../threats/takeover.md]", "mitigates: [gone.md]"), /gone\.md isn't a security page/)
assert.match(broken(threat, "[C1](../controls/limit.md)", "C1"), /takeover\.md: link C1 to its page/)
assert.match(broken(threat, "See [C1](../controls/limit.md).", ""), /takeover\.md: link C1, which it's related to/)
assert.match(broken(control, "[R1]", "[C1]"), /C1 links to .*, which is R1/)
assert.match(broken(overview, "[C1](../controls/limit.md)", "None [R1](takeover.md)"), /the row for R1 names R1/)
assert.match(broken(overview, "High", "Low"), /in the row for R1, Risk is Low/)
assert.match(broken(threat, "| High |", "| Low |"), /takeover\.md: Risk is Low/)
assert.match(broken(threat, "| T4, T3 |", "| T4 |"), /takeover\.md: Taxonomy is T4, and/)
assert.match(broken(overview, "| [R1](takeover.md) | Takeover | High | [C1](../controls/limit.md) |", ""), /add a row for R1/)
assert.match(check(new Map(good).set("other/page.md", good.get(threat).replace("R1", "R2"))).join("\n"), /only pages in knowledge\/engineering\/security/)

// A control with one tested requirement and one gap.
const tested = `---
x-afakt-tested: partial
x-afakt-code:
  - {file: a.go, names: [accept, limit]}
x-afakt-requirements:
  - {id: closes, text: It closes., evidence: [{test: a/a_test.go#TestAccept, shows: stand-in}]}
  - {id: waits, text: It waits., evidence: []}
---
| It closes. | \`TestAccept\` |
| It waits. | None |
`
const workflow = `jobs:
  boot:
    steps:
      - name: Boot
        run: |
          bash ${driver} "$b"
`
const code = { [guestWorkflow]: workflow, [driver]: "run a \"$b\" TestOther \\\n  TestAccept\n", "a.go": "const (\n\tlimit = 1\n)\n\nfunc accept() {}\n", "a/a_test.go": "func TestAccept(t *testing.T) {}\n" }
const control1 = (from = "", to = "", sources = code) => {
  assert.ok(tested.includes(from))
  return checkControl("c.md", tested.replace(from, to), file => sources[file]).join("\n")
}
assert.equal(control1(), "")
assert.match(control1("", "", { ...code, "a.go": "func accepted() { accept() }\nconst limit = 1\n" }), /a\.go doesn't declare accept/)
assert.match(control1("", "", { ...code, "a/a_test.go": "// TestAccept is gone.\n" }), /a_test\.go doesn't declare TestAccept/)
assert.equal(control1("shows: stand-in", "shows: real-guest"), "")
for (const other of [
  { [driver]: "# TestAccept\nrun a \"$b\" TestOther\n" }, // not named
  { [driver]: "run a \"$b\" TestOther # TestAccept\n" }, // only in a comment
  { [driver]: "run a \"$b\" TestOther \\\n  # TestAccept\n" },
  { [driver]: "run b \"$b\" TestAccept\n" }, // the test of another folder
  { [guestWorkflow]: workflow.replace("bash", "# bash") }, // a script that CI doesn't run
  { [guestWorkflow]: workflow.replace("- name: Boot", "- if: false") },
  { [guestWorkflow]: workflow.replace("- name: Boot", "- if: ${{ false }}") },
  { [guestWorkflow]: workflow.replace("    steps:", "    if: false\n    steps:") },
]) assert.match(control1("shows: stand-in", "shows: real-guest", { ...code, ...other }), /doesn't run TestAccept/)
const supervisorWorkflow = workflow.replace(driver, supervisor)
const defaultRun = 'run a "$b" except TestOther'
const supervisorEvidence = (script, activated = supervisorWorkflow) => control1("shows: stand-in", "shows: real-guest", {
  ...code, [guestWorkflow]: activated, [supervisor]: script,
})
assert.equal(supervisorEvidence(defaultRun), "")
assert.equal(supervisorEvidence(`${defaultRun} # TestAccept`), "")
assert.equal(supervisorEvidence('run a "$b" only TestAccept'), "")
for (const script of [
  'run a "$b" except TestOther \\\n  TestAccept',
  'run a "$b" only TestOther',
  'run a "$b" exept TestAccept',
  'run b "$b" except',
  `# ${defaultRun}`,
]) assert.match(supervisorEvidence(script), /doesn't run TestAccept/)
assert.match(supervisorEvidence(defaultRun, supervisorWorkflow.replace("- name: Boot", "- if: false")), /doesn't run TestAccept/)
assert.match(control1("a.go", "b.go"), /b\.go doesn't exist/)
assert.match(control1("| It waits. | None |", ""), /add the row "\| It waits\. \| None \|"/)
assert.match(control1("id: waits", "id: closes"), /same id/)
assert.match(control1("tested: partial", "tested: automated"), /is automated, and the evidence says partial/)

// A page with one value, and the constant behind it.
const size = "---\nx-afakt-values:\n  - {text: 6 GiB, file: a.go, code: memory = 6 << 30}\n---\nEach has 6 GiB.\n"
const values = (page, go) => checkValues("c.md", page, file => ({ "a.go": go })[file]).join("\n")
assert.equal(values(size, "const (\n\tmemory   = 6 << 30 // For a guest.\n)\n"), "")
assert.match(values(size, "const memory = 8 << 30\n"), /no longer has "memory = 6 << 30"/)
assert.match(values(size, "const memory = 6 << 30 * 2\n"), /no longer has/)
assert.match(values(size, "// memory = 6 << 30\n"), /no longer has/)
assert.match(values(size.replace("a.go", "b.go"), ""), /b\.go doesn't exist/)
assert.match(values(size.replace("has 6 GiB", "is big"), "const memory = 6 << 30\n"), /doesn't show the value "6 GiB"/)
assert.match(values(size.replace("6 GiB.\n", "6 GiB, for one hour.\n"), "const memory = 6 << 30\n"), /add "one hour" to x-afakt-values/)
assert.match(values(size.replace("6 GiB.\n", "6 GiB, for a 5-second boot.\n"), "const memory = 6 << 30\n"), /add "5-second"/)
assert.match(values(size.replace("---\n", "---\ndescription: It ends after a minute.\n"), "const memory = 6 << 30\n"), /add "a minute"/)
