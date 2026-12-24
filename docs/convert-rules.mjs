// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Moves the Markdown standards to docs/src/rules, and proves that no rule gets lost on the way.
// The change that converts the last standard deletes this file and its test.
//   bazelisk run //docs:convert_rules -- convert TOPIC... | check | relate

import { execFileSync } from "node:child_process"
import { randomBytes } from "node:crypto"
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { basename, posix } from "node:path"
import gfm from "remark-gfm"
import remark from "remark-parse"
import { unified } from "unified"
import { Document, parse, parseDocument, stringify } from "yaml"

// The last commit of main where every standard was a Markdown page.
const BASE_COMMIT = "ec402d3b30660c11d6a9dbd4d7bcb32a1e324d96"

// Differences from the old rules that a pull request explained: ID, field, old value, new value, and why.
// `check` prints the values to put here. A changed row that came from main names its commit as the reason.
const AUTHORIZED = [
  ["shell-003", "rule", "Pass `shellcheck` with `-o check-extra-masked-returns`, and explain each `shellcheck disable` comment.", "Pass `shellcheck` with `-o check-extra-masked-returns`.", "split into shell-009"],
  ["shell-009", "added", "", "Explain each `shellcheck disable` comment.", "split from shell-003"],
  ["shell-005", "rule", "Follow the [temporary file standard](docs/src/rules/engineering/temporary-files.yaml) and remove scratch files on exit.", "Remove scratch files on exit.", "temporary-files-001 has the other demand"],
  ["shell-005", "reason", "Scripts respect the caller’s scratch directory.", "Leftover scratch files fill the temporary directory and can leave stale data behind. For how to create them, see `temporary-files-001` in [Temporary files](docs/src/rules/engineering/temporary-files.yaml).", "gives the reason for the demand that stays"],
  ["standards-001", "rule", "Use the six section headings on this page in the same order.", "Use the six standard section headings (Purpose, Scope, Rules, How it's checked, Exceptions, Related) in the same order on any Markdown standard page.", "the page with the headings is gone"],
  ["standards-001", "check", "review", "", "programs judge the whole rule"],
  ["standards-002", "rule", "Assign each rule a unique ID in the form `<standard-id>-NNN`, where `NNN` is a three-digit number.", "Assign each rule a unique ID in the form `<topic>-NNN`, where `<topic>` is the file's path below its area with hyphens and `NNN` is a three-digit number.", "a rules file has no standard ID"],
  ["standards-002", "check", "review", "", "programs judge the whole rule"],
  ["standards-003", "check", "@afakt_rules//docs:pytest_test", "", "it tests the checker on samples, and standards_docs_test runs the checker on the pages"],
  ["standards-005", "check", "review", "", "programs judge the whole rule"],
  ["standards-007", "rule", "Identify the check or review that verifies each rule in its `enforced_by` field.", "Identify how each rule is verified in its `verification` list: cite the program that checks it, or state what a reviewer inspects.", "a rules file has a verification list"],
  ["standards-007", "check", "@afakt_rules//docs:pytest_test", "", "it tests the checker on samples, and standards_docs_test runs the checker on the pages"],
  ["standards-008", "check", "@afakt_rules//docs:pytest_test", "", "it tests the checker on samples, and standards_docs_test runs the checker on the pages"],
  ["standards-009", "added", "", "Split a rule that needs both a program and an inspection, unless the two judge one demand.", "the operator's decision that one way to verify a rule is the norm"],
]

const { dirname, join, relative } = posix
const KNOWLEDGE = "docs/src/content/docs/knowledge"
const FOLDERS = ["engineering", "design"].map(area => `${KNOWLEDGE}/${area}/rules`)
const BLOB = "https://github.com/tbhb-dev/afakt/blob/main/"
const COLUMNS = "id,level,rule,reason,enforced_by"
const HEADINGS = ["#purpose", "#scope", "#rules", "#how-its-checked", "#exceptions", "#related"]
const parser = unified().use(remark).use(gfm)

/** The rules file that replaces a standards page. Any other path has none. */
export function destination(path) {
  const [, area, topic] = /^docs\/src\/content\/docs\/knowledge\/(engineering|design)\/rules\/(.+?)(?:\/index)?\.md$/.exec(path) ?? []
  return topic && topic !== "index" ? `docs/src/rules/${area}/${topic}.yaml` : undefined
}

/** The guide for what a rules file has no place for, in the same area. */
function guide(yaml) {
  const [, , , area, ...topic] = yaml.split("/")
  return `${KNOWLEDGE}/${area}/guides/${topic.join("-").replace(/yaml$/, "md")}`
}

