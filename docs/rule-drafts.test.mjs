// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Which rules the page of rule drafts shows, and how. The built site has no list of changes,
// so the second half renders the page's component from a small repository.

import assert from "node:assert/strict"
import { execFileSync } from "node:child_process"
import { createHash } from "node:crypto"
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, symlinkSync, writeFileSync } from "node:fs"
import { dirname, join, resolve } from "node:path"
import { experimental_AstroContainer as AstroContainer } from "astro/container"
import { getViteConfig } from "astro/config"
import { createServer } from "vite"
import { stringify } from "yaml"
import { compare } from "./src/records/rule-changes.ts"

const check = { method: "inspection", shows: "Shown." }
const rule = { level: "must", rule: "Do it.", reason: "Why.", verification: [check, { ...check, shows: "Also." }] }
const topic = (rules = { "go-001": rule }, own = {}) => stringify({ title: "Go", ...own, "x-afakt-rules": rules })
const go = (rules, own) => ({ "engineering/go.yaml": topic(rules, own) })

// The script's output for states of the rules, one after the other, each made by the pull request with its number.
function output(states, confirmed, since) {
  const changes = states.slice(1).map((after, i) => ({
    commit: `c${i + 1}`, day: "2026-12-0" + (i + 1), pr: i + 1,
    files: Object.fromEntries(Object.keys({ ...states[i], ...after }).filter(file => states[i][file] !== after[file])
      .map(file => [file, [states[i][file] ?? null, after[file] ?? null]])),
  }))
  const checksum = createHash("sha256").update(JSON.stringify([Object.entries(states.at(-1)).sort(), confirmed])).digest("hex")
  return JSON.stringify({ end: "e".repeat(40), changes, since, checksum })
}
const entries = (states, since = { all: 0 }) => compare(output(states, "{}", since), states.at(-1), "{}").entries
const brief = (...args) => entries(...args).map(({ id, kind, fields, touches }) =>
  [id, kind, fields.map(({ name }) => name).join(), touches.map(({ pr }) => pr).join()])

const one = changed => brief([go(), go({ "go-001": { ...rule, ...changed } })])
const [first, second] = rule.verification
for (const [field, value] of Object.entries({
  level: "should", rule: "Don't.", reason: "Because.", verification: [{ ...first, shows: "Other." }, second], extra: 1,
})) assert.deepEqual(one({ [field]: value }), [["go-001", "changed", field, "1"]], field)
// An unknown field in a check, and the order of a list, count. The order of fields doesn't.
for (const verification of [[{ ...first, extra: 1 }, second], [second, first]]) {
  assert.deepEqual(one({ verification }), [["go-001", "changed", "verification", "1"]])
}
assert.deepEqual(brief([go(), go({ "go-001": Object.fromEntries(Object.entries(rule).reverse()) })]), [])

// Each of a topic's own fields, also one that nothing knows.
for (const field of ["title", "description", "type", "x-afakt-id", "x-afakt-rules-status", "x-afakt-scope",
  "x-afakt-exceptions", "x-afakt-relations", "x-afakt-retired-rules", "shows", "unknown"]) {
  assert.deepEqual(brief([go(), go(undefined, { [field]: { "derived-from": ["a"] } })]), [["engineering/go", "changed", field, "1"]], field)
}

const py = { "engineering/python.yaml": topic({ "py-001": rule }) }
assert.deepEqual(brief([go(), { ...go(), ...py }]), [["engineering/python", "new", "title", "1"], ["py-001", "new", "level,rule,reason,verification", "1"]])
assert.deepEqual(brief([{ ...go(), ...py }, go()]).map(([id, kind]) => [id, kind]), [["engineering/python", "removed"], ["py-001", "removed"]])
assert.equal(entries([{ ...go(), ...py }, go()])[1].topic, "engineering/python")
const retired = brief([go({ "go-001": rule, "go-002": rule }), go(undefined, { "x-afakt-retired-rules": ["go-002"] })])
assert.deepEqual(retired.map(([id, kind]) => [id, kind]), [["engineering/go", "changed"], ["go-002", "removed"]])

