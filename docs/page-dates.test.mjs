// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { execFileSync, spawnSync } from "node:child_process"
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { fileURLToPath } from "node:url"

const work = mkdtempSync(join(tmpdir(), "page-dates-"))
const repo = join(work, "repo")
const docs = "docs/src/content/docs/"
const text = Array.from({ length: 20 }, (_, line) => `Line ${line}.\n`).join("")
let day
const git = (...args) => execFileSync("git", ["-C", repo, ...args], {
  encoding: "utf8", stdio: "pipe", env: { ...process.env, GIT_COMMITTER_DATE: day, GIT_AUTHOR_DATE: "2025-01-01T00:00:00Z" },
}).trim()
const write = (page, content) => writeFileSync(join(repo, docs, page), content)
const run = (cwd = repo) => spawnSync(process.execPath, [fileURLToPath(new URL("./page-dates.mjs", import.meta.url))], { cwd, encoding: "utf8" })
function commit(date, change) {
  day = date.includes("T") ? date : date + "T12:00:00Z"
  change()
  git("add", ".")
  git("commit", "-qm", "Change")
  return git("rev-parse", "HEAD")
}
function dates() {
  const { status, stderr } = run()
  assert.equal(status, 0, stderr)
  return JSON.parse(readFileSync(join(repo, "docs/page-dates.json"), "utf8"))
}

try {
  mkdirSync(join(repo, docs), { recursive: true })
  git("init", "-q", "-b", "main")
  for (const [key, value] of [["user.name", "Test"], ["user.email", "test@example.com"], ["commit.gpgsign", "false"]]) git("config", key, value)

  commit("2026-01-01", () => {
    writeFileSync(join(repo, ".gitignore"), "/docs/page-dates.json\n")
    for (const page of ["edited", "moved", "rewritten", "ignored", "main", "both"]) write(page + ".md", page + "\n" + text)
  })
  // The day is the one in UTC.
  commit("2026-01-02T23:00:00-05:00", () => write("edited.md", text))
  commit("2026-01-04", () => git("mv", docs + "moved.md", docs + "new.mdx"))
  // Another page takes the old path for a day.
  commit("2026-01-05", () => write("moved.md", "Another page.\n"))
  commit("2026-01-06", () => git("rm", "-q", docs + "moved.md"))
  commit("2026-01-06", () => {
    git("mv", docs + "rewritten.md", docs + "better.md")
    write("better.md", "Better.\n" + text)
  })
  const skipped = commit("2026-01-07", () => write("ignored.md", text))
  const before = {
    "better.md": "2026-01-06", "both.md": "2026-01-01", "edited.md": "2026-01-03", "ignored.md": "2026-01-07",
    "main.md": "2026-01-01", "new.mdx": "2026-01-01",
  }
  assert.deepEqual(dates(), before)
  assert.deepEqual(Object.keys(dates()), Object.keys(before), "The pages are in order")

  commit("2026-01-08", () => writeFileSync(join(repo, ".git-blame-ignore-revs"), `# Why.\n${skipped}\n`))
  before["ignored.md"] = "2026-01-01"
  assert.deepEqual(dates(), before)

  // A commit that changes no page leaves the file as it is.
  const file = () => readFileSync(join(repo, "docs/page-dates.json"), "utf8")
  const old = file()
  commit("2026-01-09", () => writeFileSync(join(repo, "code.go"), "package main\n"))
  dates()
  assert.equal(file(), old)

  // Main changes one page and moves another, which the branch changes at its old path. Then the branch merges main.
  git("switch", "-qc", "branch")
  git("switch", "-q", "main")
  commit("2026-01-10", () => write("main.md", text))
  commit("2026-01-11", () => git("mv", docs + "both.md", docs + "there.md"))
  git("switch", "-q", "branch")
  commit("2026-01-12", () => write("both.md", "Changed.\n" + text))
  day = "2026-01-20T12:00:00Z"
  git("merge", "-q", "--no-edit", "main")
  const { "both.md": _, ...rest } = before
  assert.deepEqual(dates(), { ...rest, "main.md": "2026-01-10", "there.md": "2026-01-12" })

  // A change that someone makes in a merge counts.
  git("switch", "-q", "main")
  git("merge", "-q", "--no-ff", "--no-commit", "branch")
  commit("2026-01-21", () => write("main.md", "By hand.\n" + text))
  assert.equal(dates()["main.md"], "2026-01-21")

  git("clone", "-q", "--depth=1", "file://" + repo, join(work, "shallow"))
  const { status, stderr } = run(join(work, "shallow"))
  assert.equal(status, 1)
  assert.match(stderr, /shallow.*fetch-depth: 0/)
} finally {
  rmSync(work, { recursive: true, force: true })
}