/** What a link in the file `from` leads to: a repository path and the rest of the link. Links to other sites have none. */
function resolve(url, from) {
  const local = url.startsWith(BLOB) ? url.slice(BLOB.length) : url
  if (/^(\/|\w+:)/.test(local)) return undefined
  const [, file, query, hash] = /^([^?#]*)(\?[^#]*)?(#.*)?$/.exec(local)
  return { path: local !== url ? file : file ? join(dirname(from), file) : from, query: query ?? "", hash: hash ?? "" }
}

/** The same link after the conversion of every page: rules are in the rules file, and other sections are in the guide. */
export function target(url, from) {
  const to = resolve(url, from)
  if (!to) return url
  const yaml = destination(to.path)
  if (!yaml) return to.path + to.query + to.hash
  return !to.hash || HEADINGS.includes(to.hash) ? yaml + to.query : guide(yaml) + to.query + to.hash
}

// Code comes first, so that a link inside it stays an example.
const LINK = /(`+)(?!`)[\s\S]*?(?<!`)\1(?!`)|(\]\()([^)\s]+)/g
const links = text => [...text.matchAll(LINK)].flatMap(match => match[3] ?? [])

/** The text with its links rewritten for its new place `to`, and for the pages that `gone` names. */
export function relink(text, from, to, gone) {
  return text.replace(LINK, (all, _code, open, url) => {
    const old = url && resolve(url, from)
    if (!old || (from === to && !gone.has(old.path))) return all
    const path = gone.has(old.path) ? target(url, from) : old.path + old.query + old.hash
    return open + (url.startsWith(BLOB) ? BLOB + path : relative(dirname(to), path))
  })
}

/** A rule's text with each link resolved, so that a text compares equal at its old and new place. */
export function canonical(text, from) {
  const show = node => {
    const inner = () => node.children.map(show).join("")
    if (node.type === "link") return `[${inner()}](${target(node.url, from)})`
    if (node.type === "root" || node.type === "paragraph") return inner()
    return node.type === "text" ? node.value : text.slice(node.position.start.offset, node.position.end.offset)
  }
  return show(parser.parse(text))
}

/** A standards page in parts: its fields, the nodes of each section, its HTML comments, and the cells of each rule. */
function standard(text, path) {
  const [head, front] = /^---\n([\s\S]*?)\n---\n/.exec(text)
  const body = text.slice(head.length)
  const raw = nodes => nodes.length ? body.slice(nodes[0].position.start.offset, nodes.at(-1).position.end.offset) : ""
  const sections = {}
  const comments = []
  let name = "Preface"
  for (const node of parser.parse(body).children) {
    if (node.type === "heading" && node.depth === 2) name = raw(node.children)
    else if (node.type === "html") comments.push(raw([node]))
    else if (node.depth !== 1) (sections[name] ??= []).push(node)
  }
  const cells = row => row.children.map(cell => raw(cell.children).replaceAll("\\|", "|"))
  const isRules = node => node.type === "table" && cells(node.children[0]).join().replaceAll("`", "").toLowerCase() === COLUMNS
  const tables = (sections.Rules ?? []).filter(isRules)
  if (tables.length !== 1) throw new Error(`${path}: expected one table of rules, not ${tables.length}`)
  const rules = tables[0].children.slice(1).map(cells).map(([id, level, rule, reason, check]) =>
    ({ id: id.replaceAll("`", ""), level: level.replaceAll("`", ""), rule, reason, check }))
  if (new Set(rules.map(({ id }) => id)).size < rules.length) throw new Error(`${path}: repeats a rule ID`)
  const [, list = ""] = /Retired IDs \(never reused\)([\s\S]*?)(?:\n#|$)/.exec(raw(sections.Rules)) ?? []
  const startsRetired = node => /^\W*Retired IDs/.test(raw([node]))
  const isRetired = (node, i, nodes) => startsRetired(node) || (i > 0 && startsRetired(nodes[i - 1]) && raw([node]) === "None.")
  sections.Rules = sections.Rules.filter((node, i, nodes) => !isRules(node) && !isRetired(node, i, nodes))
  return { fields: parse(front), sections, comments, rules, retired: list.match(/[a-z][a-z0-9-]*-\d{3}/g) ?? [], raw }
}

/** Each check in an `enforced_by` cell: a program, a link, `review`, or words that name something else. */
function oldChecks(cell, from) {
  const urls = links(cell).map(url => target(url, from))
  const rest = cell.replace(/\[([^\]]*)\]\([^)]*\)/g, (_, label) => label.includes("`") ? label : "").replace(/\([^)]*\)/g, "")
  return [...urls, ...rest.split(/,?\s+and\s+|,\s+/).map(words => words.trim()).filter(Boolean).flatMap(words =>
    /review/i.test(words) ? "review" : words.match(/(?<=`)[^`]+(?=`(?:[^`]*`[^`]*`)*[^`]*$)/g) ?? words)]
}