// A rule that moves to the other area hasn't changed, and one that changed and changed back hasn't either.
const before = { ...go({ "go-001": rule, "go-002": rule }), "design/x.yaml": topic({}) }
const moved = { ...go(), "design/x.yaml": topic({ "go-002": rule }) }
assert.deepEqual(brief([before, moved]), [])
assert.deepEqual(brief([go(), go({ "go-001": { ...rule, level: "should" } }), go()]), [])
// The move doesn't count as a change of the rule, so a later change has only its own pull request.
assert.deepEqual(brief([before, moved, { ...moved, "design/x.yaml": topic({ "go-002": { ...rule, level: "should" } }) }]),
  [["go-002", "changed", "level", "2"]])

// Two pull requests change two rules of one file. The newest comes first.
const both = { "go-001": rule, "go-002": rule }
const later = { ...rule, level: "should" }
const states = [go(both), go({ ...both, "go-001": later }), go({ "go-001": later, "go-002": later })]
assert.deepEqual(brief(states), [["go-002", "changed", "level", "2"], ["go-001", "changed", "level", "1"]])
// A newer confirmation of one rule takes only that rule off, and an older one keeps it on.
assert.deepEqual(brief(states, { all: 0, "go-001": 1 }).map(([id]) => id), ["go-002"])
assert.deepEqual(brief(states, { all: 2, "go-001": 0 }).map(([id]) => id), ["go-001"])
const scoped = [go(), go({ "go-001": later }, { "x-afakt-scope": "All." })]
assert.deepEqual(brief(scoped, { all: 0, "engineering/go": 1 }).map(([id]) => id), ["go-001"])

// The topics come by their newest change, and with the same day by their ID, not by the IDs of their rules.
const two = (z, a) => ({ ...go({ "z-001": z }), "engineering/python.yaml": topic({ "a-001": a }) })
const order = states => entries(states).map(({ id }) => id)
assert.deepEqual(order([two(rule, rule), two(later, later)]), ["z-001", "a-001"])
assert.deepEqual(order([two(rule, rule), two(later, rule), two(later, later)]), ["a-001", "z-001"])

const known = output([go(), go({ "go-001": later })], "{}", { all: 0 })
assert.equal(compare(undefined, go(), "{}"), undefined)
assert.equal(compare("null\n", go(), "{}"), undefined)
assert.equal(compare(known, go(), "{}"), undefined, "A rule changed after the script ran.")
assert.equal(compare(known, go({ "go-001": later }), '{"all":"x"}'), undefined, "The confirmation changed after the script ran.")

// From Git to the page.
const repo = mkdtempSync(join(process.env.TEST_TMPDIR, "repo-"))
const root = join(repo, "docs")
const git = (...args) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8", stdio: "pipe" }).trim()
function write(file, text) {
  mkdirSync(dirname(join(root, file)), { recursive: true })
  writeFileSync(join(root, file), text)
}
function commit(subject, rules, own = {}) {
  if (rules) write("src/rules/engineering/go.yaml", topic(rules, { "x-afakt-rules-status": "draft", ...own }))
  git("add", "-A", "docs/src/rules")
  git("commit", "-qm", subject)
  git("fetch", "-q", ".", "+main:refs/remotes/origin/main")
  return git("rev-parse", "HEAD")
}
const script = resolve("docs/rule-changes.mjs")
const yaml = resolve("docs/node_modules/yaml/browser/index.js")
for (const file of [...readdirSync("docs/src/records").map(name => `records/${name}`), "components/Prose.astro", "components/RuleDrafts.astro"]) {
  write(`src/${file}`, readFileSync(`docs/src/${file}`, "utf8"))
}
symlinkSync(resolve("docs/node_modules"), join(root, "node_modules"))
write("src/content/docs/guide.md", "---\ntitle: Guide\n---\n")
write("src/rules/engineering/other.yaml", topic({ "other-001": rule }, { title: "Other topic" }))

