// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// CI runs this with BASE_SHA, GITHUB_SHA and GITHUB_WORKSPACE, like //:hooks_test.
// It fails when a pull request changes a docs page without moving its
// `updated` date forward.

import { execFileSync } from "node:child_process"
import { stale, unchangedMove } from "./updated.mjs"

const { BASE_SHA: base, GITHUB_SHA: head, GITHUB_WORKSPACE: repo } = process.env
if (!base || !head || !repo) {
  console.log("Skipping: BASE_SHA, GITHUB_SHA and GITHUB_WORKSPACE are set only in CI.")
  process.exit(0)
}

const git = (...args) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8", maxBuffer: 64 << 20 })
const show = (sha, path) => git("show", `${sha}:${path}`)
const pages = /^docs\/src\/content\/docs\/.+\.mdx?$/

const changes = []
const moved = new Map()
for (const line of git("diff", "--name-status", "-M30%", base, head, "--", "docs/src/content/docs").split("\n")) {
  const [status, from, to] = line.split("\t")
  const path = to ?? from
  if (to && Number(status.slice(1)) >= 50) moved.set(from, to)
  if (!status || status === "D" || !pages.test(path)) continue
  changes.push({ status, path, from, before: status === "A" ? "" : show(base, from), after: show(head, path) })
}
for (const change of changes) {
  if (!change.status.startsWith("R") || Number(change.status.slice(1)) >= 50) continue
  if (unchangedMove(change, moved)) {
    moved.set(change.from, change.path)
  } else {
    // Treat an unconfirmed candidate as a new page, as the default Git threshold would.
    change.status = "A"
    change.before = ""
  }
}

// The head commit's UTC date is the day of this change.
const today = new Date(Number(git("log", "-1", "--format=%ct", head).trim()) * 1000).toISOString().slice(0, 10)
const failures = stale(changes, today, moved)
if (failures.length > 0) {
  console.error(failures.join("\n"))
  process.exit(1)
}
console.log(`${changes.length} changed docs pages have current updated dates.`)