/** The rules of a page or a rules file by ID, in one form for both. */
function rows(text, path) {
  const row = ({ level, rule, reason }, checks) =>
    ({ level, rule: canonical(rule, path), reason: canonical(reason, path), checks: [...new Set(checks)] })
  const gone = ids => ids.map(id => [id, { level: "retired" }])
  if (path.endsWith(".md")) {
    const { rules, retired } = standard(text, path)
    return new Map([...rules.map(rule => [rule.id, row(rule, oldChecks(rule.check, path))]), ...gone(retired)])
  }
  const data = parse(text)
  return new Map([...Object.entries(data["x-afakt-rules"]).map(([id, rule]) => [id, row(rule, rule.verification.flatMap(
    ({ method, program, shows }) => [method === "test" ? program : "review", ...links(shows).map(url => target(url, path))]))]),
  ...gone(data["x-afakt-retired-rules"] ?? [])])
}

/** Every difference between the old pages and what's there now, as ID, field, old value and new value. */
export function compare(before, after) {
  const byTopic = files => new Map([...files].map(([path, text]) => [destination(path) ?? path, rows(text, path)]))
  const [old, now] = [byTopic(before), byTopic(after)]
  const found = []
  for (const topic of new Set([...old.keys(), ...now.keys()])) {
    const [was, is] = [old.get(topic), now.get(topic)]
    if (!was || !is) {
      found.push([topic, is ? "unexpected topic" : "missing topic", "", ""])
      continue
    }
    for (const id of new Set([...was.keys(), ...is.keys()])) {
      const [a, b] = [was.get(id), is.get(id)]
      if (!a || !b) found.push([id, a ? "missing" : "added", a?.rule ?? "", b?.rule ?? ""])
      else if (a.level === "retired" || b.level === "retired") {
        if (a.level !== b.level) found.push([id, "level", a.level, b.level])
      } else {
        for (const field of ["level", "rule", "reason"]) if (a[field] !== b[field]) found.push([id, field, a[field], b[field]])
        for (const check of a.checks) {
          if (!b.checks.some(name => name === check || name.endsWith(`:${check}`))) found.push([id, "check", check, ""])
        }
      }
    }
  }
  return { found, topics: old.size, rules: [...old.values()].reduce((sum, topic) => sum + topic.size, 0) }
}

const SMALL = new Set("a an the each every has is of that with and for to in on".split(" "))
const stems = text => new Set((text.toLowerCase().match(/[a-z0-9]{2,}/g) ?? []).filter(word => !SMALL.has(word)).map(word => word.slice(0, 6)))

const git = (...args) => execFileSync("git", args, { encoding: "utf8", maxBuffer: 64 << 20 })
const read = path => readFileSync(path, "utf8")
const isStandard = text => /^---\n(?:.*\n)*?type: Standard\n/.test(text)

/** Every file that can link to a rule. */
function tree() {
  const files = git("ls-files", "-co", "--exclude-standard", "--", "docs/src", "rules", "AGENTS.md", "README.md", "SECURITY.md")
  return new Map([...new Set(files.split("\n"))].filter(path => /\.(mdx?|yaml)$/.test(path) && existsSync(path)).map(path => [path, read(path)]))
}

/** The last version of a page as Markdown. */
function latest(path) {
  if (existsSync(path)) return read(path)
  const deleted = git("log", "-1", "--first-parent", "--diff-filter=D", "--format=%H", "--", path).trim()
  return git("show", `${deleted ? `${deleted}^` : "HEAD"}:${path}`)
}

/** Each standard as it was at the base commit, and each later one as it last was. */
function sources(files) {
  const base = git("ls-tree", "-r", "--name-only", BASE_COMMIT, "--", ...FOLDERS).split("\n")
  const later = git("log", "--first-parent", "--no-renames", "--diff-filter=A", "--format=", "--name-only", `${BASE_COMMIT}..HEAD`, "--", ...FOLDERS).split("\n")
  return new Map([...new Set([...base, ...later, ...files.keys()])].filter(destination)
    .map(path => [path, base.includes(path) ? git("show", `${BASE_COMMIT}:${path}`) : latest(path)]).filter(([, text]) => isStandard(text)))
}

