// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { execFileSync, spawnSync } from "node:child_process"
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { dirname, join } from "node:path"
import { fileURLToPath } from "node:url"

const work = mkdtempSync(join(tmpdir(), "rule-changes-"))
const repo = join(work, "repo")
const git = (...args) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8", stdio: "pipe" }).trim()
function write(file, text) {
  mkdirSync(dirname(join(repo, file)), { recursive: true })
  writeFileSync(join(repo, file), text)
}
const rule = (file, text) => write(`docs/src/rules/${file}.yaml`, text)
function commit(subject) {
  git("add", "-A")
  git("commit", "--allow-empty", "-qm", subject)
  return git("rev-parse", "HEAD")
}
// A pull request's merge commit, as main gets it.
function merge(number, change) {
  git("switch", "-qc", `pr-${number}`)
  change()
  commit("Change")
  git("switch", "-q", "main")
  git("merge", "-q", "--no-ff", "-m", `docs(rules): change (#${number})`, `pr-${number}`)
  return git("rev-parse", "HEAD")
}
const publish = () => git("fetch", "-q", ".", "+main:refs/remotes/origin/main")
const run = (cwd = repo) => spawnSync(process.execPath, [fileURLToPath(new URL("./rule-changes.mjs", import.meta.url))], { cwd, encoding: "utf8" })
const confirm = (all, except = {}) => write("docs/rules-confirmed.json", JSON.stringify({ all, except }))
function output() {
  const { status, stderr } = run()
  assert.equal(status, 0, stderr)
  return JSON.parse(readFileSync(join(repo, "docs/rule-changes.json"), "utf8"))
}
const changes = () => output().changes.map(({ pr, commit, files }) => [pr ?? (commit ? "commit" : "unpublished"), files])
function refused(want) {
  const { status, stderr } = run()
  assert.equal(status, 1, stderr)
  assert.match(stderr, want)
}

try {
  mkdirSync(repo)
  git("init", "-q", "-b", "main")
  for (const [key, value] of [["user.name", "Test"], ["user.email", "test@example.com"], ["commit.gpgsign", "false"]]) git("config", key, value)
  write(".gitignore", "/docs/rule-changes.json\n/docs/rules-confirmed.json\n")
  const [a1, a2, a3] = ["  'go-002':\n    old\n  go-009:\n    a\n", "  go-009:\n    a2\n", "  go-009:\n    a3\n  \"go-010\":\n    new\n"].map(s => `x-afakt-rules:\n${s}`)
  rule("engineering/go", a1)
  rule("engineering/go/testing", "b\n")
  const start = commit("Start")
  const unrelated = (write("code.go", "package main\n"), commit("Code alone"))
  // A branch from before the merges.
  git("branch", "late")
  const first = merge(11, () => rule("engineering/go", a2))
  const plain = (rule("engineering/go", a3), commit("No number"))
  merge(12, () => git("mv", "docs/src/rules/engineering/go.yaml", "docs/src/rules/engineering/golang.yaml"))
  const end = git("rev-parse", "HEAD")
  publish()

  confirm(start)
  assert.equal(output().end, end)
  assert.deepEqual(changes(), [
    [11, { "engineering/go.yaml": [a1, a2] }],
    ["commit", { "engineering/go.yaml": [a2, a3] }],
    [12, { "engineering/go.yaml": [a3, null], "engineering/golang.yaml": [null, a3] }],
  ])
  assert.match(output().changes[0].day, /^\d{4}-\d\d-\d\d$/)

  // The oldest confirmation sets the start, and a commit that changed no rules is one, too.
  confirm(first, { "go-009": unrelated, "engineering/go/testing": plain })
  assert.deepEqual(output().since, { all: 1, "go-009": 0, "engineering/go/testing": 2 })

  // A removed rule can be confirmed, and a new rule can stay open with a commit from before it existed.
  confirm(start, { "go-002": first })
  assert.equal(output().since["go-002"], 1)
  confirm(end, { "go-010": start })
  assert.equal(output().since["go-010"], 0)

  confirm(start, { "Go 9": start })
  refused(/"Go 9" in except is neither/)
  confirm(start, { "go-109": start })
  refused(/"go-109" in except isn't a rule or a topic/)
  confirm(start, { "engineering/goo": start })
  refused(/"engineering\/goo" in except isn't a rule or a topic/)
  const side = git("rev-parse", "pr-11")
  confirm(start, { "go-009": side })
  refused(/"go-009" names .* isn't a commit in the first-parent history/)

  // A rule file that Git doesn't know yet is a change, too.
  confirm(end)
  rule("design/new", "c\n")
  assert.deepEqual(changes(), [["unpublished", { "design/new.yaml": [null, "c\n"] }]])
  rmSync(join(repo, "docs/src/rules/design"), { recursive: true })
  assert.deepEqual(changes(), [])

  // The branch changes another rule and then merges main. The merge of main isn't to blame for main's changes.
  git("switch", "-q", "late")
  rule("engineering/go/testing", "b2\n")
  commit("Branch")
  git("merge", "-q", "--no-edit", "main")
  confirm(start)
  assert.deepEqual(changes().map(([by]) => by), [11, "commit", 12, "unpublished"])
  assert.deepEqual(changes().at(-1), ["unpublished", { "engineering/go/testing.yaml": ["b\n", "b2\n"] }])

  git("clone", "-q", "--depth=1", "file://" + repo, join(work, "shallow"))
  const { status, stderr } = run(join(work, "shallow"))
  assert.equal(status, 1)
  assert.match(stderr, /shallow.*fetch-depth: 0/)
} finally {
  rmSync(work, { recursive: true, force: true })
}