async function render(confirmed) {
  write("rules-confirmed.json", JSON.stringify(confirmed))
  execFileSync(process.execPath, [script], { cwd: repo, stdio: "pipe" })
  // Vite reads yaml through the link to node_modules as source, so give it the build that is an ES module.
  const vite = { root, server: { middlewareMode: true }, resolve: { alias: { yaml } }, logLevel: "error" }
  const config = await getViteConfig(vite, { root, configFile: false })({ command: "serve", mode: "test" })
  const server = await createServer({ ...config, configFile: false })
  try {
    const { drafts, siteDrafts, draftsMarkdown } = await server.ssrLoadModule("/src/records/rule-drafts.ts")
    const { default: RuleDrafts } = await server.ssrLoadModule("/src/components/RuleDrafts.astro")
    const content = siteDrafts()
    const html = await (await AstroContainer.create()).renderToString(RuleDrafts, { props: content })
    return { drafts, count: content.count, html, markdown: await draftsMarkdown(content).text() }
  } finally {
    await server.close()
  }
}

git("init", "-q", "-b", "main")
for (const [key, value] of [["user.name", "Test"], ["user.email", "test@example.com"], ["commit.gpgsign", "false"]]) git("config", key, value)
const start = commit("Start", { "go-001": rule, "go-002": { ...rule, rule: "Read [the old guide](../../content/docs/gone.md)." } }, {
  "x-afakt-relations": { "explained-by": ["../../content/docs/old-guide.md"] },
})
commit("docs(rules): change (#11)", { "go-001": { ...rule, rule: "Do it well." }, "go-002": { ...rule, rule: "Read [the old guide](../../content/docs/gone.md)." } }, {
  "x-afakt-relations": { "explained-by": ["../../content/docs/guide.md"], "see-also": ["./other.yaml"] },
})
const end = commit("docs(rules): add and remove (#12)", {
  "go-001": { ...rule, rule: "Do it well." },
  "go-003": { ...rule, rule: "Read [the guide](../../content/docs/guide.md).", verification: [{ ...check, extra: "Kept." }] },
}, {
  "x-afakt-relations": { "explained-by": ["../../content/docs/guide.md"], "see-also": ["./other.yaml"] },
})
// Where the site's links resolve from.
process.chdir(root)

const { drafts, count, html, markdown } = await render({ all: start, except: {} })
assert.equal(count, 4)

// Plain labels for every topic field; unknown fields and relation keys keep their own names.
const fieldOf = (before, now) => drafts(output([before, now], "{}", { all: 0 }), now, "{}").topics[0].entries[0].fields[0]
for (const [field, label] of Object.entries({ title: "Title", description: "Description", type: "Type", "x-afakt-id": "ID", "x-afakt-rules-status": "Status", "x-afakt-scope": "Scope", "x-afakt-exceptions": "Exceptions", "x-afakt-relations": "Relations", "x-afakt-retired-rules": "Retired rules", unknown: "unknown" })) {
  assert.equal(fieldOf(go(undefined, { [field]: "old" }), go(undefined, { [field]: ["x"] })).label, label, field)
}