function check() {
  const files = tree()
  const pages = [...files].filter(([path, text]) => destination(path) && isStandard(text))
  const topics = [...files].filter(([path]) => /^docs\/src\/rules\/.+\.yaml$/.test(path))
  const problems = [...pages.filter(([path]) => files.has(destination(path))).map(([path]) => `${path}: is still there beside its rules file`)]
  const { found, topics: count, rules } = compare(sources(files), new Map([...pages, ...topics]))
  for (const difference of found) {
    const entry = AUTHORIZED.find(known => difference.every((value, i) => value === known[i]))
    if (entry) console.log(`authorized: ${entry[0]} ${entry[1]}${entry[1] === "check" ? ` ${entry[2]}` : ""}: ${entry[4]}`)
    else problems.push(`not authorized: ${JSON.stringify(difference)}`)
  }
  for (const [path, text] of topics) {
    if (/^\s*# was:/m.test(text)) problems.push(`${path}: still has a "# was:" comment`)
    for (const [id, { rule, verification }] of Object.entries(parse(text)["x-afakt-rules"])) {
      for (const { method, shows } of verification) {
        const words = [...stems(shows)]
        const same = words.filter(word => stems(rule).has(word)).length / words.length
        if (method === "inspection" && same >= 0.7) console.log(`advice: ${id} shares ${Math.round(same * 100)}% of its words with the rule: ${shows}`)
      }
    }
  }
  for (const [path, text] of files) {
    for (const url of links(text)) {
      const to = resolve(url, path)?.path ?? ""
      if (destination(to) && !files.has(to)) problems.push(`${path}: links to ${to}, which moved to ${destination(to)}`)
    }
  }
  for (const folder of FOLDERS) {
    if (pages.some(([path]) => path.startsWith(folder))) continue
    if (existsSync(`${folder}/BUILD.bazel`)) problems.push(`${folder}/BUILD.bazel: delete it, because the folder has no standards`)
    if (read("docs/BUILD.bazel").includes(`//${folder}:`)) problems.push(`docs/BUILD.bazel: still names //${folder}`)
  }
  console.log(`Compared ${count} topics and ${rules} rules. ${problems.length} problems.\n${problems.join("\n")}
Before you merge a conversion: merge the current main. Keep both sides' AUTHORIZED entries and both sides' removals from
.vale/alerts.txt. Fix the links in the files that main converted. Delete a standards package that has no pages left. Then run
this check again, with //docs:records_test, //docs:links_test, //docs:sidebar_test, //docs:rules_page_test and //:vale_test.`)
  process.exitCode = problems.length ? 1 : 0
}

/** A new `x-afakt-id`: a UUIDv7 in base 32. */
function newId() {
  const random = BigInt(`0x${randomBytes(10).toString("hex")}`)
  let value = BigInt(Date.now()) << 80n | 7n << 76n | (random >> 4n & 0xfffn) << 64n | 2n << 62n | random >> 18n
  let id = ""
  for (let i = 0; i < 26; i++, value >>= 5n) id = "0123456789abcdefghjkmnpqrstvwxyz"[Number(value & 31n)] + id
  return id
}

const now = `${new Date().toISOString().slice(0, 19)}Z`
const redate = text => text.replace(/^---\n[\s\S]*?\n---\n/, front => /^updated:/m.test(front)
  ? front.replace(/^updated:.*$/m, `updated: "${now.slice(0, 10)}"`)
  : front.replace(/^(generated:\n(?: .*\n)*? {2}at:).*$/m, (_, start) => `${start} "${now}"`))

/** What a standards page becomes: its rules file, a guide if it needs one, and the text that has no place yet. */
export function split(text, path, gone) {
  const { fields, sections, comments, rules, retired, raw } = standard(text, path)
  const yaml = destination(path)
  const line = nodes => relink(raw(nodes).replace(/\s*\n\s*/g, " "), path, yaml, gone)
  // A scope's list or table goes to the guide, with the sentence before it and everything after it.
  const cut = sections.Scope.findIndex(node => node.type !== "paragraph" || raw([node]).endsWith(":"))
  const breakdown = sections.Scope.splice(cut < 0 ? Infinity : cut)
  const exceptions = sections.Exceptions.flatMap(node => node.type === "list" ? node.children.map(item => line(item.children)) : line([node]))
    .filter(text => !/^(Otherwise )?this standard has no exceptions\.$|^No other exceptions apply\.$/i.test(text))
  const rest = Object.entries({ Preface: sections.Preface, Scope: breakdown, Rules: sections.Rules, "How it's checked": sections["How it's checked"] })
    .filter(([, nodes]) => nodes?.length)
  const keepsGuide = rest.some(([, nodes]) => nodes.some(node => node.type !== "paragraph"))
  const status = fields.status === "active" ? "approved" : fields.status
  const shared = { title: fields.title.replace(/ standard$/, ""), description: fields.description }
  const doc = new Document({
    type: "Rules", ...shared, "x-afakt-id": newId(), "x-afakt-rules-status": status,
    "x-afakt-scope": line(sections.Scope),
    "x-afakt-rules": Object.fromEntries(rules.map(({ id, level, rule, reason }) =>
      [id, { level, rule: relink(rule, path, yaml, gone), reason: relink(reason, path, yaml, gone), verification: [] }])),
    ...retired.length && { "x-afakt-retired-rules": retired },
    ...exceptions.length && { "x-afakt-exceptions": exceptions },
    ...keepsGuide && { "x-afakt-relations": { "explained-by": [relative(dirname(yaml), guide(yaml))] } },
  })
  for (const { id, check } of rules) doc.getIn(["x-afakt-rules", id]).items.at(-1).key.commentBefore = ` was: ${check}`
  const files = new Map([[yaml, `---\n${doc.toString({ lineWidth: 0 })}`]])
  if (keepsGuide) {
    const front = { type: "Guide", ...shared, "x-afakt-id": newId(), "x-afakt-guide-status": status,
      generated: { by: "process:convert-rules", at: now, ...Array.isArray(fields.generated) && { "x-afakt-contributors": fields.generated } } }
    const body = rest.map(([name, nodes]) => [`## ${name}`, ...nodes.map(node => raw([node]))].join("\n\n"))
    files.set(guide(yaml), `---\n${stringify(front, { lineWidth: 0 }).replace(/\bat: (\S+Z)$/gm, 'at: "$1"')}---\n\n# ${shared.title}\n\n${relink([...comments, ...body].join("\n\n"), path, guide(yaml), gone)}\n`)
  }
  const purpose = raw(sections.Purpose ?? [])
  const known = stems(fields.description)
  const homeless = [
    ...[...stems(purpose)].some(word => !known.has(word)) ? [["Purpose", purpose]] : [],
    ...keepsGuide ? [] : [...comments.map(comment => ["a comment", comment]), ...rest.map(([name, nodes]) => [name, raw(nodes)])],
  ]
  return { files, homeless, count: rules.length }
}

function convert(topics) {
  const gone = new Set(topics.map(topic => FOLDERS.map(folder => `${folder}/${topic}.md`).find(existsSync) ?? topic))
  for (const path of gone) {
    const { files, homeless, count } = split(read(path), path, gone)
    console.log(`${path}: ${count} rules`)
    for (const [file, text] of files) {
      mkdirSync(dirname(file), { recursive: true })
      writeFileSync(file, text)
      console.log(`Wrote ${file}.${file.endsWith(".md") ? " Edit it, and fold what checks a rule into the rule's verification." : ""}`)
    }
    for (const [name, text] of homeless) console.log(`Has no place yet, from ${name}:\n${text}`)
    rmSync(path)
    const folder = dirname(path)
    if (!FOLDERS.includes(folder) && !readdirSync(folder).some(file => file.endsWith(".md"))) rmSync(folder, { recursive: true })
  }
  for (const [path, text] of tree()) {
    const changed = relink(text, path, path, gone)
    if (changed !== text) writeFileSync(path, path.startsWith("docs/src/content/docs/") ? redate(changed) : changed)
  }
}

function relate() {
  for (const path of sources(tree()).keys()) {
    const yaml = destination(path)
    const { sections, raw } = standard(latest(path), path)
    if (!existsSync(yaml)) {
      console.log(`${path}: isn't converted yet`)
      continue
    }
    const doc = parseDocument(read(yaml))
    const at = ["x-afakt-relations", "see-also"]
    const related = new Set(doc.getIn(at)?.toJSON())
    for (const url of links(raw(sections.Related))) {
      const to = target(url, path).split("#")[0]
      if (to.startsWith("docs/src/rules/")) related.add(relative(dirname(yaml), to))
      else if (to.startsWith("https://")) related.add(url)
      else console.log(`${yaml}: no relation for ${to}. Keep it in a guide, or leave it out.`)
    }
    related.delete(basename(yaml))
    if (related.size) doc.setIn(at, [...related])
    writeFileSync(yaml, doc.toString({ lineWidth: 0 }))
  }
}

if (basename(process.argv[1]) === "convert-rules.mjs") {
  process.chdir(process.env.BUILD_WORKSPACE_DIRECTORY)
  const [command, ...topics] = process.argv.slice(2)
  if (command === "convert" && topics.length) convert(topics)
  else if (command === "check") check()
  else if (command === "relate") relate()
  else throw new Error("usage: convert TOPIC... | check | relate")
}
