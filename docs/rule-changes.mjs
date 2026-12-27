// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Writes docs/rule-changes.json: what changed in docs/src/rules since the commits in docs/rules-confirmed.json.
// The jobs that publish the site run this before they build. Without the file, the site doesn't know what changed.

import { execFileSync } from "node:child_process"
import { createHash } from "node:crypto"
import { readdirSync, readFileSync, writeFileSync } from "node:fs"

const folder = "docs/src/rules/"
const lines = (...args) => git(...args).split("\n").filter(Boolean)
const git = (...args) => execFileSync("git", args, { encoding: "utf8", maxBuffer: 1 << 30 })
const blob = (commit, path) => git("cat-file", "blob", `${commit}:${path}`)
const yaml = path => path.endsWith(".yaml")
function fail(message) {
  console.error(message)
  process.exit(1)
}

const [root, shallow] = lines("rev-parse", "--show-toplevel", "--is-shallow-repository")
if (shallow !== "false") fail("This checkout is shallow, so changed rules could look unchanged. Run `git fetch --unshallow`, or set `fetch-depth: 0` for actions/checkout.")
process.chdir(root)

// The first parents of main that HEAD has, newest first. Those of HEAD would blame a merge of main for all of main.
const inHead = new Set(lines("rev-list", "HEAD"))
const history = lines("rev-list", "--first-parent", "origin/main").filter(commit => inHead.has(commit))
const age = new Map(history.map((commit, i) => [commit, i]))

const confirmedText = readFileSync("docs/rules-confirmed.json", "utf8")
const { all, except } = JSON.parse(confirmedText)
const key = /^([a-z][a-z0-9]*(-[a-z0-9]+)*-[0-9]{3}|(engineering|design)\/[a-z][a-z0-9-]*(\/[a-z][a-z0-9-]*)*)$/
for (const name of Object.keys(except)) {
  if (!key.test(name)) fail(`docs/rules-confirmed.json: "${name}" in except is neither the ID of a rule nor a topic.`)
}
const confirmed = Object.entries({ all, ...except })
for (const [name, commit] of confirmed) {
  if (!age.has(commit)) fail(`docs/rules-confirmed.json: "${name}" names ${commit}, which isn't a commit in the first-parent history of origin/main that HEAD has.`)
}
const oldest = history[Math.max(...confirmed.map(([, commit]) => age.get(commit)))]

const log = lines("-c", "core.quotePath=false", "-c", "log.showSignature=false", "log", "--first-parent", "--diff-merges=first-parent",
  "--reverse", "--no-renames", "--name-status", "--format=%H%x09%ct%x09%s", `${oldest}..${history[0]}`, "--", folder)
const commits = []
for (const line of log) {
  const [first, second, ...rest] = line.split("\t")
  if (first.length === 40) {
    const pr = Number(/\(#(\d+)\)$/.exec(rest.join("\t"))?.[1]) || undefined
    commits.push({ commit: first, day: new Date(second * 1000).toISOString().slice(0, 10), pr, files: {} })
  } else if (yaml(second)) {
    const { commit, files } = commits.at(-1)
    files[second.slice(folder.length)] = [first === "A" ? null : blob(`${commit}^`, second), first === "D" ? null : blob(commit, second)]
  }
}
const changes = commits.filter(({ files }) => Object.keys(files).length)
// For each confirmation, the first change that came after it.
const since = Object.fromEntries(confirmed.map(([name, commit]) =>
  [name, changes.filter(change => age.get(change.commit) >= age.get(commit)).length]))

const paths = readdirSync(folder, { recursive: true }).map(path => path.replaceAll("\\", "/")).filter(yaml).sort()
const disk = Object.fromEntries(paths.map(path => [path, readFileSync(folder + path, "utf8")]))
const published = Object.fromEntries(lines("ls-tree", "-r", "--name-only", history[0], folder).filter(yaml)
  .map(path => [path.slice(folder.length), blob(history[0], path)]))
const local = [...new Set([...Object.keys(published), ...paths])].filter(path => published[path] !== disk[path])
if (local.length) changes.push({ files: Object.fromEntries(local.map(path => [path, [published[path] ?? null, disk[path] ?? null]])) })

const known = new Set()
const remember = (path, text) => {
  known.add(path.slice(0, -5))
  for (const [, id] of (text ?? "").matchAll(/^  ["']?([a-z][a-z0-9]*(?:-[a-z0-9]+)*-[0-9]{3})['"]?:/gm)) known.add(id)
}
for (const [path, text] of Object.entries(published)) remember(path, text)
for (const { files } of changes) for (const [path, [a, b]] of Object.entries(files)) { remember(path, a); remember(path, b) }
for (const name of Object.keys(except)) if (!known.has(name)) fail(`docs/rules-confirmed.json: "${name}" in except isn't a rule or a topic in these files.`)

const checksum = createHash("sha256").update(JSON.stringify([Object.entries(disk), confirmedText])).digest("hex")
writeFileSync("docs/rule-changes.json", JSON.stringify({ end: history[0], changes, since, checksum }) + "\n")
console.log(`Wrote ${changes.length} changes to the rules up to ${history[0]} to docs/rule-changes.json.`)