// List diffs for exceptions, retired rules, relations, and checks. A case without wanted items wants both lists whole.
const texts = items => items.map(item => item.map(line => line.map(part => part.value ?? part.label.map(p => p.value).join("")).join("")).join(" — "))
const mixed = "The order changed, and items changed, too."
for (const [field, a, b, c, d, isRule] of [
  ["x-afakt-exceptions", "One.", "Two.", "Three.", "Four."],
  ["x-afakt-retired-rules", "go-002", "go-003", "go-004", "go-005"],
  ["verification", { method: "inspection", shows: "One." }, { method: "inspection", shows: "Two." }, { method: "inspection", shows: "Three." }, { method: "inspection", shows: "Four." }, true],
  ["x-afakt-relations", "https://a.example", "https://b.example", "https://c.example", "https://d.example"],
]) {
  const wrap = items => field === "x-afakt-relations" ? { "see-also": items } : items
  const state = val => isRule ? go({ "go-001": { ...rule, [field]: val } }) : go(undefined, { [field]: val })
  const fmt = x => field === "x-afakt-relations" ? `See also ${x}` : typeof x === "string" ? x : `Review — ${x.shows}`
  for (const [name, before, now, note, wantB = before, wantN = now] of [
    ["added", [a, b], [a, b, c], "2 others are the same.", [], [c]], ["removed", [a, b, c], [a, b], "2 others are the same.", [c], []],
    ["changed", [a, b], [a, c], "1 other is the same.", [b], [c]], ["duplicate", [a, b], [a, a, b], "2 others are the same.", [], [a]],
    ["reordered", [a, b], [b, a], "Only the order changed."],
    ["swapped, one edited", [a, b, c], [b, a, d], mixed], ["swapped, one added", [a, b], [b, a, c], mixed],
    ["swapped, one removed", [a, b, c], [b, a], mixed], ["one of a pair moved", [a, b, a, c], [a, a, b, d], mixed],
  ]) {
    const f = fieldOf(state(wrap(before)), state(wrap(now)))
    assert.deepEqual({ note: f.note, before: texts(f.before), now: texts(f.now) }, { note, before: wantB.map(fmt), now: wantN.map(fmt) }, `${field}: ${name}`)
  }
}
const relF = fieldOf(go(undefined, { "x-afakt-relations": { "other-rel": ["https://a.example"] } }), go(undefined, { "x-afakt-relations": { "other-rel": ["https://b.example"] } }))
assert.deepEqual([texts(relF.before), texts(relF.now)], [["other-rel https://a.example"], ["other-rel https://b.example"]])
for (const [text, on] of [[html, "html"], [markdown, "markdown"]]) {
  for (const want of ["go-001", "go-002", "go-003", "Do it.", "Do it well.", "the old guide (../../content/docs/gone.md).",
    "Kept.", "pull/11", "pull/12", end, "Before", "Now", "New", "Changed", "Removed", "Draft topics", "Relations",
    "Explained by ../../content/docs/old-guide.md", "A confirmation names this commit"]) {
    assert.ok(text.includes(want), `${on}: ${want}`)
  }
  assert.doesNotMatch(text, /Confirm up to commit/, on)
  assert.match(text, /shows the rules of .*main.* at commit/, on)
}
assert.match(html, /Explained by <a href="\/guide\/">Guide<\/a>[\s\S]*See also <a href="\/knowledge\/engineering\/rules\/other\/">Other topic<\/a>/)
assert.match(markdown, /Explained by \[Guide\]\(\/guide\/index\.md\)[\s\S]*See also \[Other topic\]\(\/knowledge\/engineering\/rules\/other\/index\.md\)/)
assert.match(html, /<a href="\/guide\/">the guide<\/a>/)
assert.match(markdown, /\[the guide\]\(\/guide\/index\.md\)/)
assert.match(markdown, /### \[go-001\]\(\/knowledge\/engineering\/rules\/go\/index\.md#go-001\)\n\nChanged · [\d-]+ · \[#11\]\([^)]+\)\n\n\*\*Rule\*\*\n\n- Before:\n  - Do it\.\n- Now:\n  - Do it well\./)
assert.match(markdown, /^### go-002$/m, "A removed rule has no link.")

const confirmed = await render({ all: start, except: { "go-001": end } })
assert.equal(confirmed.count, 3)
assert.doesNotMatch(confirmed.markdown, /go-001/)
assert.match(confirmed.markdown, /go-002[\s\S]*go-003|go-003[\s\S]*go-002/)

const none = await render({ all: end, except: {} })
assert.match(none.html, /No rule has changed/)
assert.doesNotMatch(none.html, /doesn't know|doesn&#39;t know/)
