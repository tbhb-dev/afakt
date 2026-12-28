// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// CI runs this with BASE_SHA, GITHUB_SHA and GITHUB_WORKSPACE, like //ci/run:hooks_test.
// It fails when a pull request raises a number of Vale alerts.

import { execFileSync } from "node:child_process"
import { raised } from "./vale_alerts.mjs"

const { BASE_SHA: base, GITHUB_SHA: head, GITHUB_WORKSPACE: repo } = process.env
if (!base || !head || !repo) {
  console.log("Skipping: BASE_SHA, GITHUB_SHA and GITHUB_WORKSPACE are set only in CI.")
  process.exit(0)
}

const git = (...args) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8", maxBuffer: 64 << 20 })
const list = ".vale/alerts.txt"
const show = sha => git("show", `${sha}:${list}`)

// New settings can find more in old pages, so a change to them may raise a number.
if (git("ls-tree", "--name-only", base, "--", list) && !git("diff", "--name-only", base, head, "--", ".vale.ini")) {
  const renames = git("diff", "--name-status", "-M", "--diff-filter=R", base, head).trim().split("\n")
  const failures = raised(show(base), show(head), new Map(renames.map(line => line.split("\t").slice(1))))
  if (failures.length > 0) {
    console.error(failures.join("\n"))
    process.exit(1)
  }
}
console.log(`This change raises no number in ${list}.`)
